// Package obs is the backend-agnostic observability model behind obs-mcp.
//
// One Backend interface is implemented by a replay backend (fixtures), and
// later by live (Loki/Prometheus/Tempo/K8s) and cloud (Cloud Logging,
// Monitoring, Trace) backends. Every item returned carries a deterministic
// evidence ID so the ranker's citations can be checked (ADR-002).
//
// All backends are read-only by construction: the interface has no writes.
package obs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

// Backend serves the five obs-mcp tools plus alerts.
type Backend interface {
	// Now is the investigation clock. Replay backends never return data
	// later than Now (ADR-003).
	Now() time.Time
	Alerts(ctx context.Context, q AlertQuery) (AlertResult, error)
	Logs(ctx context.Context, q LogQuery) (LogResult, error)
	Metrics(ctx context.Context, q MetricQuery) (MetricResult, error)
	Traces(ctx context.Context, q TraceQuery) (TraceResult, error)
	Changes(ctx context.Context, q ChangeQuery) (ChangeResult, error)
	Topology(ctx context.Context, q TopologyQuery) (Topology, error)
	// MetricNames lists queryable metric catalog names.
	MetricNames() []string
}

// TimeRange is an optional [Start, End]. Zero values mean "unbounded", and
// backends clamp End to Now.
type TimeRange struct {
	Start time.Time `json:"start,omitzero" jsonschema:"RFC3339 start; default now-30m"`
	End   time.Time `json:"end,omitzero" jsonschema:"RFC3339 end; default now (never later than now)"`
}

// Resolve fills defaults and clamps to now.
func (r TimeRange) Resolve(now time.Time, defaultLookback time.Duration) (time.Time, time.Time) {
	start, end := r.Start, r.End
	if end.IsZero() || end.After(now) {
		end = now
	}
	if start.IsZero() {
		start = end.Add(-defaultLookback)
	}
	if start.After(end) {
		start = end
	}
	return start, end
}

// EvidenceID returns "ev:<kind>:<12 hex>" for a canonical encoding of v.
func EvidenceID(kind string, v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(append([]byte(kind+"\x00"), b...))
	return "ev:" + kind + ":" + hex.EncodeToString(h[:6])
}

// ---- describe ----------------------------------------------------------

// DescribeQuery takes no arguments.
type DescribeQuery struct{}

// Description is the server's clock and capabilities.
type Description struct {
	Now     time.Time `json:"now"`
	Metrics []string  `json:"metrics"`
}

// ---- alerts ------------------------------------------------------------

type AlertQuery struct {
	TimeRange
}

type Alert struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Service  string            `json:"service"`
	FiringAt time.Time         `json:"firing_at"`
	Resolved *time.Time        `json:"resolved_at,omitempty"`
	Summary  string            `json:"summary"`
	Labels   map[string]string `json:"labels,omitempty"`
}

type AlertResult struct {
	Alerts []Alert `json:"alerts"`
}

// ---- logs --------------------------------------------------------------

type LogQuery struct {
	TimeRange
	Service  string `json:"service,omitempty" jsonschema:"only this service"`
	Contains string `json:"contains,omitempty" jsonschema:"case-insensitive substring"`
	Severity string `json:"severity,omitempty" jsonschema:"minimum severity: debug|info|warn|error"`
	Limit    int    `json:"limit,omitempty" jsonschema:"max lines, default 200"`
}

type LogLine struct {
	ID       string    `json:"id"`
	TS       time.Time `json:"ts"`
	Service  string    `json:"service"`
	Pod      string    `json:"pod,omitempty"`
	Severity string    `json:"severity,omitempty"`
	Body     string    `json:"body"`
}

type LogResult struct {
	Lines        []LogLine `json:"lines"`
	TotalMatched int       `json:"total_matched"`
	Truncated    bool      `json:"truncated"`
}

// ---- metrics -----------------------------------------------------------

type MetricQuery struct {
	TimeRange
	Metric string            `json:"metric" jsonschema:"catalog metric name (see list in tool description)"`
	Match  map[string]string `json:"match,omitempty" jsonschema:"exact label matches, e.g. {\"service_name\":\"frontend\"}"`
}

type Point struct {
	T time.Time `json:"t"`
	V float64   `json:"v"`
}

type Series struct {
	ID     string            `json:"id"`
	Metric string            `json:"metric"`
	Labels map[string]string `json:"labels"`
	Points []Point           `json:"points"`
}

type MetricResult struct {
	Series    []Series `json:"series"`
	Truncated bool     `json:"truncated"`
}

// ---- traces ------------------------------------------------------------

type TraceQuery struct {
	TimeRange
	TraceID       string `json:"trace_id,omitempty" jsonschema:"fetch one trace by ID"`
	Service       string `json:"service,omitempty" jsonschema:"traces touching this service"`
	ErrorsOnly    bool   `json:"errors_only,omitempty"`
	MinDurationMs int    `json:"min_duration_ms,omitempty"`
	Limit         int    `json:"limit,omitempty" jsonschema:"max traces, default 20"`
}

type Span struct {
	SpanID   string            `json:"span_id"`
	ParentID string            `json:"parent_id,omitempty"`
	Service  string            `json:"service"`
	Name     string            `json:"name"`
	Kind     string            `json:"kind"`
	Start    time.Time         `json:"start"`
	Duration time.Duration     `json:"duration_ns"`
	Status   string            `json:"status,omitempty"`
	Message  string            `json:"message,omitempty"`
	Attrs    map[string]string `json:"attrs,omitempty"`
}

type Trace struct {
	ID       string        `json:"id"`
	TraceID  string        `json:"trace_id"`
	Root     string        `json:"root"`
	Start    time.Time     `json:"start"`
	Duration time.Duration `json:"duration_ns"`
	Error    bool          `json:"error"`
	Spans    []Span        `json:"spans"`
}

type TraceResult struct {
	Traces       []Trace `json:"traces"`
	TotalMatched int     `json:"total_matched"`
	Truncated    bool    `json:"truncated"`
}

// ---- changes -----------------------------------------------------------

type ChangeQuery struct {
	TimeRange
	Kind string `json:"kind,omitempty" jsonschema:"deployment|configmap|secret|service|pod"`
}

type Change struct {
	ID        string    `json:"id"`
	TS        time.Time `json:"ts"`
	Kind      string    `json:"kind"`
	Namespace string    `json:"namespace"`
	Name      string    `json:"name"`
	Verb      string    `json:"verb"`
	User      string    `json:"user,omitempty"`
	Cause     string    `json:"cause,omitempty"`
	Summary   string    `json:"summary"`
	Diff      []string  `json:"diff,omitempty"`
}

type ChangeResult struct {
	Changes []Change `json:"changes"`
}

// ---- topology ----------------------------------------------------------

type TopologyQuery struct {
	TimeRange
}

type Node struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Kind      string            `json:"kind"` // service | datastore | edge
	Image     string            `json:"image,omitempty"`
	Resources map[string]string `json:"resources,omitempty"`
}

// Edge is a caller -> callee dependency. Sources records where the edge was
// seen: "config" (declared *_ADDR env), "traces", "servicegraph".
type Edge struct {
	ID      string   `json:"id"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Sources []string `json:"sources"`
}

type Topology struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}
