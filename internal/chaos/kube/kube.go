// Package kube wraps the Kubernetes client used by the chaos injector.
package kube

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	// AppNamespace is the only namespace faults may touch (plus kube-system
	// for CoreDNS, see DNS fault).
	AppNamespace = "boutique"
	// ChaosNamespace holds injector-private material (expired cert, CA key).
	// It is never collected by the OTel agent or exposed via obs-mcp.
	ChaosNamespace = "lantern-chaos"
	// KubeContext pins every call to the kind testbed, so a stray kubeconfig
	// can never point the injector at a real cluster.
	KubeContext = "kind-lantern"
)

// Client bundles the typed clientset and REST config.
type Client struct {
	K8s  kubernetes.Interface
	REST *rest.Config
}

// New builds a client for the kind-lantern context only.
func New() (*Client, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules,
		&clientcmd.ConfigOverrides{CurrentContext: KubeContext}).ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("kubeconfig context %q: %w", KubeContext, err)
	}
	cfg.UserAgent = "kubectl/v1.37.3 (darwin/arm64)" // indistinguishable from an operator
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &Client{K8s: cs, REST: cfg}, nil
}

// EnsureNamespace creates ns if missing.
func (c *Client) EnsureNamespace(ctx context.Context, ns string) error {
	_, err := c.K8s.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		return nil
	}
	return err
}

// UpsertSecret creates or replaces a Secret's data.
func (c *Client) UpsertSecret(ctx context.Context, ns, name string, typ corev1.SecretType, data map[string][]byte) error {
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns}, Type: typ, Data: data}
	_, err := c.K8s.CoreV1().Secrets(ns).Create(ctx, s, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		cur, gerr := c.K8s.CoreV1().Secrets(ns).Get(ctx, name, metav1.GetOptions{})
		if gerr != nil {
			return gerr
		}
		cur.Data = data
		_, err = c.K8s.CoreV1().Secrets(ns).Update(ctx, cur, metav1.UpdateOptions{FieldManager: "kubectl-edit"})
	}
	return err
}

// UpsertConfigMap creates or replaces a ConfigMap's data.
func (c *Client) UpsertConfigMap(ctx context.Context, ns, name string, data map[string]string) error {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns}, Data: data}
	_, err := c.K8s.CoreV1().ConfigMaps(ns).Create(ctx, cm, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) {
		cur, gerr := c.K8s.CoreV1().ConfigMaps(ns).Get(ctx, name, metav1.GetOptions{})
		if gerr != nil {
			return gerr
		}
		cur.Data = data
		_, err = c.K8s.CoreV1().ConfigMaps(ns).Update(ctx, cur, metav1.UpdateOptions{FieldManager: "kubectl-edit"})
	}
	return err
}

// ServiceProxy calls an in-cluster Service's HTTP endpoint through the API
// server's service proxy, so the injector needs no port-forwards.
func (c *Client) ServiceProxy(ctx context.Context, ns, svc, port, method, path string, body io.Reader, headers map[string]string) (int, []byte, error) {
	rc, err := rest.HTTPClientFor(c.REST)
	if err != nil {
		return 0, nil, err
	}
	url := fmt.Sprintf("%s/api/v1/namespaces/%s/services/%s:%s/proxy%s", c.REST.Host, ns, svc, port, path)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return 0, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := rc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	return resp.StatusCode, b, err
}
