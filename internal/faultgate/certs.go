package faultgate

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"sync"
	"time"
)

// certReloader serves a certificate loaded from disk, re-reading the files at
// most every `every`. Kubernetes updates mounted Secrets in place, so rotating
// the Secret (to an expired cert, or back) takes effect without a restart.
type certReloader struct {
	certFile, keyFile string
	every             time.Duration

	mu       sync.Mutex
	cert     *tls.Certificate
	leaf     *x509.Certificate
	checked  time.Time
	modCert  time.Time
	modKey   time.Time
	loadErrs int
}

func newCertReloader(certFile, keyFile string, every time.Duration) *certReloader {
	return &certReloader{certFile: certFile, keyFile: keyFile, every: every}
}

func (c *certReloader) current() (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cert != nil && time.Since(c.checked) < c.every {
		return c.cert, nil
	}
	c.checked = time.Now()
	ci, err1 := os.Stat(c.certFile)
	ki, err2 := os.Stat(c.keyFile)
	if err1 == nil && err2 == nil && c.cert != nil && ci.ModTime().Equal(c.modCert) && ki.ModTime().Equal(c.modKey) {
		return c.cert, nil
	}
	pair, err := tls.LoadX509KeyPair(c.certFile, c.keyFile)
	if err != nil {
		c.loadErrs++
		if c.cert != nil {
			return c.cert, nil // keep serving the last good pair mid-rotation
		}
		return nil, fmt.Errorf("load key pair: %w", err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("parse leaf: %w", err)
	}
	pair.Leaf = leaf
	c.cert, c.leaf = &pair, leaf
	if ci != nil {
		c.modCert = ci.ModTime()
	}
	if ki != nil {
		c.modKey = ki.ModTime()
	}
	return c.cert, nil
}

// CertInfo describes the certificate currently served.
type CertInfo struct {
	Subject   string    `json:"subject"`
	NotBefore time.Time `json:"not_before"`
	NotAfter  time.Time `json:"not_after"`
	Expired   bool      `json:"expired"`
	Serial    string    `json:"serial"`
}

func (c *certReloader) info() (CertInfo, error) {
	if _, err := c.current(); err != nil {
		return CertInfo{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return CertInfo{
		Subject:   c.leaf.Subject.String(),
		NotBefore: c.leaf.NotBefore,
		NotAfter:  c.leaf.NotAfter,
		Expired:   time.Now().After(c.leaf.NotAfter),
		Serial:    c.leaf.SerialNumber.String(),
	}, nil
}
