package chaos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/akshajnad/lantern/internal/chaos/kube"
	"github.com/akshajnad/lantern/internal/faultgate"
)

// Gate drives faultgate's admin API through the API server service proxy.
type Gate struct {
	c     *kube.Client
	token string
}

// NewGate reads the admin token from the boutique/faultgate-admin Secret.
func NewGate(ctx context.Context, c *kube.Client) (*Gate, error) {
	s, err := c.K8s.CoreV1().Secrets(kube.AppNamespace).Get(ctx, "faultgate-admin", metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("faultgate admin token: %w", err)
	}
	return &Gate{c: c, token: string(s.Data["token"])}, nil
}

func (g *Gate) do(ctx context.Context, method, path string, in, out any) error {
	var body *bytes.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	} else {
		body = bytes.NewReader(nil)
	}
	code, resp, err := g.c.ServiceProxy(ctx, kube.AppNamespace, "faultgate-admin", "admin", method, path, body,
		map[string]string{faultgate.TokenHeader: g.token, "Content-Type": "application/json"})
	if err != nil {
		return fmt.Errorf("faultgate %s %s: %w", method, path, err)
	}
	if code >= 300 {
		return fmt.Errorf("faultgate %s %s: HTTP %d: %s", method, path, code, resp)
	}
	if out != nil && len(resp) > 0 {
		return json.Unmarshal(resp, out)
	}
	return nil
}

// SetRule activates a rule on one listener.
func (g *Gate) SetRule(ctx context.Context, listener string, r faultgate.Rule) error {
	return g.do(ctx, http.MethodPut, "/v1/rules/"+listener, r, nil)
}

// ClearRule puts one listener back into passthrough.
func (g *Gate) ClearRule(ctx context.Context, listener string) error {
	return g.do(ctx, http.MethodDelete, "/v1/rules/"+listener, nil, nil)
}

// ClearAll puts every listener back into passthrough.
func (g *Gate) ClearAll(ctx context.Context) error {
	return g.do(ctx, http.MethodDelete, "/v1/rules", nil, nil)
}

// Drop closes all live connections on a listener and returns how many.
func (g *Gate) Drop(ctx context.Context, listener string) (int, error) {
	var out map[string]int
	err := g.do(ctx, http.MethodPost, "/v1/listeners/"+listener+"/drop", nil, &out)
	return out["dropped"], err
}

// State returns every listener's state.
func (g *Gate) State(ctx context.Context) ([]faultgate.ListenerState, error) {
	var out []faultgate.ListenerState
	err := g.do(ctx, http.MethodGet, "/v1/state", nil, &out)
	return out, err
}

// ResolveResult is the gate's view of a DNS lookup.
type ResolveResult struct {
	Host     string   `json:"host"`
	Addrs    []string `json:"addrs"`
	Error    string   `json:"error,omitempty"`
	NotFound bool     `json:"not_found,omitempty"`
}

// Resolve performs a DNS lookup from inside the cluster.
func (g *Gate) Resolve(ctx context.Context, host string) (ResolveResult, error) {
	var out ResolveResult
	err := g.do(ctx, http.MethodGet, "/v1/resolve?host="+url.QueryEscape(host), nil, &out)
	return out, err
}

// Toxiproxy drives the toxiproxy API through the service proxy.
type Toxiproxy struct{ c *kube.Client }

func (t *Toxiproxy) do(ctx context.Context, method, path string, in any) error {
	var body *bytes.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	} else {
		body = bytes.NewReader(nil)
	}
	code, resp, err := t.c.ServiceProxy(ctx, kube.AppNamespace, "toxiproxy-api", "api", method, path, body,
		map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return fmt.Errorf("toxiproxy %s %s: %w", method, path, err)
	}
	if code >= 300 && !(method == http.MethodDelete && code == http.StatusNotFound) {
		return fmt.Errorf("toxiproxy %s %s: HTTP %d: %s", method, path, code, resp)
	}
	return nil
}

const toxicName = "latency_downstream"

// AddLatency adds a latency toxic to a proxy.
func (t *Toxiproxy) AddLatency(ctx context.Context, proxy string, latencyMs, jitterMs int) error {
	return t.do(ctx, http.MethodPost, "/proxies/"+proxy+"/toxics", map[string]any{
		"name": toxicName, "type": "latency", "stream": "downstream", "toxicity": 1.0,
		"attributes": map[string]int{"latency": latencyMs, "jitter": jitterMs},
	})
}

// RemoveLatency removes the latency toxic (idempotent).
func (t *Toxiproxy) RemoveLatency(ctx context.Context, proxy string) error {
	return t.do(ctx, http.MethodDelete, "/proxies/"+proxy+"/toxics/"+toxicName, nil)
}

// Bounce disables and re-enables a proxy, closing every live connection.
func (t *Toxiproxy) Bounce(ctx context.Context, proxy string) error {
	if err := t.do(ctx, http.MethodPost, "/proxies/"+proxy, map[string]bool{"enabled": false}); err != nil {
		return err
	}
	return t.do(ctx, http.MethodPost, "/proxies/"+proxy, map[string]bool{"enabled": true})
}
