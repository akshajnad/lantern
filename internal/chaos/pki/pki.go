// Package pki generates the throwaway test PKI for the TLS edge: a CA, a
// currently valid leaf, and a leaf that is already expired. The tls_expired
// fault swaps the edge Secret from the valid pair to the expired one.
package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"time"
)

// Bundle is the generated material, PEM encoded.
type Bundle struct {
	CACert                  []byte
	ValidCert, ValidKey     []byte
	ExpiredCert, ExpiredKey []byte
}

// Generate creates a CA and two leaves for the given DNS names. The expired
// leaf expired `expiredAgo` before now; the valid leaf lasts `validFor`.
func Generate(dnsNames []string, now time.Time, validFor, expiredAgo time.Duration) (*Bundle, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "Lantern Testbed Edge CA", Organization: []string{"Lantern"}},
		NotBefore:             now.Add(-365 * 24 * time.Hour),
		NotAfter:              now.Add(5 * 365 * 24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("ca: %w", err)
	}
	ca, _ := x509.ParseCertificate(caDER)

	leaf := func(nb, na time.Time) (certPEM, keyPEM []byte, err error) {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, nil, err
		}
		tmpl := &x509.Certificate{
			SerialNumber: serial(),
			Subject:      pkix.Name{CommonName: dnsNames[0], Organization: []string{"Online Boutique"}},
			DNSNames:     dnsNames,
			NotBefore:    nb,
			NotAfter:     na,
			KeyUsage:     x509.KeyUsageDigitalSignature,
			ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &k.PublicKey, caKey)
		if err != nil {
			return nil, nil, err
		}
		kb, err := x509.MarshalECPrivateKey(k)
		if err != nil {
			return nil, nil, err
		}
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
			pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), nil
	}
	b := &Bundle{CACert: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})}
	if b.ValidCert, b.ValidKey, err = leaf(now.Add(-24*time.Hour), now.Add(validFor)); err != nil {
		return nil, fmt.Errorf("valid leaf: %w", err)
	}
	// The expired leaf was issued like a normal 90-day cert that has lapsed.
	na := now.Add(-expiredAgo)
	if b.ExpiredCert, b.ExpiredKey, err = leaf(na.Add(-90*24*time.Hour), na); err != nil {
		return nil, fmt.Errorf("expired leaf: %w", err)
	}
	return b, nil
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	return n
}
