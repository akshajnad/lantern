package chaos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/kube"
)

// Prom queries the in-cluster Prometheus through the API server proxy.
type Prom struct{ c *kube.Client }

func (p *Prom) get(ctx context.Context, path string, out any) error {
	code, b, err := p.c.ServiceProxy(ctx, "observability", "kps-prometheus", "http-web", http.MethodGet, path, bytes.NewReader(nil), nil)
	if err != nil {
		return err
	}
	if code != http.StatusOK {
		return fmt.Errorf("prometheus %s: HTTP %d: %.200s", path, code, b)
	}
	var env struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
		Error  string          `json:"error"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		return err
	}
	if env.Status != "success" {
		return fmt.Errorf("prometheus %s: %s", path, env.Error)
	}
	return json.Unmarshal(env.Data, out)
}

// Alert is one active alert instance.
type Alert struct {
	Name     string            `json:"name"`
	Service  string            `json:"service"`
	State    string            `json:"state"` // pending | firing
	ActiveAt time.Time         `json:"active_at"`
	Labels   map[string]string `json:"labels"`
}

// Key identifies an alert instance across polls.
func (a Alert) Key() string {
	keys := make([]string, 0, len(a.Labels))
	for k := range a.Labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString(k + "=" + a.Labels[k] + ",")
	}
	return sb.String()
}

// appAlert reports whether an alert concerns the app (our rules, or default
// kube alerts scoped to the boutique namespace).
func appAlert(l map[string]string) bool {
	// The load generator is test tooling, not part of the system under test.
	if strings.HasPrefix(l["pod"], "loadgenerator") || l["deployment"] == "loadgenerator" || l["service"] == "loadgenerator" {
		return false
	}
	switch l["alertname"] {
	case "ServiceErrorRateHigh", "DependencyErrorRateHigh", "ServiceLatencyP95High", "FrontendTrafficDrop",
		"PodRestarting", "ContainerOOMKilled", "ContainerCPUThrottled", "DeploymentReplicasUnavailable":
		return l["namespace"] == "" || l["namespace"] == kube.AppNamespace
	}
	return l["namespace"] == kube.AppNamespace && strings.HasPrefix(l["alertname"], "Kube")
}

// Alerts returns active (pending or firing) app alerts.
func (p *Prom) Alerts(ctx context.Context) ([]Alert, error) {
	var data struct {
		Alerts []struct {
			Labels   map[string]string `json:"labels"`
			State    string            `json:"state"`
			ActiveAt time.Time         `json:"activeAt"`
		} `json:"alerts"`
	}
	if err := p.get(ctx, "/api/v1/alerts", &data); err != nil {
		return nil, err
	}
	var out []Alert
	for _, a := range data.Alerts {
		if !appAlert(a.Labels) {
			continue
		}
		svc := a.Labels["service"]
		if svc == "" {
			svc = a.Labels["service_name"]
		}
		out = append(out, Alert{Name: a.Labels["alertname"], Service: svc, State: a.State, ActiveAt: a.ActiveAt, Labels: a.Labels})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ActiveAt.Before(out[j].ActiveAt) })
	return out, nil
}

// Firing filters to firing alerts.
func Firing(as []Alert) []Alert {
	var out []Alert
	for _, a := range as {
		if a.State == "firing" {
			out = append(out, a)
		}
	}
	return out
}

// Scalar evaluates an instant query expected to return one number.
func (p *Prom) Scalar(ctx context.Context, q string) (float64, bool, error) {
	var data struct {
		Result []struct {
			Value [2]any `json:"value"`
		} `json:"result"`
	}
	if err := p.get(ctx, "/api/v1/query?query="+url.QueryEscape(q), &data); err != nil {
		return 0, false, err
	}
	if len(data.Result) == 0 {
		return 0, false, nil
	}
	s, _ := data.Result[0].Value[1].(string)
	var f float64
	_, err := fmt.Sscan(s, &f)
	return f, true, err
}
