package faultgate

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
)

// TokenHeader is an alternative to "Authorization: Bearer" for the admin API.
const TokenHeader = "X-Faultgate-Token"

// Config is faultgate's full configuration.
type Config struct {
	Admin      string           `json:"admin"`       // admin API address, e.g. ":9900"
	AdminToken string           `json:"admin_token"` // bearer token; empty disables auth (tests only)
	Listeners  []ListenerConfig `json:"listeners"`
}

// Gate runs all listeners plus the admin API.
type Gate struct {
	cfg       Config
	listeners map[string]*listener
	admin     *http.Server
	adminLn   net.Listener
	errc      chan error
	resolver  *net.Resolver
}

// New validates cfg and builds a Gate. Call Start to bind.
func New(cfg Config) (*Gate, error) {
	if len(cfg.Listeners) == 0 {
		return nil, errors.New("no listeners configured")
	}
	g := &Gate{cfg: cfg, listeners: map[string]*listener{}, errc: make(chan error, len(cfg.Listeners)+1), resolver: net.DefaultResolver}
	for _, lc := range cfg.Listeners {
		if err := lc.validate(); err != nil {
			return nil, err
		}
		if _, dup := g.listeners[lc.Name]; dup {
			return nil, fmt.Errorf("duplicate listener %q", lc.Name)
		}
		g.listeners[lc.Name] = &listener{cfg: lc, rules: newRuleStore()}
	}
	return g, nil
}

// Start binds every listener and the admin API.
func (g *Gate) Start() error {
	for _, l := range g.listeners {
		if err := l.start(g.errc); err != nil {
			g.Close(context.Background())
			return err
		}
	}
	ln, err := net.Listen("tcp", g.cfg.Admin)
	if err != nil {
		g.Close(context.Background())
		return fmt.Errorf("admin: %w", err)
	}
	g.adminLn = ln
	g.admin = &http.Server{Handler: g.adminHandler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := g.admin.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			g.errc <- fmt.Errorf("admin: %w", err)
		}
	}()
	return nil
}

// Errors reports fatal serve errors.
func (g *Gate) Errors() <-chan error { return g.errc }

// AdminAddr returns the bound admin address (useful with ":0" in tests).
func (g *Gate) AdminAddr() string { return g.adminLn.Addr().String() }

// ListenerAddr returns the bound address of a listener.
func (g *Gate) ListenerAddr(name string) string { return g.listeners[name].tl.Addr().String() }

// Close shuts everything down.
func (g *Gate) Close(ctx context.Context) {
	if g.admin != nil {
		_ = g.admin.Shutdown(ctx)
	}
	for _, l := range g.listeners {
		if l.srv != nil {
			_ = l.srv.Shutdown(ctx)
		}
	}
}

// ListenerState is the admin API view of one listener.
type ListenerState struct {
	Name      string    `json:"name"`
	Mode      Mode      `json:"mode"`
	Upstream  string    `json:"upstream"`
	Rule      Rule      `json:"rule"`
	RuleSince time.Time `json:"rule_since,omitzero"`
	LiveConns int       `json:"live_conns"`
	Requests  uint64    `json:"requests"`
	Rejected  uint64    `json:"rejected"`
	Cert      *CertInfo `json:"cert,omitempty"`
}

func (g *Gate) state() []ListenerState {
	out := make([]ListenerState, 0, len(g.listeners))
	for _, l := range g.listeners {
		l.rules.mu.RLock()
		st := ListenerState{
			Name: l.cfg.Name, Mode: l.cfg.Mode, Upstream: l.cfg.Upstream,
			Rule: l.rules.rule, RuleSince: l.rules.since,
			Requests: l.rules.total, Rejected: l.rules.rejects,
		}
		l.rules.mu.RUnlock()
		if l.tl != nil {
			st.LiveConns = l.tl.Live()
		}
		if l.certs != nil {
			if ci, err := l.certs.info(); err == nil {
				st.Cert = &ci
			}
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// adminHandler serves:
//
//	GET    /healthz
//	GET    /v1/state
//	PUT    /v1/rules/{name}            body: Rule
//	DELETE /v1/rules/{name}            back to passthrough
//	DELETE /v1/rules                   every listener back to passthrough
//	POST   /v1/listeners/{name}/drop   close all live connections
//	GET    /v1/resolve?host=...        DNS lookup from the gate's vantage point
func (g *Gate) adminHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /v1/state", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, g.state()) })
	mux.HandleFunc("PUT /v1/rules/{name}", func(w http.ResponseWriter, r *http.Request) {
		l, ok := g.listeners[r.PathValue("name")]
		if !ok {
			writeErr(w, http.StatusNotFound, "unknown listener")
			return
		}
		var rule Rule
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&rule); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := rule.Validate(); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		l.rules.set(rule)
		writeJSON(w, http.StatusOK, rule)
	})
	mux.HandleFunc("DELETE /v1/rules/{name}", func(w http.ResponseWriter, r *http.Request) {
		l, ok := g.listeners[r.PathValue("name")]
		if !ok {
			writeErr(w, http.StatusNotFound, "unknown listener")
			return
		}
		l.rules.set(Rule{})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /v1/rules", func(w http.ResponseWriter, _ *http.Request) {
		for _, l := range g.listeners {
			l.rules.set(Rule{})
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/listeners/{name}/drop", func(w http.ResponseWriter, r *http.Request) {
		l, ok := g.listeners[r.PathValue("name")]
		if !ok {
			writeErr(w, http.StatusNotFound, "unknown listener")
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"dropped": l.tl.DropAll()})
	})
	mux.HandleFunc("GET /v1/resolve", func(w http.ResponseWriter, r *http.Request) {
		host := r.URL.Query().Get("host")
		if host == "" || strings.ContainsAny(host, "/ ") {
			writeErr(w, http.StatusBadRequest, "host required")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		addrs, err := g.resolver.LookupHost(ctx, host)
		res := map[string]any{"host": host, "addrs": addrs}
		if err != nil {
			res["error"] = err.Error()
			var dnsErr *net.DNSError
			res["not_found"] = errors.As(err, &dnsErr) && dnsErr.IsNotFound
		}
		writeJSON(w, http.StatusOK, res)
	})
	return g.auth(mux)
}

func (g *Gate) auth(next http.Handler) http.Handler {
	if g.cfg.AdminToken == "" {
		return next
	}
	want := []byte("Bearer " + g.cfg.AdminToken)
	wantHdr := []byte(g.cfg.AdminToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// X-Faultgate-Token exists because the Kubernetes API server's
		// service proxy does not forward the Authorization header.
		ok := subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) == 1 ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), wantHdr) == 1
		if r.URL.Path != "/healthz" && !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
