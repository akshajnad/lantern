package cloudbackend

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
)

var t0 = time.Date(2026, 11, 28, 20, 0, 0, 0, time.UTC)

func deployAudit(ts time.Time, image, addr string) string {
	obj := map[string]any{"metadata": map[string]any{"name": "frontend", "namespace": "boutique"},
		"spec": map[string]any{"replicas": 1, "template": map[string]any{"spec": map[string]any{"containers": []any{
			map[string]any{"name": "server", "image": image, "env": []any{map[string]any{"name": "CURRENCY_SERVICE_ADDR", "value": addr}}},
		}}}}}
	e := map[string]any{"stage": "ResponseComplete", "verb": "update", "stageTimestamp": ts.Format(time.RFC3339Nano),
		"objectRef":      map[string]any{"resource": "deployments", "namespace": "boutique", "name": "frontend", "apiGroup": "apps"},
		"responseStatus": map[string]any{"code": 200}, "user": map[string]any{"username": "dev@example.com"}, "userAgent": "kubectl/v1.37.3",
		"requestObject": obj}
	b, _ := json.Marshal(e)
	return string(b)
}

type fakeGoogle struct {
	mu       sync.Mutex
	requests []string
	queries  []string
}

func (f *fakeGoogle) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		switch {
		case r.URL.Path == "/v2/entries:list":
			b, _ := io.ReadAll(r.Body)
			var req struct {
				Filter    string `json:"filter"`
				PageToken string `json:"pageToken"`
			}
			_ = json.Unmarshal(b, &req)
			if strings.Contains(req.Filter, `labels."log.file.name"="audit.log"`) {
				_ = json.NewEncoder(w).Encode(map[string]any{"entries": []any{
					map[string]any{"timestamp": t0.Add(-10 * time.Minute), "resource": map[string]any{"type": "generic_node"}, "labels": map[string]string{"log.file.name": "audit.log"}, "textPayload": deployAudit(t0.Add(-10*time.Minute), "lantern/frontend:v0.10.8", "currencyservice:7001")},
					map[string]any{"timestamp": t0.Add(-3 * time.Hour), "textPayload": deployAudit(t0.Add(-3*time.Hour), "lantern/frontend:v0.10.7", "currencyservice:7000")},
				}})
				return
			}
			if req.PageToken == "" {
				_ = json.NewEncoder(w).Encode(map[string]any{"nextPageToken": "p2", "entries": []any{
					// Live Telemetry API shape: generic_task, no severity, level only in the raw line.
					map[string]any{"timestamp": t0.Add(-1 * time.Minute), "textPayload": `{"severity":"error","message":"failed to get currency: connection refused"}`,
						"labels": map[string]string{"log.iostream": "stdout"}, "resource": map[string]any{"type": "generic_task", "labels": map[string]string{"namespace": "boutique", "job": "frontend", "task_id": "boutique.frontend-abc.server"}}},
				}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"entries": []any{
				map[string]any{"timestamp": t0.Add(-2 * time.Minute), "severity": "INFO", "jsonPayload": map[string]any{"message": "request complete"},
					"resource": map[string]any{"type": "k8s_container", "labels": map[string]string{"namespace_name": "boutique", "container_name": "cartservice"}}},
			}})
		case strings.HasSuffix(r.URL.Path, "/prometheus/api/v1/query_range"):
			q := r.URL.Query().Get("query")
			f.mu.Lock()
			f.queries = append(f.queries, q)
			f.mu.Unlock()
			res := []any{map[string]any{"metric": map[string]string{"service_name": "frontend"}, "values": [][2]any{{float64(t0.Add(-time.Minute).Unix()), "0.42"}, {float64(t0.Unix()), "NaN"}}}}
			if strings.Contains(q, "traces_service_graph_request_total") {
				res = []any{map[string]any{"metric": map[string]string{"client": "frontend", "server": "currencyservice"}, "values": [][2]any{{float64(t0.Add(-time.Minute).Unix()), "3"}}}}
			}
			if strings.Contains(q, "kube_deployment_spec_replicas") {
				res = []any{
					map[string]any{"metric": map[string]string{"deployment": "frontend"}, "values": [][2]any{{float64(t0.Add(-time.Minute).Unix()), "1"}}},
					map[string]any{"metric": map[string]string{"deployment": "currencyservice"}, "values": [][2]any{{float64(t0.Add(-time.Minute).Unix()), "1"}}},
				}
			}
			if strings.Contains(q, "kube_pod_container_status_last_terminated_reason") {
				res = []any{}
			}
			if strings.Contains(q, "kube_pod_container_status_restarts_total") {
				res = []any{map[string]any{"metric": map[string]string{"metric_namespace": "boutique", "pod": "cartservice-6f9b8c7d5d-x2x9q"}, "values": [][2]any{{float64(t0.Add(-time.Minute).Unix()), "2"}}}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "matrix", "result": res}})
		case strings.HasSuffix(r.URL.Path, "/traces"):
			span := func(id, parent, svc, kind string, labels map[string]string) map[string]any {
				l := map[string]string{"service.name": svc}
				for k, v := range labels {
					l[k] = v
				}
				return map[string]any{"spanId": id, "parentSpanId": parent, "kind": kind, "name": "hipstershop.CurrencyService/Convert",
					"startTime": t0.Add(-90 * time.Second), "endTime": t0.Add(-89 * time.Second), "labels": l}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"traces": []any{map[string]any{"traceId": "t1", "spans": []any{
				span("1", "", "frontend", "RPC_CLIENT", map[string]string{"/error/message": "connection refused"}),
				span("2", "1", "currencyservice", "RPC_SERVER", nil),
			}}}})
		case strings.HasSuffix(r.URL.Path, "/alerts"):
			_ = json.NewEncoder(w).Encode(map[string]any{"alerts": []any{map[string]any{
				"name": "projects/p/alerts/a1", "state": "OPEN", "openTime": t0.Add(-30 * time.Second),
				"policy": map[string]any{"displayName": "ServiceErrorRateHigh"}, "metric": map[string]any{"labels": map[string]string{"service_name": "frontend"}},
			}}})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
}

func newTestBackend(t *testing.T) (*Backend, *fakeGoogle) {
	f := &fakeGoogle{}
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	b, err := New(context.Background(), Config{Project: "p", LoggingURL: srv.URL, MonitoringURL: srv.URL, TraceURL: srv.URL,
		HTTP: srv.Client(), Now: func() time.Time { return t0 }})
	if err != nil {
		t.Fatal(err)
	}
	return b, f
}

func TestLogsMapEntriesAndPage(t *testing.T) {
	b, _ := newTestBackend(t)
	r, err := b.Logs(context.Background(), obs.LogQuery{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 2 {
		t.Fatalf("want 2 lines across 2 pages, got %+v", r.Lines)
	}
	got := map[string]obs.LogLine{}
	for _, l := range r.Lines {
		got[l.Service] = l
	}
	if l := got["frontend"]; l.Severity != "error" || !strings.Contains(l.Body, "connection refused") || !strings.HasPrefix(l.ID, "ev:log:") || l.Pod != "frontend-abc" {
		t.Fatalf("frontend line mapped wrong: %+v", l)
	}
	if l := got["cartservice"]; l.Body != "request complete" || l.Severity != "info" {
		t.Fatalf("jsonPayload / resource fallback mapped wrong: %+v", l)
	}
}

func TestChangesComeFromTheAuditLog(t *testing.T) {
	b, _ := newTestBackend(t)
	r, err := b.Changes(context.Background(), obs.ChangeQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Changes) != 1 {
		t.Fatalf("want the in-window deploy only (the 3h-old one is its baseline), got %+v", r.Changes)
	}
	d := strings.Join(r.Changes[0].Diff, "; ")
	if !strings.Contains(d, "v0.10.7 -> lantern/frontend:v0.10.8") || !strings.Contains(d, `"currencyservice:7000" -> "currencyservice:7001"`) {
		t.Fatalf("diff against the previous audited version is wrong: %s", d)
	}
}

func TestMetricsRewriteNamespaceForGMP(t *testing.T) {
	b, f := newTestBackend(t)
	r, err := b.Metrics(context.Background(), obs.MetricQuery{Metric: "container_restarts"})
	if err != nil {
		t.Fatal(err)
	}
	q := f.queries[len(f.queries)-1]
	if !strings.Contains(q, `metric_namespace="boutique"`) || strings.Contains(q, `{namespace="boutique"`) {
		t.Fatalf("query not rewritten for GMP: %s", q)
	}
	if len(r.Series) != 1 || r.Series[0].Labels["namespace"] != "boutique" {
		t.Fatalf("metric_namespace not mapped back: %+v", r.Series)
	}
	m, err := b.Metrics(context.Background(), obs.MetricQuery{Metric: "server_error_ratio"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Series) != 1 || len(m.Series[0].Points) != 1 {
		t.Fatalf("NaN point should be dropped: %+v", m.Series)
	}
	if _, err := b.Metrics(context.Background(), obs.MetricQuery{Metric: "rm -rf"}); err == nil {
		t.Fatal("only catalog metrics may be queried")
	}
}

func TestMetricWithNoSeriesIsNoDataNotAnError(t *testing.T) {
	b, _ := newTestBackend(t)
	res, err := b.Metrics(context.Background(), obs.MetricQuery{Metric: "last_terminated"})
	if err != nil {
		t.Fatalf("no series should mean no data, got %v", err)
	}
	if len(res.Series) != 0 {
		t.Fatalf("want no series, got %d", len(res.Series))
	}
	if _, err := b.Metrics(context.Background(), obs.MetricQuery{Metric: "not_in_catalog"}); err == nil {
		t.Fatal("unknown metric accepted")
	}
}

func TestTracesTopologyAndAlerts(t *testing.T) {
	b, _ := newTestBackend(t)
	ctx := context.Background()
	tr, err := b.Traces(ctx, obs.TraceQuery{ErrorsOnly: true, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Traces) != 1 {
		t.Fatalf("want 1 error trace, got %d", len(tr.Traces))
	}
	var errSpan bool
	for _, s := range tr.Traces[0].Spans {
		errSpan = errSpan || (s.Service == "frontend" && s.Status == "error" && s.Message == "connection refused")
	}
	if !errSpan {
		t.Fatalf("error span not mapped: %+v", tr.Traces[0].Spans)
	}
	topo, err := b.Topology(ctx, obs.TopologyQuery{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range topo.Edges {
		if e.From == "frontend" && e.To == "currencyservice" {
			found = len(e.Sources) == 2
		}
	}
	if !found {
		t.Fatalf("want frontend->currencyservice seen in traces and servicegraph, got %+v", topo.Edges)
	}
	var names []string
	for _, n := range topo.Nodes {
		names = append(names, n.Name)
	}
	if strings.Join(names, ",") != "currencyservice,frontend" {
		t.Fatalf("want nodes from kube-state-metrics deployments, got %v", names)
	}
	al, err := b.Alerts(ctx, obs.AlertQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(al.Alerts) != 1 || al.Alerts[0].Name != "ServiceErrorRateHigh" || al.Alerts[0].Service != "frontend" {
		t.Fatalf("alert mapped wrong: %+v", al.Alerts)
	}
}

// The backend must never write: only GETs and the Logging list POST.
func TestReadOnlyRequests(t *testing.T) {
	b, f := newTestBackend(t)
	ctx := context.Background()
	_, _ = b.Logs(ctx, obs.LogQuery{})
	_, _ = b.Changes(ctx, obs.ChangeQuery{})
	_, _ = b.Metrics(ctx, obs.MetricQuery{Metric: "request_rate"})
	_, _ = b.Traces(ctx, obs.TraceQuery{})
	_, _ = b.Topology(ctx, obs.TopologyQuery{})
	_, _ = b.Alerts(ctx, obs.AlertQuery{})
	for _, r := range f.requests {
		if !strings.HasPrefix(r, "GET ") && r != "POST /v2/entries:list" {
			t.Fatalf("non-read request: %s", r)
		}
	}
	if len(f.requests) < 6 {
		t.Fatalf("too few requests recorded: %v", f.requests)
	}
}

func TestSpanStatusFromLiveAttributes(t *testing.T) {
	cases := []struct {
		labels map[string]string
		kind   string
		want   string
	}{
		{map[string]string{"rpc.response.status_code": "UNAVAILABLE"}, "client", "error"}, // Go SDK, live 2026-11-29
		{map[string]string{"rpc.response.status_code": "OK"}, "client", "ok"},
		{map[string]string{"rpc.grpc.status_code": "14"}, "server", "error"}, // Node: UNAVAILABLE
		{map[string]string{"rpc.grpc.status_code": "5"}, "server", "ok"},     // NOT_FOUND is not a server error
		{map[string]string{"rpc.grpc.status_code": "5"}, "client", "error"},
		{map[string]string{"rpc.grpc.status_code": "0"}, "server", "ok"},
		{map[string]string{"http.response.status_code": "503"}, "server", "error"},
		{map[string]string{"http.response.status_code": "404"}, "server", "ok"},
		{map[string]string{}, "server", ""},
	}
	for _, c := range cases {
		if got, _ := spanStatus(c.labels, c.kind); got != c.want {
			t.Errorf("%v (%s): got %q want %q", c.labels, c.kind, got, c.want)
		}
	}
}

func TestRetriesRateLimitedReads(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"traces":[]}`)
	}))
	defer srv.Close()
	b, err := New(context.Background(), Config{Project: "p", TraceURL: srv.URL, LoggingURL: srv.URL, MonitoringURL: srv.URL, HTTP: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.traces(context.Background(), t0.Add(-time.Minute), t0, "", 10); err != nil || calls != 2 {
		t.Fatalf("want one retry after 429, got calls=%d err=%v", calls, err)
	}
}
