package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/akshajnad/lantern/internal/chaos/kube"
)

// Recorder snapshots the live testbed into fixtures.
type Recorder struct {
	K *kube.Client
	// Caps keep fixtures under the ~2 MB budget (ADR-010).
	MaxLogLines   int
	MaxErrTraces  int
	MaxSlowTraces int
	MaxOKTraces   int
}

// NewRecorder returns a Recorder with default caps.
func NewRecorder(k *kube.Client) *Recorder {
	return &Recorder{K: k, MaxLogLines: 60000, MaxErrTraces: 150, MaxSlowTraces: 60, MaxOKTraces: 60}
}

// infra matches objects that are part of the fault infrastructure and must
// never appear in a fixture (ADR-005).
var infra = regexp.MustCompile(`^(faultgate|toxiproxy)(-|$)|-direct$|^kube-root-ca\.crt$`)

func isInfra(name string, labels map[string]string) bool {
	return infra.MatchString(name) || labels["lantern.dev/infra"] == "true"
}

// proxyGet retries transient failures (a backend restarting mid-recording
// should not cost an incident from an unattended overnight campaign).
func (r *Recorder) proxyGet(ctx context.Context, ns, svc, port, path string) ([]byte, error) {
	var lastErr error
	for attempt, backoff := 0, 5*time.Second; attempt < 5; attempt, backoff = attempt+1, backoff*2 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
		code, b, err := r.K.ServiceProxy(ctx, ns, svc, port, http.MethodGet, path, bytes.NewReader(nil), nil)
		switch {
		case err != nil:
			lastErr = err
		case code == http.StatusOK:
			return b, nil
		case code >= 500 || code == http.StatusTooManyRequests:
			lastErr = fmt.Errorf("GET %s/%s%s: HTTP %d: %.300s", ns, svc, path, code, b)
		default:
			return nil, fmt.Errorf("GET %s/%s%s: HTTP %d: %.300s", ns, svc, path, code, b)
		}
	}
	return nil, lastErr
}

// ---- snapshot --------------------------------------------------------------

// TakeSnapshot captures services, deployments and configmaps as they are now.
// Call it right before injecting.
func (r *Recorder) TakeSnapshot(ctx context.Context) (Snapshot, error) {
	s := Snapshot{TakenAt: time.Now().UTC(), ConfigMaps: map[string]string{}}
	svcs, err := r.K.K8s.CoreV1().Services(kube.AppNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return s, err
	}
	for _, sv := range svcs.Items {
		if isInfra(sv.Name, sv.Labels) || strings.HasPrefix(sv.Name, "faultgate") || strings.HasPrefix(sv.Name, "toxiproxy") {
			continue
		}
		si := ServiceInfo{Name: sv.Name, ClusterIP: sv.Spec.ClusterIP, Type: string(sv.Spec.Type)}
		for _, p := range sv.Spec.Ports {
			si.Ports = append(si.Ports, fmt.Sprintf("%d/%s", p.Port, p.Protocol))
		}
		s.Services = append(s.Services, si)
	}
	ds, err := r.K.K8s.AppsV1().Deployments(kube.AppNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return s, err
	}
	for _, d := range ds.Items {
		if isInfra(d.Name, d.Labels) {
			continue
		}
		s.Deployments = append(s.Deployments, deploymentInfo(&d))
	}
	cms, err := r.K.K8s.CoreV1().ConfigMaps(kube.AppNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return s, err
	}
	for _, cm := range cms.Items {
		if isInfra(cm.Name, cm.Labels) {
			continue
		}
		for k, v := range cm.Data {
			if len(v) <= 16<<10 {
				s.ConfigMaps[kube.AppNamespace+"/"+cm.Name+"/"+k] = v
			}
		}
	}
	if cd, err := r.K.K8s.CoreV1().ConfigMaps("kube-system").Get(ctx, "coredns", metav1.GetOptions{}); err == nil {
		s.ConfigMaps["kube-system/coredns/Corefile"] = cd.Data["Corefile"]
	}
	sort.Slice(s.Services, func(i, j int) bool { return s.Services[i].Name < s.Services[j].Name })
	sort.Slice(s.Deployments, func(i, j int) bool { return s.Deployments[i].Name < s.Deployments[j].Name })
	return s, nil
}

func deploymentInfo(d *appsv1.Deployment) DeploymentInfo {
	c := d.Spec.Template.Spec.Containers[0]
	di := DeploymentInfo{Name: d.Name, Image: c.Image, Env: map[string]string{}, Resources: resources(c.Resources),
		Revision: d.Annotations["deployment.kubernetes.io/revision"]}
	if d.Spec.Replicas != nil {
		di.Replicas = *d.Spec.Replicas
	}
	for _, e := range c.Env {
		if e.ValueFrom == nil {
			di.Env[e.Name] = e.Value
		}
	}
	return di
}

func resources(rr corev1.ResourceRequirements) map[string]string {
	out := map[string]string{}
	for k, v := range rr.Requests {
		out["requests."+string(k)] = v.String()
	}
	for k, v := range rr.Limits {
		out["limits."+string(k)] = v.String()
	}
	return out
}

// ---- record ----------------------------------------------------------------

// Record pulls every signal for the window and returns a sanitized fixture.
func (r *Recorder) Record(ctx context.Context, incidentID string, w Window, alertTime time.Time, pre Snapshot) (*Fixture, error) {
	fx := &Fixture{
		Manifest: Manifest{IncidentID: incidentID, RecordedAt: time.Now().UTC(), Window: w, AlertTime: alertTime, Recorder: "lantern-recorder/1"},
		Snapshot: pre,
	}
	var err error
	if fx.Logs, err = r.logs(ctx, w); err != nil {
		return nil, fmt.Errorf("logs: %w", err)
	}
	if fx.Events, err = r.events(ctx, w); err != nil {
		return nil, fmt.Errorf("events: %w", err)
	}
	if fx.Changes, err = r.changes(ctx, w, pre); err != nil {
		return nil, fmt.Errorf("changes: %w", err)
	}
	if fx.Metrics, err = r.metrics(ctx, w); err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	if fx.Alerts, err = r.alerts(ctx, w); err != nil {
		return nil, fmt.Errorf("alerts: %w", err)
	}
	if fx.Spans, err = r.traces(ctx, w); err != nil {
		return nil, fmt.Errorf("traces: %w", err)
	}
	return fx, nil
}

// ---- Loki ------------------------------------------------------------------

type lokiStream struct {
	Stream map[string]string   `json:"stream"`
	Values [][]json.RawMessage `json:"values"`
}

// lokiRange pages through a LogQL stream query, oldest first.
func (r *Recorder) lokiRange(ctx context.Context, q string, start, end time.Time, max int, fn func(ts time.Time, labels map[string]string, line string)) error {
	cur := start.UnixNano()
	n := 0
	for n < max {
		v := url.Values{"query": {q}, "start": {strconv.FormatInt(cur, 10)}, "end": {strconv.FormatInt(end.UnixNano(), 10)},
			"limit": {"5000"}, "direction": {"forward"}}
		b, err := r.proxyGet(ctx, "observability", "loki", "3100", "/loki/api/v1/query_range?"+v.Encode())
		if err != nil {
			return err
		}
		var resp struct {
			Data struct {
				Result []lokiStream `json:"result"`
			} `json:"data"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			return err
		}
		got, last := 0, cur
		for _, s := range resp.Data.Result {
			for _, val := range s.Values {
				var tsStr, line string
				if len(val) < 2 || json.Unmarshal(val[0], &tsStr) != nil || json.Unmarshal(val[1], &line) != nil {
					continue
				}
				ns, _ := strconv.ParseInt(tsStr, 10, 64)
				fn(time.Unix(0, ns).UTC(), s.Stream, line)
				got++
				if ns > last {
					last = ns
				}
			}
		}
		n += got
		if got < 5000 {
			return nil
		}
		cur = last + 1
	}
	return nil
}

func (r *Recorder) logs(ctx context.Context, w Window) ([]LogRecord, error) {
	var out []LogRecord
	// The events/audit pipelines also carry k8s.namespace.name; they are
	// recorded separately and sanitized there.
	q := `{k8s_namespace_name="boutique", service_name!~"k8s-events|k8s-audit"}`
	err := r.lokiRange(ctx, q, w.Start, w.End, r.MaxLogLines, func(ts time.Time, l map[string]string, line string) {
		if isInfra(l["k8s_deployment_name"], nil) || isInfra(l["service_name"], nil) {
			return
		}
		out = append(out, LogRecord{TS: ts, Service: l["service_name"], Pod: l["k8s_pod_name"], Container: l["k8s_container_name"],
			Severity: severity(l, line), Body: line})
	})
	return out, err
}

var levelRe = regexp.MustCompile(`(?i)"(?:severity|level)"\s*:\s*"([a-z]+)"|\blevel=([a-z]+)|\b(ERROR|WARN(?:ING)?|INFO|DEBUG)\b`)

// SeverityOf derives a log line's level the way the recorder does when the
// backend didn't detect one (Cloud Logging entries exported over OTLP from
// raw container output carry no severity).
func SeverityOf(line string) string { return severity(nil, line) }

func severity(l map[string]string, line string) string {
	if s := l["detected_level"]; s != "" && s != "unknown" {
		return strings.ToLower(s)
	}
	m := levelRe.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	for _, g := range m[1:] {
		if g != "" {
			s := strings.ToLower(g)
			if s == "warning" {
				s = "warn"
			}
			return s
		}
	}
	return ""
}

func (r *Recorder) events(ctx context.Context, w Window) ([]Event, error) {
	var out []Event
	seen := map[string]bool{}
	err := r.lokiRange(ctx, `{service_name="k8s-events"}`, w.Start, w.End, 20000, func(ts time.Time, _ map[string]string, line string) {
		var body struct {
			Object struct {
				Metadata        metav1.ObjectMeta                      `json:"metadata"`
				Type            string                                 `json:"type"`
				Reason          string                                 `json:"reason"`
				Note            string                                 `json:"note"`
				DeprecatedCount int                                    `json:"deprecatedCount"`
				ReportingCtrl   string                                 `json:"reportingController"`
				Regarding       struct{ Kind, Namespace, Name string } `json:"regarding"`
				Series          *struct {
					Count int `json:"count"`
				} `json:"series"`
			} `json:"object"`
		}
		if json.Unmarshal([]byte(line), &body) != nil {
			return
		}
		o := body.Object
		if o.Regarding.Namespace != kube.AppNamespace || isInfra(o.Regarding.Name, nil) {
			return
		}
		key := o.Metadata.Name + "/" + o.Metadata.ResourceVersion
		if seen[key] {
			return
		}
		seen[key] = true
		cnt := o.DeprecatedCount
		if o.Series != nil {
			cnt = o.Series.Count
		}
		out = append(out, Event{TS: ts, Type: o.Type, Reason: o.Reason, Message: o.Note, Kind: o.Regarding.Kind,
			Namespace: o.Regarding.Namespace, Name: o.Regarding.Name, Count: cnt, Source: o.ReportingCtrl})
	})
	return out, err
}

// ---- changes (audit log) ---------------------------------------------------

type auditEvent struct {
	Stage     string                    `json:"stage"`
	Verb      string                    `json:"verb"`
	User      struct{ Username string } `json:"user"`
	UserAgent string                    `json:"userAgent"`
	ObjectRef struct {
		Resource, Subresource, Namespace, Name string
	} `json:"objectRef"`
	ResponseStatus struct{ Code int } `json:"responseStatus"`
	RequestObject  json.RawMessage    `json:"requestObject"`
	StageTimestamp time.Time          `json:"stageTimestamp"`
}

func (r *Recorder) changes(ctx context.Context, w Window, pre Snapshot) ([]Change, error) {
	// Look back further than the window: a deploy 20 minutes before the
	// alert is exactly the kind of change an SRE wants to see.
	return r.Changes(ctx, w.Start.Add(-30*time.Minute), w.End, pre, time.Time{})
}

// Changes builds change records from audit events in [from, to]. Events in
// [baselineFrom, from) only establish each object's previous version for
// diffing (live mode has no pre-incident snapshot).
func (r *Recorder) Changes(ctx context.Context, from, to time.Time, pre Snapshot, baselineFrom time.Time) ([]Change, error) {
	scanFrom := from
	if !baselineFrom.IsZero() && baselineFrom.Before(from) {
		scanFrom = baselineFrom
	}
	var lines []string
	err := r.lokiRange(ctx, `{service_name="k8s-audit"}`, scanFrom, to, 50000, func(_ time.Time, _ map[string]string, line string) {
		lines = append(lines, line)
	})
	if err != nil {
		return nil, err
	}
	return ChangesFromAudit(lines, from, pre), nil
}

// ChangesFromAudit turns raw kube-apiserver audit events (JSON lines, any
// order) into change records at or after from. Earlier events only establish
// each object's previous version for diffing. Shared by the Loki (local) and
// Cloud Logging (cloud) paths so both describe changes identically.
func ChangesFromAudit(lines []string, from time.Time, pre Snapshot) []Change {
	var evs []auditEvent
	for _, line := range lines {
		var e auditEvent
		if json.Unmarshal([]byte(line), &e) != nil || e.Stage != "ResponseComplete" || e.ResponseStatus.Code >= 300 {
			continue
		}
		o := e.ObjectRef
		// The load generator is test tooling, not part of the system under test.
		if isInfra(o.Name, nil) || o.Namespace == kube.ChaosNamespace || strings.HasPrefix(o.Name, "loadgen") {
			continue
		}
		if o.Namespace == "kube-system" && !(o.Resource == "configmaps" && o.Name == "coredns") {
			continue
		}
		evs = append(evs, e)
	}
	sort.Slice(evs, func(i, j int) bool { return evs[i].StageTimestamp.Before(evs[j].StageTimestamp) })

	prevDeploy := map[string]DeploymentInfo{}
	for _, d := range pre.Deployments {
		prevDeploy[d.Name] = d
	}
	prevCM := map[string]map[string]string{}
	for k, v := range pre.ConfigMaps {
		parts := strings.SplitN(k, "/", 3)
		key := parts[0] + "/" + parts[1]
		if prevCM[key] == nil {
			prevCM[key] = map[string]string{}
		}
		prevCM[key][parts[2]] = v
	}

	var out []Change
	for _, e := range evs {
		o := e.ObjectRef
		c := Change{TS: e.StageTimestamp.UTC(), Namespace: o.Namespace, Name: o.Name, Verb: e.Verb, User: e.User.Username, UserAgent: e.UserAgent}
		switch {
		case o.Resource == "deployments" && o.Subresource == "" && e.Verb == "patch":
			// kubectl apply/patch sends a partial object; diffing it as a full
			// Deployment would invent "removed" fields. Record it honestly.
			c.Kind, c.Summary = "deployment", fmt.Sprintf("deployment %s patched (%s)", o.Name, e.UserAgent)
		case o.Resource == "deployments" && o.Subresource == "":
			c.Kind = "deployment"
			var d appsv1.Deployment
			if json.Unmarshal(e.RequestObject, &d) != nil || len(d.Spec.Template.Spec.Containers) == 0 {
				continue
			}
			cur := deploymentInfo(&d)
			c.Cause = d.Annotations["kubernetes.io/change-cause"]
			c.Diff = diffDeployment(prevDeploy[o.Name], cur)
			prevDeploy[o.Name] = cur
			if len(c.Diff) == 0 {
				continue // no template change (e.g. a no-op apply)
			}
			c.Summary = fmt.Sprintf("deployment %s updated: %s", o.Name, strings.Join(c.Diff, "; "))
		case o.Resource == "deployments" && o.Subresource == "scale":
			c.Kind, c.Summary = "deployment", fmt.Sprintf("deployment %s scaled", o.Name)
		case o.Resource == "configmaps":
			c.Kind = "configmap"
			var cm corev1.ConfigMap
			if json.Unmarshal(e.RequestObject, &cm) != nil {
				continue
			}
			key := o.Namespace + "/" + o.Name
			c.Diff = diffConfigMap(prevCM[key], cm.Data)
			prevCM[key] = cm.Data
			if len(c.Diff) == 0 {
				continue
			}
			c.Summary = fmt.Sprintf("configmap %s/%s %s", o.Namespace, o.Name, e.Verb)
		case o.Resource == "secrets":
			c.Kind, c.Summary = "secret", fmt.Sprintf("secret %s/%s %s (contents not recorded)", o.Namespace, o.Name, e.Verb)
		case o.Resource == "services":
			c.Kind, c.Summary = "service", fmt.Sprintf("service %s %s", o.Name, e.Verb)
		case o.Resource == "pods" && o.Subresource == "resize":
			c.Kind, c.Summary = "pod", fmt.Sprintf("pod %s resized in place", o.Name)
		default:
			continue // pod create/delete churn is not a change an SRE tracks
		}
		if c.TS.Before(from) {
			continue // baseline-only event: it set prev state above
		}
		out = append(out, c)
	}
	return out
}

func diffDeployment(a, b DeploymentInfo) []string {
	var d []string
	if a.Image != b.Image {
		d = append(d, fmt.Sprintf("image %s -> %s", a.Image, b.Image))
	}
	if a.Replicas != b.Replicas && a.Name != "" {
		d = append(d, fmt.Sprintf("replicas %d -> %d", a.Replicas, b.Replicas))
	}
	d = append(d, diffMap("env.", a.Env, b.Env)...)
	d = append(d, diffMap("resources.", a.Resources, b.Resources)...)
	return d
}

func diffMap(prefix string, a, b map[string]string) []string {
	var d []string
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	ks := make([]string, 0, len(keys))
	for k := range keys {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		av, aok := a[k]
		bv, bok := b[k]
		switch {
		case aok && !bok:
			d = append(d, fmt.Sprintf("%s%s removed (was %q)", prefix, k, av))
		case !aok && bok:
			d = append(d, fmt.Sprintf("%s%s added = %q", prefix, k, bv))
		case av != bv:
			d = append(d, fmt.Sprintf("%s%s %q -> %q", prefix, k, av, bv))
		}
	}
	return d
}

// diffConfigMap returns line-level +/- diffs per key.
func diffConfigMap(a, b map[string]string) []string {
	var d []string
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	ks := make([]string, 0, len(keys))
	for k := range keys {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		if a[k] == b[k] {
			continue
		}
		al, bl := lineSet(a[k]), lineSet(b[k])
		for _, l := range strings.Split(b[k], "\n") {
			if !al[l] && strings.TrimSpace(l) != "" {
				d = append(d, k+": + "+l)
			}
		}
		for _, l := range strings.Split(a[k], "\n") {
			if !bl[l] && strings.TrimSpace(l) != "" {
				d = append(d, k+": - "+l)
			}
		}
	}
	return d
}

func lineSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, l := range strings.Split(s, "\n") {
		m[l] = true
	}
	return m
}

// ---- Prometheus ------------------------------------------------------------

// MetricCatalog is the fixed set of series every fixture records. The same
// names are what obs-mcp's query_metrics exposes in replay.
var MetricCatalog = map[string]string{
	"request_rate":         `sum by (service_name, span_kind, status_code)(rate(traces_span_metrics_calls_total{k8s_namespace_name="boutique"}[1m]))`,
	"server_error_ratio":   `sum by (service_name)(rate(traces_span_metrics_calls_total{k8s_namespace_name="boutique",span_kind="SPAN_KIND_SERVER",status_code="STATUS_CODE_ERROR"}[1m])) / sum by (service_name)(rate(traces_span_metrics_calls_total{k8s_namespace_name="boutique",span_kind="SPAN_KIND_SERVER"}[1m]))`,
	"client_error_ratio":   `sum by (service_name, span_name)(rate(traces_span_metrics_calls_total{k8s_namespace_name="boutique",span_kind="SPAN_KIND_CLIENT",status_code="STATUS_CODE_ERROR"}[1m])) / sum by (service_name, span_name)(rate(traces_span_metrics_calls_total{k8s_namespace_name="boutique",span_kind="SPAN_KIND_CLIENT"}[1m]))`,
	"server_latency_p50":   `histogram_quantile(0.5, sum by (service_name, le)(rate(traces_span_metrics_duration_milliseconds_bucket{k8s_namespace_name="boutique",span_kind="SPAN_KIND_SERVER"}[1m])))`,
	"server_latency_p95":   `histogram_quantile(0.95, sum by (service_name, le)(rate(traces_span_metrics_duration_milliseconds_bucket{k8s_namespace_name="boutique",span_kind="SPAN_KIND_SERVER"}[1m])))`,
	"client_latency_p95":   `histogram_quantile(0.95, sum by (service_name, span_name, le)(rate(traces_span_metrics_duration_milliseconds_bucket{k8s_namespace_name="boutique",span_kind="SPAN_KIND_CLIENT"}[1m])))`,
	"edge_request_rate":    `sum by (client, server)(rate(traces_service_graph_request_total[1m]))`,
	"edge_failed_rate":     `sum by (client, server)(rate(traces_service_graph_request_failed_total[1m]))`,
	"cpu_usage_cores":      `sum by (pod)(rate(container_cpu_usage_seconds_total{namespace="boutique",container!="",pod!~"faultgate.*|toxiproxy.*"}[1m]))`,
	"cpu_throttled_ratio":  `sum by (pod)(rate(container_cpu_cfs_throttled_periods_total{namespace="boutique",container!="",pod!~"faultgate.*|toxiproxy.*"}[1m])) / sum by (pod)(rate(container_cpu_cfs_periods_total{namespace="boutique",container!="",pod!~"faultgate.*|toxiproxy.*"}[1m]))`,
	"cpu_limit_cores":      `sum by (pod)(kube_pod_container_resource_limits{namespace="boutique",resource="cpu",pod!~"faultgate.*|toxiproxy.*"})`,
	"memory_working_set":   `sum by (pod)(container_memory_working_set_bytes{namespace="boutique",container!="",pod!~"faultgate.*|toxiproxy.*"})`,
	"memory_limit":         `sum by (pod)(kube_pod_container_resource_limits{namespace="boutique",resource="memory",pod!~"faultgate.*|toxiproxy.*"})`,
	"container_restarts":   `sum by (pod)(kube_pod_container_status_restarts_total{namespace="boutique",pod!~"faultgate.*|toxiproxy.*"})`,
	"last_terminated":      `max by (pod, reason)(kube_pod_container_status_last_terminated_reason{namespace="boutique",pod!~"faultgate.*|toxiproxy.*"})`,
	"pod_ready":            `max by (pod)(kube_pod_status_ready{namespace="boutique",condition="true",pod!~"faultgate.*|toxiproxy.*"})`,
	"deployment_available": `max by (deployment)(kube_deployment_status_replicas_available{namespace="boutique",deployment!~"faultgate|toxiproxy"})`,
	"deployment_desired":   `max by (deployment)(kube_deployment_spec_replicas{namespace="boutique",deployment!~"faultgate|toxiproxy"})`,
}

func (r *Recorder) promRange(ctx context.Context, q string, w Window) ([]struct {
	Metric map[string]string `json:"metric"`
	Values [][2]any          `json:"values"`
}, error) {
	v := url.Values{"query": {q}, "start": {strconv.FormatInt(w.Start.Unix(), 10)}, "end": {strconv.FormatInt(w.End.Unix(), 10)}, "step": {"15"}}
	b, err := r.proxyGet(ctx, "observability", "kps-prometheus", "http-web", "/api/v1/query_range?"+v.Encode())
	if err != nil {
		return nil, err
	}
	var resp struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Data   struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
				Values [][2]any          `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	if resp.Status != "success" {
		return nil, fmt.Errorf("prometheus: %s", resp.Error)
	}
	return resp.Data.Result, nil
}

func (r *Recorder) metrics(ctx context.Context, w Window) ([]Series, error) {
	return r.MetricsFor(ctx, w, nil)
}

// MetricsFor queries catalog metrics over a window (nil names = all).
func (r *Recorder) MetricsFor(ctx context.Context, w Window, names []string) ([]Series, error) {
	if names == nil {
		for n := range MetricCatalog {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var out []Series
	for _, name := range names {
		q, ok := MetricCatalog[name]
		if !ok {
			return nil, fmt.Errorf("unknown metric %q", name)
		}
		res, err := r.promRange(ctx, q, w)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, s := range res {
			delete(s.Metric, "__name__")
			if isInfraLabels(s.Metric) {
				continue
			}
			ser := Series{Metric: name, Labels: s.Metric}
			for _, v := range s.Values {
				ts, _ := v[0].(float64)
				str, _ := v[1].(string)
				f, err := strconv.ParseFloat(str, 64)
				// 0/0 ratios (no traffic) come back as NaN; JSON can't hold
				// NaN/Inf, and "no data" is the honest reading anyway.
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
					continue
				}
				ser.Points = append(ser.Points, Point{T: int64(ts), V: f})
			}
			if len(ser.Points) > 0 {
				out = append(out, ser)
			}
		}
	}
	return out, nil
}

func isInfraLabels(l map[string]string) bool {
	for _, k := range []string{"pod", "deployment", "service_name", "client", "server"} {
		if v := l[k]; v != "" && isInfra(v, nil) {
			return true
		}
	}
	return false
}

func (r *Recorder) alerts(ctx context.Context, w Window) ([]AlertInterval, error) {
	res, err := r.promRange(ctx, `ALERTS{alertstate="firing"}`, w)
	if err != nil {
		return nil, err
	}
	var out []AlertInterval
	for _, s := range res {
		if !appAlertLabels(s.Metric) {
			continue
		}
		delete(s.Metric, "__name__")
		delete(s.Metric, "alertstate")
		// A series can have gaps (fired, resolved, fired again): one interval each.
		var cur *AlertInterval
		var lastT int64
		for _, v := range s.Values {
			t, _ := v[0].(float64)
			ts := int64(t)
			if cur != nil && ts-lastT > 30 {
				cur.ResolvedAt = time.Unix(lastT, 0).UTC()
				out = append(out, *cur)
				cur = nil
			}
			if cur == nil {
				cur = &AlertInterval{Name: s.Metric["alertname"], Service: AlertService(s.Metric), Labels: s.Metric, FiringAt: time.Unix(ts, 0).UTC()}
				cur.Summary = alertSummary(s.Metric)
			}
			lastT = ts
		}
		if cur != nil {
			if lastT < w.End.Unix()-30 {
				cur.ResolvedAt = time.Unix(lastT, 0).UTC()
			}
			out = append(out, *cur)
		}
	}
	return out, nil
}

func appAlertLabels(l map[string]string) bool {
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

var podSuffix = regexp.MustCompile(`-[a-z0-9]{8,10}-[a-z0-9]{5}$`)

// AlertService is the service an alert is about. Default kube-prometheus
// alerts label `service` with the exporter (kps-kube-state-metrics), so derive
// it from the deployment or pod instead.
func AlertService(l map[string]string) string {
	if s := l["service"]; s != "" && !strings.HasPrefix(s, "kps-") {
		return s
	}
	if d := l["deployment"]; d != "" {
		return d
	}
	if p := l["pod"]; p != "" {
		return podSuffix.ReplaceAllString(p, "")
	}
	return l["service_name"]
}

func alertSummary(l map[string]string) string {
	subj := AlertService(l)
	if s := l["span_name"]; s != "" {
		return fmt.Sprintf("%s on %s (%s)", l["alertname"], subj, s)
	}
	return fmt.Sprintf("%s on %s", l["alertname"], subj)
}

// ---- Tempo -----------------------------------------------------------------

func (r *Recorder) traceIDs(ctx context.Context, traceql string, w Window, limit int) ([]string, error) {
	v := url.Values{"q": {traceql}, "start": {strconv.FormatInt(w.Start.Unix(), 10)}, "end": {strconv.FormatInt(w.End.Unix(), 10)},
		"limit": {strconv.Itoa(limit)}, "spss": {"3"}}
	b, err := r.proxyGet(ctx, "observability", "tempo", "3200", "/api/search?"+v.Encode())
	if err != nil {
		return nil, err
	}
	var resp struct {
		Traces []struct {
			TraceID string `json:"traceID"`
		} `json:"traces"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(resp.Traces))
	for _, t := range resp.Traces {
		ids = append(ids, t.TraceID)
	}
	return ids, nil
}

func (r *Recorder) traces(ctx context.Context, w Window) ([]Span, error) {
	queries := []struct {
		q     string
		limit int
	}{
		{`{ status = error }`, r.MaxErrTraces},
		{`{ duration > 500ms }`, r.MaxSlowTraces},
		{`{ kind = server && status != error }`, r.MaxOKTraces},
	}
	seen := map[string]bool{}
	var out []Span
	for _, q := range queries {
		ids, err := r.traceIDs(ctx, q.q, w, q.limit)
		if err != nil {
			return nil, fmt.Errorf("search %s: %w", q.q, err)
		}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			spans, err := r.trace(ctx, id, w)
			if err != nil {
				return nil, err
			}
			out = append(out, spans...)
		}
	}
	return out, nil
}

type otlpAttr struct {
	Key   string `json:"key"`
	Value struct {
		StringValue *string  `json:"stringValue"`
		IntValue    *string  `json:"intValue"`
		BoolValue   *bool    `json:"boolValue"`
		DoubleValue *float64 `json:"doubleValue"`
	} `json:"value"`
}

func (a otlpAttr) str() string {
	v := a.Value
	switch {
	case v.StringValue != nil:
		return *v.StringValue
	case v.IntValue != nil:
		return *v.IntValue
	case v.BoolValue != nil:
		return strconv.FormatBool(*v.BoolValue)
	case v.DoubleValue != nil:
		return strconv.FormatFloat(*v.DoubleValue, 'g', -1, 64)
	}
	return ""
}

func (r *Recorder) trace(ctx context.Context, id string, w Window) ([]Span, error) {
	v := url.Values{"start": {strconv.FormatInt(w.Start.Add(-5*time.Minute).Unix(), 10)}, "end": {strconv.FormatInt(w.End.Add(5*time.Minute).Unix(), 10)}}
	b, err := r.proxyGet(ctx, "observability", "tempo", "3200", "/api/v2/traces/"+id+"?"+v.Encode())
	if err != nil {
		return nil, err
	}
	var resp struct {
		Trace struct {
			ResourceSpans []struct {
				Resource struct {
					Attributes []otlpAttr `json:"attributes"`
				} `json:"resource"`
				ScopeSpans []struct {
					Spans []struct {
						TraceID           string     `json:"traceId"`
						SpanID            string     `json:"spanId"`
						ParentSpanID      string     `json:"parentSpanId"`
						Name              string     `json:"name"`
						Kind              string     `json:"kind"`
						StartTimeUnixNano string     `json:"startTimeUnixNano"`
						EndTimeUnixNano   string     `json:"endTimeUnixNano"`
						Attributes        []otlpAttr `json:"attributes"`
						Status            struct {
							Code    string `json:"code"`
							Message string `json:"message"`
						} `json:"status"`
					} `json:"spans"`
				} `json:"scopeSpans"`
			} `json:"resourceSpans"`
		} `json:"trace"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, fmt.Errorf("trace %s: %w", id, err)
	}
	var out []Span
	for _, rs := range resp.Trace.ResourceSpans {
		svc := ""
		for _, a := range rs.Resource.Attributes {
			if a.Key == "service.name" {
				svc = a.str()
			}
		}
		if isInfra(svc, nil) {
			continue
		}
		for _, ss := range rs.ScopeSpans {
			for _, s := range ss.Spans {
				st, _ := strconv.ParseInt(s.StartTimeUnixNano, 10, 64)
				en, _ := strconv.ParseInt(s.EndTimeUnixNano, 10, 64)
				sp := Span{TraceID: s.TraceID, SpanID: s.SpanID, ParentID: s.ParentSpanID, Service: svc, Name: s.Name,
					Kind: strings.ToLower(strings.TrimPrefix(s.Kind, "SPAN_KIND_")), Start: time.Unix(0, st).UTC(), End: time.Unix(0, en).UTC(),
					Message: s.Status.Message, Attrs: map[string]string{}}
				switch s.Status.Code {
				case "STATUS_CODE_ERROR":
					sp.Status = "error"
				case "STATUS_CODE_OK":
					sp.Status = "ok"
				}
				for _, a := range s.Attributes {
					sp.Attrs[a.Key] = a.str()
				}
				out = append(out, sp)
			}
		}
	}
	return out, nil
}

// Logs returns app log lines in a window.
func (r *Recorder) Logs(ctx context.Context, w Window) ([]LogRecord, error) { return r.logs(ctx, w) }

// Events returns Kubernetes events in a window.
func (r *Recorder) Events(ctx context.Context, w Window) ([]Event, error) { return r.events(ctx, w) }

// Alerts returns alert firing intervals in a window.
func (r *Recorder) Alerts(ctx context.Context, w Window) ([]AlertInterval, error) {
	return r.alerts(ctx, w)
}

// Traces returns sampled spans in a window.
func (r *Recorder) Traces(ctx context.Context, w Window) ([]Span, error) { return r.traces(ctx, w) }
