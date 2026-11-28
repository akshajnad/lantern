package faultgate

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Mode selects how a listener speaks to clients.
type Mode string

const (
	// ModeGRPC is an h2c (cleartext HTTP/2) reverse proxy for gRPC services.
	ModeGRPC Mode = "grpc"
	// ModeTLSEdge terminates TLS with a certificate reloaded from disk and
	// proxies plain HTTP/1.1 to the upstream.
	ModeTLSEdge Mode = "tls-edge"
)

// ListenerConfig describes one proxied service.
type ListenerConfig struct {
	Name     string `json:"name"`     // e.g. "currencyservice"
	Listen   string `json:"listen"`   // e.g. ":7000"
	Upstream string `json:"upstream"` // e.g. "currencyservice-direct:7000"
	Mode     Mode   `json:"mode"`
	CertFile string `json:"cert_file,omitempty"` // tls-edge only
	KeyFile  string `json:"key_file,omitempty"`  // tls-edge only
}

func (c ListenerConfig) validate() error {
	if c.Name == "" || c.Listen == "" || c.Upstream == "" {
		return fmt.Errorf("listener %q: name, listen and upstream are required", c.Name)
	}
	switch c.Mode {
	case ModeGRPC:
	case ModeTLSEdge:
		if c.CertFile == "" || c.KeyFile == "" {
			return fmt.Errorf("listener %q: tls-edge needs cert_file and key_file", c.Name)
		}
	default:
		return fmt.Errorf("listener %q: unknown mode %q", c.Name, c.Mode)
	}
	return nil
}

// listener is a running proxy.
type listener struct {
	cfg   ListenerConfig
	rules *ruleStore
	tl    *trackingListener
	srv   *http.Server
	certs *certReloader // tls-edge only
}

// gRPC status codes we may need by name.
const grpcResourceExhausted = 8

func newHandler(cfg ListenerConfig, rules *ruleStore) http.Handler {
	target := &url.URL{Scheme: "http", Host: cfg.Upstream}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = pr.In.Host // keep :authority so upstream sees the service name
		},
		FlushInterval: -1, // stream immediately; required for gRPC streaming
		// Fail the way a direct gRPC/HTTP connection would, without naming
		// the proxy or the *-direct upstream (ADR-005).
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if isGRPC(r) {
				writeGRPCError(w, 14, upstreamErrMessage(err)) // UNAVAILABLE
				return
			}
			http.Error(w, "bad gateway", http.StatusBadGateway)
		},
	}
	if cfg.Mode == ModeGRPC {
		var p http.Protocols
		p.SetUnencryptedHTTP2(true)
		rp.Transport = &http.Transport{
			Protocols:           &p,
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			MaxIdleConnsPerHost: 16,
		}
	} else {
		rp.Transport = &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			MaxIdleConnsPerHost: 32,
			IdleConnTimeout:     90 * time.Second,
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rule := rules.get()
		if !rule.Passthrough() {
			if d := rule.delay(rules.rng); d > 0 {
				if err := sleepCtx(r.Context(), d); err != nil {
					return // client gave up
				}
			}
			if rule.reject(rules.rng) {
				rules.count(true)
				msg := rule.Message
				if msg == "" {
					msg = "rate limit exceeded"
				}
				if isGRPC(r) {
					code := rule.GRPCCode
					if code == 0 {
						code = grpcResourceExhausted
					}
					writeGRPCError(w, code, msg)
				} else {
					status := rule.HTTPStatus
					if status == 0 {
						status = http.StatusTooManyRequests
					}
					w.Header().Set("Retry-After", "1")
					http.Error(w, msg, status)
				}
				return
			}
		}
		rules.count(false)
		rp.ServeHTTP(w, r)
	})
}

func isGRPC(r *http.Request) bool {
	return r.ProtoMajor == 2 && strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc")
}

// writeGRPCError sends a gRPC "trailers-only" error response: HTTP 200 with
// grpc-status/grpc-message in the headers and no body, which every gRPC
// client library maps to the given status code.
func writeGRPCError(w http.ResponseWriter, code int, msg string) {
	h := w.Header()
	h.Set("Content-Type", "application/grpc")
	h.Set("Grpc-Status", strconv.Itoa(code))
	h.Set("Grpc-Message", grpcPercentEncode(msg))
	w.WriteHeader(http.StatusOK)
}

// grpcPercentEncode implements the gRPC spec's percent-encoding for
// grpc-message: printable ASCII except '%' passes through.
func grpcPercentEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c <= 0x7e && c != '%' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// start binds and serves the listener in the background.
func (l *listener) start(errc chan<- error) error {
	ln, err := net.Listen("tcp", l.cfg.Listen)
	if err != nil {
		return fmt.Errorf("listener %s: %w", l.cfg.Name, err)
	}
	l.tl = newTrackingListener(ln)
	l.srv = &http.Server{
		Handler:           newHandler(l.cfg, l.rules),
		ReadHeaderTimeout: 10 * time.Second,
	}
	var serve func() error
	switch l.cfg.Mode {
	case ModeGRPC:
		var p http.Protocols
		p.SetUnencryptedHTTP2(true)
		p.SetHTTP1(true) // allow HTTP/1.1 health checks
		l.srv.Protocols = &p
		serve = func() error { return l.srv.Serve(l.tl) }
	case ModeTLSEdge:
		l.certs = newCertReloader(l.cfg.CertFile, l.cfg.KeyFile, 5*time.Second)
		if _, err := l.certs.current(); err != nil {
			ln.Close()
			return fmt.Errorf("listener %s: %w", l.cfg.Name, err)
		}
		l.srv.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
				return l.certs.current()
			},
		}
		serve = func() error { return l.srv.ServeTLS(l.tl, "", "") }
	}
	go func() {
		if err := serve(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- fmt.Errorf("listener %s: %w", l.cfg.Name, err)
		}
	}()
	return nil
}

// upstreamErrMessage mimics grpc-go's own client-side transport errors.
func upstreamErrMessage(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "connection refused"):
		return `connection error: desc = "transport: Error while dialing: connect: connection refused"`
	case strings.Contains(msg, "no such host"):
		return `name resolver error: produced zero addresses`
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline"):
		return `connection error: desc = "transport: Error while dialing: i/o timeout"`
	default:
		return `connection error: desc = "transport: connection closed"`
	}
}
