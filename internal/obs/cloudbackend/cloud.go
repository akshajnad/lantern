// Package cloudbackend serves obs.Backend from Google Cloud Observability:
// Cloud Logging (app logs and the kube-apiserver audit log), Managed Service
// for Prometheus (the same PromQL metric catalog as local), Cloud Trace, and
// Cloud Monitoring alerts. The kind collector exports a filtered slice of
// telemetry there during demo windows (ADR-004, docs/CLOUD.md).
//
// Like the live backend, each call fetches only the requested window, wraps
// it as a transient fixture and delegates to the replay backend, so cloud,
// live and replay modes filter and identify evidence identically.
//
// It is read-only by construction: every request is a GET or a list/query
// POST, and the service account behind it holds only viewer roles.
package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2/google"

	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
)

// Config selects the project and (for tests) the API endpoints.
type Config struct {
	Project string
	// Endpoints default to the public Google APIs.
	LoggingURL, MonitoringURL, TraceURL string
	HTTP                                *http.Client // default: ADC with read-only scopes
	Now                                 func() time.Time
	// Rewrite adapts a catalog PromQL query to how the exported metrics are
	// labeled in Managed Prometheus (default: RewriteForGMP).
	Rewrite func(string) string
	// MaxLogEntries caps one log fetch (default 20000).
	MaxLogEntries int
}

// Backend is an obs.Backend over Google Cloud Observability.
type Backend struct {
	c Config

	// Cloud Trace's read quota is small and one investigation asks for the
	// same window several times (traces, topology), so windows are cached.
	mu    sync.Mutex
	spans map[[2]int64][]replay.Span
}

// Read-only scopes: the token can't write anything even if the service
// account's roles were widened by mistake.
var scopes = []string{
	"https://www.googleapis.com/auth/logging.read",
	"https://www.googleapis.com/auth/monitoring.read",
	"https://www.googleapis.com/auth/trace.readonly",
}

// New builds a backend using Application Default Credentials.
func New(ctx context.Context, c Config) (*Backend, error) {
	if c.Project == "" {
		return nil, fmt.Errorf("cloudbackend: project is required")
	}
	if c.HTTP == nil {
		hc, err := google.DefaultClient(ctx, scopes...)
		if err != nil {
			return nil, fmt.Errorf("cloudbackend: credentials: %w", err)
		}
		hc.Timeout = 60 * time.Second
		c.HTTP = hc
	}
	if c.LoggingURL == "" {
		c.LoggingURL = "https://logging.googleapis.com"
	}
	if c.MonitoringURL == "" {
		c.MonitoringURL = "https://monitoring.googleapis.com"
	}
	if c.TraceURL == "" {
		c.TraceURL = "https://cloudtrace.googleapis.com"
	}
	if c.Now == nil {
		c.Now = func() time.Time { return time.Now().UTC() }
	}
	if c.Rewrite == nil {
		c.Rewrite = RewriteForGMP
	}
	if c.MaxLogEntries <= 0 {
		c.MaxLogEntries = 20000
	}
	return &Backend{c: c}, nil
}

func (b *Backend) Now() time.Time { return b.c.Now() }

func (b *Backend) MetricNames() []string {
	out := make([]string, 0, len(replay.MetricCatalog))
	for n := range replay.MetricCatalog {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (b *Backend) view(fx *replay.Fixture, start, end time.Time) *replaybackend.Backend {
	fx.Manifest.Window = replay.Window{Start: start, End: end}
	fx.Manifest.AlertTime = end.Add(-replaybackend.PageDelay)
	return replaybackend.New(fx, replaybackend.WithClock(func() time.Time { return end }))
}

// --- HTTP ----------------------------------------------------------------------

func (b *Backend) do(ctx context.Context, method, u string, body any, out any) error {
	var payload []byte
	if body != nil {
		j, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = j
	}
	// 429 and 5xx are retried: Cloud Trace in particular rate-limits reads.
	backoff := time.Second
	for attempt := 0; ; attempt++ {
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, rd)
		if err != nil {
			return err
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := b.c.HTTP.Do(req)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if err != nil {
			return err
		}
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode/100 == 5
		if retryable && attempt < 4 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
			continue
		}
		if resp.StatusCode/100 != 2 {
			return fmt.Errorf("%s %s: HTTP %d: %s", method, redact(u), resp.StatusCode, truncate(string(data), 300))
		}
		return json.Unmarshal(data, out)
	}
}

func redact(u string) string {
	if i := strings.IndexByte(u, '?'); i >= 0 {
		return u[:i]
	}
	return u
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

// --- Cloud Logging -------------------------------------------------------------

// Log filters. OTLP-ingested entries carry the collector's resource
// attributes; k8s ones map onto the k8s_container resource.
const (
	// Shapes verified against live Telemetry API entries (2026-11-29): app
	// logs land as resource.type=generic_task with job=<service> and
	// namespace; the audit log's parsed JSON becomes entry labels, with the
	// receiver's log.file.name and the raw line as textPayload.
	appLogFilter   = `resource.type="generic_task" AND resource.labels.namespace="boutique"`
	auditLogFilter = `labels."log.file.name"="audit.log"`
)

type logEntry struct {
	Timestamp   time.Time         `json:"timestamp"`
	Severity    string            `json:"severity"`
	TextPayload string            `json:"textPayload"`
	JSONPayload map[string]any    `json:"jsonPayload"`
	Labels      map[string]string `json:"labels"`
	Resource    struct {
		Type   string            `json:"type"`
		Labels map[string]string `json:"labels"`
	} `json:"resource"`
}

// pod returns the pod name; generic_task entries carry it in task_id as
// <namespace>.<pod>.<container>.
func (e logEntry) pod() string {
	if p := e.Resource.Labels["pod_name"]; p != "" {
		return p
	}
	if parts := strings.Split(e.Resource.Labels["task_id"], "."); len(parts) == 3 {
		return parts[1]
	}
	return ""
}

func (e logEntry) container() string {
	if c := e.Resource.Labels["container_name"]; c != "" {
		return c
	}
	if parts := strings.Split(e.Resource.Labels["task_id"], "."); len(parts) == 3 {
		return parts[2]
	}
	return ""
}

func (e logEntry) severity() string {
	if s := severityMap[e.Severity]; s != "" {
		return s
	}
	return replay.SeverityOf(e.body())
}

func (e logEntry) body() string {
	if e.TextPayload != "" {
		return e.TextPayload
	}
	for _, k := range []string{"message", "msg", "body"} {
		if s, ok := e.JSONPayload[k].(string); ok && s != "" {
			return s
		}
	}
	if len(e.JSONPayload) > 0 {
		j, _ := json.Marshal(e.JSONPayload)
		return string(j)
	}
	return ""
}

func (e logEntry) service() string {
	if s := e.Resource.Labels["job"]; s != "" {
		return s
	}
	for _, k := range []string{"service.name", "service_name", "k8s.deployment.name"} {
		if s := e.Labels[k]; s != "" {
			return s
		}
	}
	return e.Resource.Labels["container_name"]
}

var severityMap = map[string]string{"DEBUG": "debug", "INFO": "info", "NOTICE": "info", "WARNING": "warn",
	"ERROR": "error", "CRITICAL": "fatal", "ALERT": "fatal", "EMERGENCY": "fatal"}

func (b *Backend) entries(ctx context.Context, filter string, start, end time.Time, fn func(logEntry)) error {
	f := fmt.Sprintf(`(%s) AND timestamp>="%s" AND timestamp<="%s"`, filter, start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano))
	req := map[string]any{"resourceNames": []string{"projects/" + b.c.Project}, "filter": f, "orderBy": "timestamp desc", "pageSize": 1000}
	for n := 0; n < b.c.MaxLogEntries; {
		var resp struct {
			Entries       []logEntry `json:"entries"`
			NextPageToken string     `json:"nextPageToken"`
		}
		if err := b.do(ctx, http.MethodPost, b.c.LoggingURL+"/v2/entries:list", req, &resp); err != nil {
			return fmt.Errorf("cloud logging: %w", err)
		}
		for _, e := range resp.Entries {
			fn(e)
		}
		n += len(resp.Entries)
		if resp.NextPageToken == "" {
			return nil
		}
		req["pageToken"] = resp.NextPageToken
	}
	return nil
}

func (b *Backend) Logs(ctx context.Context, q obs.LogQuery) (obs.LogResult, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	var ls []replay.LogRecord
	err := b.entries(ctx, appLogFilter, start, end, func(e logEntry) {
		ls = append(ls, replay.LogRecord{TS: e.Timestamp.UTC(), Service: e.service(), Pod: e.pod(),
			Container: e.container(), Severity: e.severity(), Body: e.body()})
	})
	if err != nil {
		return obs.LogResult{}, err
	}
	return b.view(&replay.Fixture{Logs: ls}, start, end).Logs(ctx, q)
}

func (b *Backend) Changes(ctx context.Context, q obs.ChangeQuery) (obs.ChangeResult, error) {
	start, end := q.Resolve(b.Now(), 2*time.Hour)
	var lines []string
	// Look back 6h for each object's previous version (no snapshot in cloud).
	err := b.entries(ctx, auditLogFilter, start.Add(-6*time.Hour), end, func(e logEntry) {
		if s := e.body(); s != "" {
			lines = append(lines, s)
		}
	})
	if err != nil {
		return obs.ChangeResult{}, err
	}
	return b.view(&replay.Fixture{Changes: replay.ChangesFromAudit(lines, start, replay.Snapshot{})}, start, end).Changes(ctx, q)
}

// --- Managed Service for Prometheus ---------------------------------------------

// RewriteForGMP adapts catalog queries to Managed Prometheus labeling: GMP
// reserves `namespace` for the monitored resource, and the OTel GMP exporter
// renames a metric's own `namespace` label to `metric_namespace` (verified on
// live data 2026-11-29; GMP's managed collection uses `exported_namespace`).
func RewriteForGMP(q string) string {
	return strings.NewReplacer(`{namespace="boutique"`, `{metric_namespace="boutique"`,
		`by (namespace, pod)`, `by (metric_namespace, pod)`).Replace(q)
}

type promSeries struct {
	Metric map[string]string `json:"metric"`
	Values [][2]any          `json:"values"`
}

func (b *Backend) promRange(ctx context.Context, q string, start, end time.Time) ([]promSeries, error) {
	v := url.Values{"query": {q}, "start": {strconv.FormatInt(start.Unix(), 10)}, "end": {strconv.FormatInt(end.Unix(), 10)}, "step": {"15"}}
	var resp struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Data   struct {
			Result []promSeries `json:"result"`
		} `json:"data"`
	}
	u := fmt.Sprintf("%s/v1/projects/%s/location/global/prometheus/api/v1/query_range?%s", b.c.MonitoringURL, b.c.Project, v.Encode())
	if err := b.do(ctx, http.MethodGet, u, nil, &resp); err != nil {
		return nil, fmt.Errorf("managed prometheus: %w", err)
	}
	if resp.Status != "success" {
		return nil, fmt.Errorf("managed prometheus: %s", resp.Error)
	}
	return resp.Data.Result, nil
}

func (b *Backend) series(ctx context.Context, names []string, start, end time.Time) ([]replay.Series, error) {
	var out []replay.Series
	for _, name := range names {
		q, ok := replay.MetricCatalog[name]
		if !ok {
			return nil, fmt.Errorf("unknown metric %q", name)
		}
		res, err := b.promRange(ctx, b.c.Rewrite(q), start, end)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, s := range res {
			delete(s.Metric, "__name__")
			if ns, ok := s.Metric["metric_namespace"]; ok {
				s.Metric["namespace"] = ns
				delete(s.Metric, "metric_namespace")
			}
			ser := replay.Series{Metric: name, Labels: s.Metric}
			for _, v := range s.Values {
				ts, _ := v[0].(float64)
				str, _ := v[1].(string)
				f, err := strconv.ParseFloat(str, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
					continue
				}
				ser.Points = append(ser.Points, replay.Point{T: int64(ts), V: f})
			}
			if len(ser.Points) > 0 {
				out = append(out, ser)
			}
		}
	}
	return out, nil
}

func (b *Backend) Metrics(ctx context.Context, q obs.MetricQuery) (obs.MetricResult, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	ss, err := b.series(ctx, []string{q.Metric}, start, end)
	if err != nil {
		return obs.MetricResult{}, err
	}
	if len(ss) == 0 {
		// A catalog metric with no series in the window is "no data", not an
		// error (no OOM kills during a CPU fault, or export just turned on).
		return obs.MetricResult{Series: []obs.Series{}}, nil
	}
	return b.view(&replay.Fixture{Metrics: ss}, start, end).Metrics(ctx, q)
}

// --- Cloud Trace ------------------------------------------------------------------

type traceSpan struct {
	SpanID       string            `json:"spanId"`
	Kind         string            `json:"kind"`
	Name         string            `json:"name"`
	StartTime    time.Time         `json:"startTime"`
	EndTime      time.Time         `json:"endTime"`
	ParentSpanID string            `json:"parentSpanId"`
	Labels       map[string]string `json:"labels"`
}

func spanKind(k string, labels map[string]string) string {
	switch {
	case k == "RPC_SERVER" || labels["span.kind"] == "server":
		return "server"
	case k == "RPC_CLIENT" || labels["span.kind"] == "client":
		return "client"
	}
	return "internal"
}

func spanService(l map[string]string) string {
	for _, k := range []string{"service.name", "g.co/r/generic_task/job", "g.co/gae/app/module"} {
		if s := l[k]; s != "" {
			return s
		}
	}
	return ""
}

// spanStatus reads a span's outcome. Cloud Trace's v1 read API doesn't expose
// the OTel status, so it follows the semantic conventions from attributes:
// Go SDKs write rpc.response.status_code (OK, UNAVAILABLE, ...), Node and
// Java write rpc.grpc.status_code (0, 14, ...); HTTP errors are 5xx (server)
// or 4xx (client). Verified against live spans 2026-11-29.
func spanStatus(l map[string]string, kind string) (string, string) {
	msg := l["/error/message"]
	if msg == "" {
		msg = l["otel.status_description"]
	}
	switch {
	case l["/error/name"] != "" || msg != "" || l["otel.status_code"] == "ERROR" || l["error"] == "true":
		return "error", msg
	case l["otel.status_code"] == "OK":
		return "ok", ""
	}
	if code := grpcCode(l); code != "" {
		if code != "OK" && (kind == "client" || serverGRPCError[code]) {
			return "error", code
		}
		return "ok", ""
	}
	if c, err := strconv.Atoi(l["http.response.status_code"]); err == nil {
		if c >= 500 || (kind == "client" && c >= 400) {
			return "error", "HTTP " + l["http.response.status_code"]
		}
		return "ok", ""
	}
	return "", ""
}

var grpcCodeNames = []string{"OK", "CANCELLED", "UNKNOWN", "INVALID_ARGUMENT", "DEADLINE_EXCEEDED", "NOT_FOUND", "ALREADY_EXISTS",
	"PERMISSION_DENIED", "RESOURCE_EXHAUSTED", "FAILED_PRECONDITION", "ABORTED", "OUT_OF_RANGE", "UNIMPLEMENTED", "INTERNAL",
	"UNAVAILABLE", "DATA_LOSS", "UNAUTHENTICATED"}

// serverGRPCError: the codes semconv marks as errors on server spans.
var serverGRPCError = map[string]bool{"UNKNOWN": true, "DEADLINE_EXCEEDED": true, "UNIMPLEMENTED": true, "INTERNAL": true,
	"UNAVAILABLE": true, "DATA_LOSS": true}

func grpcCode(l map[string]string) string {
	if c := l["rpc.response.status_code"]; c != "" {
		return strings.ToUpper(c)
	}
	if n, err := strconv.Atoi(l["rpc.grpc.status_code"]); err == nil && n >= 0 && n < len(grpcCodeNames) {
		return grpcCodeNames[n]
	}
	return ""
}

func (b *Backend) traces(ctx context.Context, start, end time.Time, filter string, limit int) ([]replay.Span, error) {
	v := url.Values{"startTime": {start.Format(time.RFC3339Nano)}, "endTime": {end.Format(time.RFC3339Nano)},
		"view": {"COMPLETE"}, "pageSize": {"100"}}
	if filter != "" {
		v.Set("filter", filter)
	}
	var out []replay.Span
	for n := 0; n < limit; {
		var resp struct {
			Traces []struct {
				TraceID string      `json:"traceId"`
				Spans   []traceSpan `json:"spans"`
			} `json:"traces"`
			NextPageToken string `json:"nextPageToken"`
		}
		u := fmt.Sprintf("%s/v1/projects/%s/traces?%s", b.c.TraceURL, b.c.Project, v.Encode())
		if err := b.do(ctx, http.MethodGet, u, nil, &resp); err != nil {
			return nil, fmt.Errorf("cloud trace: %w", err)
		}
		for _, t := range resp.Traces {
			for _, s := range t.Spans {
				kind := spanKind(s.Kind, s.Labels)
				st, msg := spanStatus(s.Labels, kind)
				out = append(out, replay.Span{TraceID: t.TraceID, SpanID: s.SpanID, ParentID: s.ParentSpanID, Service: spanService(s.Labels),
					Name: s.Name, Kind: kind, Start: s.StartTime.UTC(), End: s.EndTime.UTC(), Status: st, Message: msg})
			}
		}
		n += len(resp.Traces)
		if resp.NextPageToken == "" {
			break
		}
		v.Set("pageToken", resp.NextPageToken)
	}
	return out, nil
}

// windowSpans fetches the window's traces once per backend. The export
// gateway already tail-samples (every error trace, every slow one, 10% of the
// rest), so an unfiltered read is error-heavy during an incident. A filtered
// error read isn't possible: v1 filters can't express "status != OK", and the
// OTel status isn't a label.
func (b *Backend) windowSpans(ctx context.Context, start, end time.Time) ([]replay.Span, error) {
	k := [2]int64{start.Unix(), end.Unix()}
	b.mu.Lock()
	if sp, ok := b.spans[k]; ok {
		b.mu.Unlock()
		return sp, nil
	}
	b.mu.Unlock()
	sp, err := b.traces(ctx, start, end, "", 500)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	if b.spans == nil || len(b.spans) > 16 {
		b.spans = map[[2]int64][]replay.Span{}
	}
	b.spans[k] = sp
	b.mu.Unlock()
	return sp, nil
}

func (b *Backend) Traces(ctx context.Context, q obs.TraceQuery) (obs.TraceResult, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	sp, err := b.windowSpans(ctx, start, end)
	if err != nil {
		return obs.TraceResult{}, err
	}
	return b.view(&replay.Fixture{Spans: sp}, start, end).Traces(ctx, q)
}

func (b *Backend) Topology(ctx context.Context, q obs.TopologyQuery) (obs.Topology, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	sp, err := b.windowSpans(ctx, start, end)
	if err != nil {
		return obs.Topology{}, err
	}
	ms, err := b.series(ctx, []string{"edge_request_rate"}, start, end)
	if err != nil {
		return obs.Topology{}, err
	}
	snap, err := b.snapshot(ctx, start, end)
	if err != nil {
		return obs.Topology{}, err
	}
	// No Kubernetes API from the cloud: nodes come from kube-state-metrics'
	// deployment list, edges from traces and the service graph (each edge
	// still says where it was observed).
	return b.view(&replay.Fixture{Snapshot: snap, Spans: sp, Metrics: ms}, start, end).Topology(ctx, q)
}

// snapshot stands in for the Kubernetes snapshot the recorder takes: the
// deployments kube-state-metrics reports (federated into Managed Prometheus).
// Without it the topology has no services and every hypothesis is rejected
// as naming an unknown service (found in the first live window).
func (b *Backend) snapshot(ctx context.Context, start, end time.Time) (replay.Snapshot, error) {
	ss, err := b.series(ctx, []string{"deployment_desired"}, start, end)
	if err != nil {
		return replay.Snapshot{}, err
	}
	snap := replay.Snapshot{TakenAt: end}
	seen := map[string]bool{}
	for _, s := range ss {
		name := s.Labels["deployment"]
		if name == "" || seen[name] || len(s.Points) == 0 {
			continue
		}
		seen[name] = true
		snap.Deployments = append(snap.Deployments, replay.DeploymentInfo{Name: name, Replicas: int32(s.Points[len(s.Points)-1].V)})
	}
	sort.Slice(snap.Deployments, func(i, j int) bool { return snap.Deployments[i].Name < snap.Deployments[j].Name })
	return snap, nil
}

// --- Cloud Monitoring alerts --------------------------------------------------------

type monAlert struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Policy struct {
		DisplayName string `json:"displayName"`
	} `json:"policy"`
	Metric struct {
		Labels map[string]string `json:"labels"`
	} `json:"metric"`
	Resource struct {
		Labels map[string]string `json:"labels"`
	} `json:"resource"`
	OpenTime  time.Time `json:"openTime"`
	CloseTime time.Time `json:"closeTime"`
}

func (b *Backend) Alerts(ctx context.Context, q obs.AlertQuery) (obs.AlertResult, error) {
	start, end := q.Resolve(b.Now(), 2*time.Hour)
	v := url.Values{"filter": {fmt.Sprintf(`open_time >= "%s"`, start.Format(time.RFC3339))}, "pageSize": {"200"}}
	var resp struct {
		Alerts []monAlert `json:"alerts"`
	}
	u := fmt.Sprintf("%s/v3/projects/%s/alerts?%s", b.c.MonitoringURL, b.c.Project, v.Encode())
	if err := b.do(ctx, http.MethodGet, u, nil, &resp); err != nil {
		return obs.AlertResult{}, fmt.Errorf("cloud monitoring alerts: %w", err)
	}
	var as []replay.AlertInterval
	for _, a := range resp.Alerts {
		labels := map[string]string{}
		for k, v := range a.Resource.Labels {
			labels[k] = v
		}
		for k, v := range a.Metric.Labels {
			labels[k] = v
		}
		iv := replay.AlertInterval{Name: a.Policy.DisplayName, Labels: labels, FiringAt: a.OpenTime.UTC(), Service: replay.AlertService(labels)}
		if !a.CloseTime.IsZero() {
			iv.ResolvedAt = a.CloseTime.UTC()
		}
		as = append(as, iv)
	}
	return b.view(&replay.Fixture{Alerts: as}, start, end).Alerts(ctx, q)
}
