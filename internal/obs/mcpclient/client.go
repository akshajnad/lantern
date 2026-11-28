// Package mcpclient implements obs.Backend over an MCP client session to
// obs-mcp, so agent graph nodes read telemetry only through the audited,
// policy-checked MCP server (ADR-002).
package mcpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/akshajnad/lantern/internal/obs"
)

// Backend is an obs.Backend backed by MCP tool calls.
type Backend struct {
	cs *mcp.ClientSession

	mu      sync.Mutex
	metrics []string
	seen    map[string]bool // every evidence ID returned (for citation checks)
}

// New wraps a connected session.
func New(cs *mcp.ClientSession) *Backend { return &Backend{cs: cs, seen: map[string]bool{}} }

// SeenIDs returns every evidence ID any tool call has returned.
func (b *Backend) SeenIDs() map[string]bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]bool, len(b.seen))
	for k := range b.seen {
		out[k] = true
	}
	return out
}

func call[T any](ctx context.Context, b *Backend, tool string, args any) (T, error) {
	var out T
	res, err := b.cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return out, fmt.Errorf("%s: %w", tool, err)
	}
	if res.IsError {
		msg := ""
		for _, c := range res.Content {
			if t, ok := c.(*mcp.TextContent); ok {
				msg += t.Text
			}
		}
		return out, fmt.Errorf("%s: %s", tool, msg)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("%s: decode: %w", tool, err)
	}
	b.record(raw)
	return out, nil
}

// record remembers evidence IDs by scanning for "ev:" strings in the result.
func (b *Backend) record(raw []byte) {
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, y := range x {
				walk(y)
			}
		case []any:
			for _, y := range x {
				walk(y)
			}
		case string:
			if strings.HasPrefix(x, "ev:") {
				b.seen[x] = true
			}
		}
	}
	var v any
	_ = json.Unmarshal(raw, &v)
	b.mu.Lock()
	walk(v)
	b.mu.Unlock()
}

// Now asks the server for its clock.
func (b *Backend) Now() time.Time {
	d, err := call[obs.Description](context.Background(), b, "describe", obs.DescribeQuery{})
	if err != nil {
		return time.Time{}
	}
	b.mu.Lock()
	b.metrics = d.Metrics
	b.mu.Unlock()
	return d.Now
}

// MetricNames returns the catalog (fetched with the clock).
func (b *Backend) MetricNames() []string {
	b.mu.Lock()
	m := b.metrics
	b.mu.Unlock()
	if m == nil {
		b.Now()
		b.mu.Lock()
		m = b.metrics
		b.mu.Unlock()
	}
	return m
}

func (b *Backend) Alerts(ctx context.Context, q obs.AlertQuery) (obs.AlertResult, error) {
	return call[obs.AlertResult](ctx, b, "list_alerts", q)
}
func (b *Backend) Logs(ctx context.Context, q obs.LogQuery) (obs.LogResult, error) {
	return call[obs.LogResult](ctx, b, "query_logs", q)
}
func (b *Backend) Metrics(ctx context.Context, q obs.MetricQuery) (obs.MetricResult, error) {
	return call[obs.MetricResult](ctx, b, "query_metrics", q)
}
func (b *Backend) Traces(ctx context.Context, q obs.TraceQuery) (obs.TraceResult, error) {
	return call[obs.TraceResult](ctx, b, "get_trace", q)
}
func (b *Backend) Changes(ctx context.Context, q obs.ChangeQuery) (obs.ChangeResult, error) {
	return call[obs.ChangeResult](ctx, b, "list_changes", q)
}
func (b *Backend) Topology(ctx context.Context, q obs.TopologyQuery) (obs.Topology, error) {
	return call[obs.Topology](ctx, b, "get_topology", q)
}
