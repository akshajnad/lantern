package faultgate

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

const token = "test-token"

// startGRPCUpstream runs a real gRPC server exposing the standard health service.
func startGRPCUpstream(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer()
	healthpb.RegisterHealthServer(s, health.NewServer())
	go func() { _ = s.Serve(ln) }()
	t.Cleanup(s.Stop)
	return ln.Addr().String()
}

func startGate(t *testing.T, ls ...ListenerConfig) *Gate {
	t.Helper()
	g, err := New(Config{Admin: "127.0.0.1:0", AdminToken: token, Listeners: ls})
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.Close(context.Background()) })
	return g
}

func admin(t *testing.T, g *Gate, method, path string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "http://"+g.AdminAddr()+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func healthClient(t *testing.T, addr string) healthpb.HealthClient {
	t.Helper()
	cc, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cc.Close() })
	return healthpb.NewHealthClient(cc)
}

func check(c healthpb.HealthClient) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := c.Check(ctx, &healthpb.HealthCheckRequest{})
	return err
}

func TestGRPCPassthroughErrorsLatencyAndDrop(t *testing.T) {
	up := startGRPCUpstream(t)
	g := startGate(t, ListenerConfig{Name: "currencyservice", Listen: "127.0.0.1:0", Upstream: up, Mode: ModeGRPC})
	c := healthClient(t, g.ListenerAddr("currencyservice"))

	if err := check(c); err != nil {
		t.Fatalf("passthrough call failed: %v", err)
	}

	// 100% RESOURCE_EXHAUSTED.
	if code, b := admin(t, g, "PUT", "/v1/rules/currencyservice", Rule{ErrorRate: 1, GRPCCode: 8, Message: "quota exceeded"}); code != 200 {
		t.Fatalf("set rule: %d %s", code, b)
	}
	err := check(c)
	if status.Code(err) != codes.ResourceExhausted || !strings.Contains(err.Error(), "quota exceeded") {
		t.Fatalf("want RESOURCE_EXHAUSTED, got %v", err)
	}

	// Latency only.
	admin(t, g, "PUT", "/v1/rules/currencyservice", Rule{LatencyMs: 200})
	start := time.Now()
	if err := check(c); err != nil {
		t.Fatalf("latency call failed: %v", err)
	}
	if el := time.Since(start); el < 200*time.Millisecond {
		t.Fatalf("latency not applied: %v", el)
	}

	// Back to passthrough, then drop connections: clients must reconnect cleanly.
	if code, _ := admin(t, g, "DELETE", "/v1/rules/currencyservice", nil); code != http.StatusNoContent {
		t.Fatalf("delete rule: %d", code)
	}
	_, b := admin(t, g, "POST", "/v1/listeners/currencyservice/drop", nil)
	var dropped map[string]int
	_ = json.Unmarshal(b, &dropped)
	if dropped["dropped"] < 1 {
		t.Fatalf("expected at least one live conn dropped, got %s", b)
	}
	var lastErr error
	for range 20 { // the channel reconnects with backoff
		if lastErr = check(c); lastErr == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if lastErr != nil {
		t.Fatalf("no reconnect after drop: %v", lastErr)
	}

	var st []ListenerState
	_, b = admin(t, g, "GET", "/v1/state", nil)
	if err := json.Unmarshal(b, &st); err != nil || len(st) != 1 || st[0].Rejected != 1 {
		t.Fatalf("state: %s (err %v)", b, err)
	}
}

func TestPartialErrorRate(t *testing.T) {
	up := startGRPCUpstream(t)
	g := startGate(t, ListenerConfig{Name: "paymentservice", Listen: "127.0.0.1:0", Upstream: up, Mode: ModeGRPC})
	c := healthClient(t, g.ListenerAddr("paymentservice"))
	admin(t, g, "PUT", "/v1/rules/paymentservice", Rule{ErrorRate: 0.3})
	fails := 0
	const n = 400
	for range n {
		if status.Code(check(c)) == codes.ResourceExhausted {
			fails++
		}
	}
	if f := float64(fails) / n; f < 0.2 || f > 0.4 {
		t.Fatalf("observed error rate %.2f, want ~0.3", f)
	}
}

func TestAdminAuthAndValidation(t *testing.T) {
	up := startGRPCUpstream(t)
	g := startGate(t, ListenerConfig{Name: "x", Listen: "127.0.0.1:0", Upstream: up, Mode: ModeGRPC})
	resp, err := http.Get("http://" + g.AdminAddr() + "/v1/state")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated state: %d", resp.StatusCode)
	}
	if code, _ := admin(t, g, "PUT", "/v1/rules/x", Rule{ErrorRate: 2}); code != http.StatusBadRequest {
		t.Fatalf("invalid rule accepted: %d", code)
	}
	if code, _ := admin(t, g, "PUT", "/v1/rules/nope", Rule{}); code != http.StatusNotFound {
		t.Fatalf("unknown listener: %d", code)
	}
	if code, _ := admin(t, g, "PUT", "/v1/rules/x", map[string]any{"error_rate": 0.1, "surprise": 1}); code != http.StatusBadRequest {
		t.Fatalf("unknown field accepted: %d", code)
	}
}

// ---- TLS edge -------------------------------------------------------------

type pki struct {
	caCert *x509.Certificate
	caKey  *ecdsa.PrivateKey
	pool   *x509.CertPool
}

func newPKI(t *testing.T) *pki {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "lantern-test-ca"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, KeyUsage: x509.KeyUsageCertSign, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	return &pki{caCert: ca, caKey: key, pool: pool}
}

// issue writes a leaf cert for "localhost" valid in [nb, na] to dir.
func (p *pki) issue(t *testing.T, dir string, serial int64, nb, na time.Time) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "localhost"},
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore: nb, NotAfter: na, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, p.caCert, &key.PublicKey, p.caKey)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalECPrivateKey(key)
	// Write via temp+rename, as the kubelet's atomic writer does.
	write := func(name string, blk *pem.Block) {
		tmp := filepath.Join(dir, "."+name+".tmp")
		if err := os.WriteFile(tmp, pem.EncodeToMemory(blk), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("tls.crt", &pem.Block{Type: "CERTIFICATE", Bytes: der})
	write("tls.key", &pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})
	// Make sure the mtime visibly changes even on coarse filesystems.
	future := time.Now().Add(time.Duration(serial) * time.Second)
	_ = os.Chtimes(filepath.Join(dir, "tls.crt"), future, future)
	_ = os.Chtimes(filepath.Join(dir, "tls.key"), future, future)
}

func TestTLSEdgeCertRotationToExpired(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("shop ok"))
	}))
	defer upstream.Close()

	p := newPKI(t)
	dir := t.TempDir()
	p.issue(t, dir, 2, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))

	g := startGate(t, ListenerConfig{
		Name: "edge", Listen: "127.0.0.1:0", Upstream: strings.TrimPrefix(upstream.URL, "http://"),
		Mode: ModeTLSEdge, CertFile: filepath.Join(dir, "tls.crt"), KeyFile: filepath.Join(dir, "tls.key"),
	})
	g.listeners["edge"].certs.every = 0 // re-check on every handshake in tests

	client := func() *http.Client {
		return &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: p.pool, ServerName: "localhost"}, DisableKeepAlives: true,
		}}
	}
	url := "https://" + g.ListenerAddr("edge") + "/"
	resp, err := client().Get(url)
	if err != nil {
		t.Fatalf("valid cert: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "shop ok" {
		t.Fatalf("body %q", body)
	}

	// Rotate to a certificate that expired an hour ago.
	p.issue(t, dir, 3, time.Now().Add(-48*time.Hour), time.Now().Add(-time.Hour))
	_, err = client().Get(url)
	if err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("want x509 expired error, got %v", err)
	}
	_, b := admin(t, g, "GET", "/v1/state", nil)
	if !strings.Contains(string(b), `"expired":true`) {
		t.Fatalf("state should report expired cert: %s", b)
	}

	// 429s on the HTTP edge.
	p.issue(t, dir, 4, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	admin(t, g, "PUT", "/v1/rules/edge", Rule{ErrorRate: 1})
	resp, err = client().Get(url)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("want 429, got %d", resp.StatusCode)
	}
}

func TestConfigValidation(t *testing.T) {
	bad := []Config{
		{},
		{Listeners: []ListenerConfig{{Name: "a", Listen: ":1", Upstream: "b:1", Mode: "udp"}}},
		{Listeners: []ListenerConfig{{Name: "a", Listen: ":1", Upstream: "b:1", Mode: ModeTLSEdge}}},
		{Listeners: []ListenerConfig{
			{Name: "a", Listen: ":1", Upstream: "b:1", Mode: ModeGRPC},
			{Name: "a", Listen: ":2", Upstream: "b:2", Mode: ModeGRPC},
		}},
	}
	for i, c := range bad {
		if _, err := New(c); err == nil {
			t.Errorf("config %d accepted", i)
		}
	}
}

func TestAdminTokenHeader(t *testing.T) {
	up := startGRPCUpstream(t)
	g := startGate(t, ListenerConfig{Name: "x", Listen: "127.0.0.1:0", Upstream: up, Mode: ModeGRPC})
	req, _ := http.NewRequest("GET", "http://"+g.AdminAddr()+"/v1/state", nil)
	req.Header.Set(TokenHeader, token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("token header rejected: %d", resp.StatusCode)
	}
	req.Header.Set(TokenHeader, "wrong")
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token accepted: %d", resp.StatusCode)
	}
}

func TestUpstreamErrorDoesNotNameProxy(t *testing.T) {
	g := startGate(t, ListenerConfig{Name: "cartservice", Listen: "127.0.0.1:0", Upstream: "127.0.0.1:1", Mode: ModeGRPC})
	err := check(healthClient(t, g.ListenerAddr("cartservice")))
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("want UNAVAILABLE, got %v", err)
	}
	if m := err.Error(); strings.Contains(m, "faultgate") || strings.Contains(m, "127.0.0.1:1") || !strings.Contains(m, "connection refused") {
		t.Fatalf("error leaks proxy details or is unrealistic: %s", m)
	}
}
