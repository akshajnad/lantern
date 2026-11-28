package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/akshajnad/lantern/internal/chaos/kube"
	"github.com/akshajnad/lantern/internal/chaos/pki"
)

// Edge DNS names the certificate must cover.
var edgeNames = []string{
	"frontend-edge.boutique.svc",
	"frontend-edge",
	"frontend-edge.boutique.svc.cluster.local",
	"localhost",
}

func runSetup(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	force := fs.Bool("force", false, "regenerate PKI and tokens even if present")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := kube.New()
	if err != nil {
		return err
	}
	for _, ns := range []string{kube.AppNamespace, kube.ChaosNamespace} {
		if err := c.EnsureNamespace(ctx, ns); err != nil {
			return fmt.Errorf("namespace %s: %w", ns, err)
		}
	}

	_, err = c.K8s.CoreV1().Secrets(kube.ChaosNamespace).Get(ctx, "edge-tls-expired", metav1.GetOptions{})
	switch {
	case err == nil && !*force:
		fmt.Println("setup: edge PKI present (use --force to regenerate)")
	case err != nil && !apierrors.IsNotFound(err):
		return err
	default:
		b, err := pki.Generate(edgeNames, time.Now(), 2*365*24*time.Hour, 36*time.Hour)
		if err != nil {
			return err
		}
		pair := func(crt, key []byte) map[string][]byte {
			return map[string][]byte{corev1.TLSCertKey: crt, corev1.TLSPrivateKeyKey: key}
		}
		steps := []struct {
			desc string
			fn   func() error
		}{
			{"boutique/edge-tls", func() error {
				return c.UpsertSecret(ctx, kube.AppNamespace, "edge-tls", corev1.SecretTypeTLS, pair(b.ValidCert, b.ValidKey))
			}},
			{"boutique/edge-ca", func() error {
				return c.UpsertConfigMap(ctx, kube.AppNamespace, "edge-ca", map[string]string{"ca.crt": string(b.CACert)})
			}},
			{"lantern-chaos/edge-tls-valid", func() error {
				return c.UpsertSecret(ctx, kube.ChaosNamespace, "edge-tls-valid", corev1.SecretTypeTLS, pair(b.ValidCert, b.ValidKey))
			}},
			{"lantern-chaos/edge-tls-expired", func() error {
				return c.UpsertSecret(ctx, kube.ChaosNamespace, "edge-tls-expired", corev1.SecretTypeTLS, pair(b.ExpiredCert, b.ExpiredKey))
			}},
		}
		for _, s := range steps {
			if err := s.fn(); err != nil {
				return fmt.Errorf("%s: %w", s.desc, err)
			}
			fmt.Println("setup: wrote", s.desc)
		}
	}

	_, err = c.K8s.CoreV1().Secrets(kube.AppNamespace).Get(ctx, "faultgate-admin", metav1.GetOptions{})
	if apierrors.IsNotFound(err) || *force {
		var tok [24]byte
		if _, err := rand.Read(tok[:]); err != nil {
			return err
		}
		if err := c.UpsertSecret(ctx, kube.AppNamespace, "faultgate-admin", corev1.SecretTypeOpaque,
			map[string][]byte{"token": []byte(hex.EncodeToString(tok[:]))}); err != nil {
			return err
		}
		fmt.Println("setup: wrote boutique/faultgate-admin")
	} else if err != nil {
		return err
	}
	return nil
}
