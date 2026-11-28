// Package mcpserver exposes an obs.Backend as Lantern's read-only MCP server
// (obs-mcp), built on the official modelcontextprotocol/go-sdk.
//
// Every tool call passes through the same guard:
//
//	identify agent (MCP clientInfo.name) -> allow/deny -> call backend ->
//	cap result size -> append audit record
//
// The backend interface has no write methods, so the server is read-only by
// construction.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/akshajnad/lantern/internal/obs"
)

// Policy is the per-agent tool policy. An agent may call a tool if it is in
// Allow[agent] (or Allow["*"]) and not in Deny[agent].
type Policy struct {
	Allow map[string][]string `json:"allow"`
	Deny  map[string][]string `json:"deny"`
}

// DefaultPolicy lets every agent read everything.
func DefaultPolicy() Policy { return Policy{Allow: map[string][]string{"*": {"*"}}} }

func (p Policy) permits(agent, tool string) bool {
	in := func(list []string) bool {
		for _, t := range list {
			if t == "*" || t == tool {
				return true
			}
		}
		return false
	}
	if in(p.Deny[agent]) || in(p.Deny["*"]) {
		return false
	}
	return in(p.Allow[agent]) || in(p.Allow["*"])
}

// AuditRecord is one tool call.
type AuditRecord struct {
	TS        time.Time       `json:"ts"`
	Agent     string          `json:"agent"`
	Tool      string          `json:"tool"`
	Args      json.RawMessage `json:"args"`
	Allowed   bool            `json:"allowed"`
	Error     string          `json:"error,omitempty"`
	Bytes     int             `json:"bytes"`
	Truncated bool            `json:"truncated,omitempty"`
	LatencyMs int64           `json:"latency_ms"`
	Evidence  int             `json:"evidence"` // items with evidence IDs returned
}

// Auditor appends audit records as JSONL.
type Auditor struct {
	mu  sync.Mutex
	w   io.Writer
	all []AuditRecord
}

// NewAuditor writes to w (nil keeps records in memory only).
func NewAuditor(w io.Writer) *Auditor { return &Auditor{w: w} }

func (a *Auditor) add(r AuditRecord) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.all = append(a.all, r)
	if a.w != nil {
		b, _ := json.Marshal(r)
		_, _ = a.w.Write(append(b, '\n'))
	}
}

// Records returns a copy of every record so far.
func (a *Auditor) Records() []AuditRecord {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]AuditRecord(nil), a.all...)
}

// Options configures the server.
type Options struct {
	Policy Policy
	Audit  *Auditor
	// MaxResultBytes caps a tool result's JSON size (default 64 KiB). Larger
	// results are trimmed and marked truncated, so one call can't blow an
	// agent's context or token budget.
	MaxResultBytes int
	// AgentMaxResultBytes overrides the cap per agent. Deterministic signal
	// nodes read whole windows (no context to protect); LLM agents don't.
	AgentMaxResultBytes map[string]int
}

func (o Options) capFor(agent string) int {
	if c, ok := o.AgentMaxResultBytes[agent]; ok {
		return c
	}
	return o.MaxResultBytes
}

// New builds the MCP server for a backend.
func New(b obs.Backend, opt Options) *mcp.Server {
	if opt.MaxResultBytes <= 0 {
		opt.MaxResultBytes = 64 << 10
	}
	if opt.Audit == nil {
		opt.Audit = NewAuditor(nil)
	}
	if opt.Policy.Allow == nil {
		opt.Policy = DefaultPolicy()
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "obs-mcp", Version: "v0.1.0"}, nil)
	g := &guard{opt: opt}

	addTool(s, g, &mcp.Tool{Name: "describe", Description: "The investigation clock (now) and the metric catalog. Call first."},
		func(context.Context, obs.DescribeQuery) (obs.Description, error) {
			return obs.Description{Now: b.Now(), Metrics: b.MetricNames()}, nil
		},
		func(r *obs.Description) (int, func()) { return 1, func() {} })
	addTool(s, g, &mcp.Tool{Name: "list_alerts", Description: "Alerts that have fired, with their firing and resolve times. Start here."},
		func(ctx context.Context, in obs.AlertQuery) (obs.AlertResult, error) { return b.Alerts(ctx, in) },
		func(r *obs.AlertResult) (int, func()) {
			return len(r.Alerts), func() { r.Alerts = r.Alerts[:len(r.Alerts)/2] }
		})
	addTool(s, g, &mcp.Tool{Name: "query_logs", Description: "Application log lines, newest first. Filter by service, substring and minimum severity."},
		func(ctx context.Context, in obs.LogQuery) (obs.LogResult, error) { return b.Logs(ctx, in) },
		func(r *obs.LogResult) (int, func()) {
			return len(r.Lines), func() { r.Lines = r.Lines[:len(r.Lines)/2]; r.Truncated = true }
		})
	addTool(s, g, &mcp.Tool{Name: "query_metrics", Description: fmt.Sprintf("Metric series at 15s resolution. metric is one of: %v", b.MetricNames())},
		func(ctx context.Context, in obs.MetricQuery) (obs.MetricResult, error) { return b.Metrics(ctx, in) },
		func(r *obs.MetricResult) (int, func()) {
			return len(r.Series), func() { r.Series = r.Series[:len(r.Series)/2]; r.Truncated = true }
		})
	addTool(s, g, &mcp.Tool{Name: "get_trace", Description: "Distributed traces: one by trace_id, or a search by service / errors_only / min_duration_ms (errors and slowest first)."},
		func(ctx context.Context, in obs.TraceQuery) (obs.TraceResult, error) { return b.Traces(ctx, in) },
		func(r *obs.TraceResult) (int, func()) {
			return len(r.Traces), func() { r.Traces = r.Traces[:len(r.Traces)/2]; r.Truncated = true }
		})
	addTool(s, g, &mcp.Tool{Name: "list_changes", Description: "Changes to the system from the audit log: deployments (with field diffs), configmaps (line diffs), secrets (metadata only), services."},
		func(ctx context.Context, in obs.ChangeQuery) (obs.ChangeResult, error) { return b.Changes(ctx, in) },
		func(r *obs.ChangeResult) (int, func()) {
			return len(r.Changes), func() { r.Changes = r.Changes[:len(r.Changes)/2] }
		})
	addTool(s, g, &mcp.Tool{Name: "get_topology", Description: "Services and caller->callee edges, each with where it was observed (config, traces, servicegraph)."},
		func(ctx context.Context, in obs.TopologyQuery) (obs.Topology, error) { return b.Topology(ctx, in) },
		func(r *obs.Topology) (int, func()) {
			return len(r.Nodes) + len(r.Edges), func() { r.Edges = r.Edges[:len(r.Edges)/2] }
		})
	return s
}

type guard struct{ opt Options }

// addTool registers a typed tool behind the guard. trim returns the item
// count and a function that halves the result (used to fit the size cap).
func addTool[In, Out any](s *mcp.Server, g *guard, t *mcp.Tool, fn func(context.Context, In) (Out, error), trim func(*Out) (int, func())) {
	mcp.AddTool(s, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		var zero Out
		start := time.Now()
		agent := "unknown"
		if req != nil && req.Session != nil {
			if ip := req.Session.InitializeParams(); ip != nil && ip.ClientInfo != nil && ip.ClientInfo.Name != "" {
				agent = ip.ClientInfo.Name
			}
		}
		args, _ := json.Marshal(in)
		rec := AuditRecord{TS: start.UTC(), Agent: agent, Tool: t.Name, Args: args}
		defer func() { rec.LatencyMs = time.Since(start).Milliseconds(); g.opt.Audit.add(rec) }()

		if !g.opt.Policy.permits(agent, t.Name) {
			rec.Error = "denied by policy"
			return nil, zero, fmt.Errorf("agent %q may not call %s", agent, t.Name)
		}
		rec.Allowed = true
		out, err := fn(ctx, in)
		if err != nil {
			rec.Error = err.Error()
			return nil, zero, err
		}
		b, _ := json.Marshal(out)
		limit := g.opt.capFor(agent)
		for n, half := trim(&out); len(b) > limit && n > 1; n, half = trim(&out) {
			half()
			rec.Truncated = true
			b, _ = json.Marshal(out)
		}
		rec.Bytes = len(b)
		rec.Evidence, _ = trim(&out)
		return nil, out, nil
	})
}
