package pki

import (
	"crypto/tls"
	"crypto/x509"
	"strings"
	"testing"
	"time"
)

func TestGenerate(t *testing.T) {
	now := time.Now()
	b, err := Generate([]string{"frontend-edge", "frontend-edge.boutique.svc"}, now, 365*24*time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(b.CACert) {
		t.Fatal("bad CA PEM")
	}
	verify := func(certPEM, keyPEM []byte) error {
		pair, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			t.Fatal(err)
		}
		leaf, _ := x509.ParseCertificate(pair.Certificate[0])
		_, err = leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "frontend-edge.boutique.svc", CurrentTime: now})
		return err
	}
	if err := verify(b.ValidCert, b.ValidKey); err != nil {
		t.Fatalf("valid leaf does not verify: %v", err)
	}
	err = verify(b.ExpiredCert, b.ExpiredKey)
	if err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired leaf should fail as expired, got %v", err)
	}
}
