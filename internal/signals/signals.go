// Package signals turns raw telemetry into facts. Signal steps are
// deterministic code, not LLM agents (ADR-002): they report what changed and
// where, with evidence IDs, and never conclude a root cause.
//
// Every extractor compares a recent window (the last RecentWindow before
// now) with a baseline (from BaselineStart up to the recent window).
package signals

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
)

// Windows relative to the investigation clock.
const (
	RecentWindow  = 4 * time.Minute
	BaselineStart = 15 * time.Minute
)

// Fact is one observation. Signal names are a closed vocabulary that the
// ranker keys on (see the Sig* constants).
type Fact struct {
	Signal   string             `json:"signal"`
	Service  string             `json:"service"`          // where it was observed
	Target   string             `json:"target,omitempty"` // callee / object it points at
	At       time.Time          `json:"at"`               // first time it was seen
	Strength float64            `json:"strength"`         // 0..1, how anomalous
	Detail   string             `json:"detail"`
	Evidence []string           `json:"evidence"`
	Values   map[string]float64 `json:"values,omitempty"`
}

// Signal vocabulary.
const (
	SigNewErrorLogs      = "logs.new_error_template"
	SigCertErrorLogs     = "logs.certificate_error"
	SigServerErrors      = "metrics.server_error_ratio"
	SigClientErrors      = "metrics.client_error_ratio"
	SigServerLatency     = "metrics.server_latency_up"
	SigClientLatency     = "metrics.client_latency_up"
	SigThrottled         = "metrics.cpu_throttled"
	SigMemoryNearLimit   = "metrics.memory_near_limit"
	SigRestarts          = "metrics.restarts"
	SigOOMKilled         = "metrics.oom_killed"
	SigUnavailable       = "metrics.replicas_unavailable"
	SigTrafficDrop       = "metrics.traffic_drop"
	SigSpanErrors        = "traces.error_spans"
	SigChangeImage       = "changes.image"
	SigChangeEnv         = "changes.env"
	SigChangeMemoryLimit = "changes.memory_limit"
	SigChangeCPULimit    = "changes.cpu_limit"
	SigChangeConfigMap   = "changes.configmap"
	SigChangeSecret      = "changes.secret"
	SigAlert             = "alerts.firing"
)

// Facts is the output of every signal step.
type Facts struct {
	Now   time.Time `json:"now"`
	Facts []Fact    `json:"facts"`
}

// All runs every extractor and returns facts sorted by time.
func All(ctx context.Context, b obs.Backend) (Facts, error) {
	now := b.Now()
	out := Facts{Now: now}
	for _, ex := range []func(context.Context, obs.Backend, time.Time) ([]Fact, error){Alerts, Logs, Metrics, Traces, Changes} {
		fs, err := ex(ctx, b, now)
		if err != nil {
			return out, err
		}
		out.Facts = append(out.Facts, fs...)
	}
	SortFacts(out.Facts)
	return out, nil
}

func windows(now time.Time) (bStart, bEnd, rStart time.Time) {
	return now.Add(-BaselineStart), now.Add(-RecentWindow), now.Add(-RecentWindow)
}

// rpcService maps "hipstershop.PaymentService/Charge" (or the grpc.-prefixed
// server form) to the Kubernetes service name "paymentservice".
func rpcService(span string) string {
	s := strings.TrimPrefix(span, "grpc.")
	if !strings.HasPrefix(s, "hipstershop.") {
		return "" // e.g. the OTel collector's TraceService/Export
	}
	s = strings.TrimPrefix(s, "hipstershop.")
	if i := strings.Index(s, "/"); i > 0 {
		return strings.ToLower(s[:i])
	}
	return ""
}

func clamp01(x float64) float64 {
	switch {
	case x < 0:
		return 0
	case x > 1:
		return 1
	}
	return x
}

// ---- alerts ------------------------------------------------------------

// Alerts reports firing alerts as facts (where the symptom pages).
func Alerts(ctx context.Context, b obs.Backend, now time.Time) ([]Fact, error) {
	r, err := b.Alerts(ctx, obs.AlertQuery{TimeRange: obs.TimeRange{Start: now.Add(-BaselineStart)}})
	if err != nil {
		return nil, err
	}
	var out []Fact
	for _, a := range r.Alerts {
		if a.Resolved != nil && a.Resolved.Before(now.Add(-RecentWindow)) {
			continue // resolved long ago: probably the previous incident
		}
		f := Fact{Signal: SigAlert, Service: a.Service, Target: a.Labels["span_name"], At: a.FiringAt,
			Strength: 1, Detail: a.Summary, Evidence: []string{a.ID}, Values: map[string]float64{"firing": 1}}
		if a.Resolved != nil {
			f.Values["firing"] = 0 // resolved before now: context, not the current page
		}
		out = append(out, f)
	}
	return out, nil
}

func fmtPct(x float64) string { return fmt.Sprintf("%.0f%%", 100*x) }

// SortFacts orders facts by time with a total tiebreak, so merged facts are
// identical however the extractors (parallel graph nodes) interleave.
func SortFacts(fs []Fact) {
	sort.SliceStable(fs, func(i, j int) bool {
		if !fs[i].At.Equal(fs[j].At) {
			return fs[i].At.Before(fs[j].At)
		}
		return tiebreak(fs[i], fs[j])
	})
}

// tiebreak is a total order on facts for equal primary keys. Extractors build
// facts from maps, whose iteration order is random; without it, ties (and
// which facts survive a top-N cut) would differ from run to run, and so
// would the LLM prompt (ADR-018 amendment).
func tiebreak(a, b Fact) bool {
	if a.Signal != b.Signal {
		return a.Signal < b.Signal
	}
	if a.Service != b.Service {
		return a.Service < b.Service
	}
	if a.Target != b.Target {
		return a.Target < b.Target
	}
	if !a.At.Equal(b.At) {
		return a.At.Before(b.At)
	}
	if a.Detail != b.Detail {
		return a.Detail < b.Detail
	}
	return strings.Join(a.Evidence, ",") < strings.Join(b.Evidence, ",")
}
