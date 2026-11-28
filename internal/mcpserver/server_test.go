package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
)

func fixture(t *testing.T) *replay.Fixture {
	t.Helper()
	dir := "../../fixtures/ci"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skip("no CI fixtures")
	}
	for _, e := range entries {
		if e.IsDir() {
			fx, err := replay.Load(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			return fx
		}
	}
	t.Skip("no CI fixtures")
	return nil
}

func connect(t *testing.T, srv *mcp.Server, agent string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: agent, Version: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args any) (*mcp.CallToolResult, error) {
	t.Helper()
	return cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
}

func TestAllToolsServeReplay(t *testing.T) {
	fx := fixture(t)
	audit := NewAuditor(nil)
	b := replaybackend.New(fx)
	cs := connect(t, New(b, Options{Audit: audit}), "ranker")

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools.Tools {
		names = append(names, tl.Name)
	}
	want := []string{"get_topology", "get_trace", "list_alerts", "list_changes", "query_logs", "query_metrics"}
	for _, w := range want {
		if !strings.Contains(strings.Join(names, ","), w) {
			t.Fatalf("missing tool %s in %v", w, names)
		}
	}
	// Read-only by construction: no tool name suggests a mutation.
	mut := regexp.MustCompile(`(?i)create|update|delete|patch|apply|restart|scale|exec|write|set_`)
	for _, n := range names {
		if mut.MatchString(n) {
			t.Fatalf("tool %q looks like a write", n)
		}
	}

	cases := []struct {
		tool string
		args any
		key  string
	}{
		{"list_alerts", map[string]any{}, "alerts"},
		{"query_logs", map[string]any{"limit": 5}, "lines"},
		{"query_metrics", map[string]any{"metric": "request_rate"}, "series"},
		{"get_trace", map[string]any{"errors_only": false, "limit": 3}, "traces"},
		{"list_changes", map[string]any{}, "changes"},
		{"get_topology", map[string]any{}, "edges"},
	}
	for _, c := range cases {
		res, err := call(t, cs, c.tool, c.args)
		if err != nil || res.IsError {
			t.Fatalf("%s: err=%v result=%+v", c.tool, err, res)
		}
		b, _ := json.Marshal(res.StructuredContent)
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: %v", c.tool, err)
		}
		if _, ok := m[c.key]; !ok {
			t.Fatalf("%s: result lacks %q: %.200s", c.tool, c.key, b)
		}
	}
	recs := audit.Records()
	if len(recs) != len(cases) {
		t.Fatalf("want %d audit records, got %d", len(cases), len(recs))
	}
	for _, r := range recs {
		if r.Agent != "ranker" || !r.Allowed || r.Bytes == 0 {
			t.Fatalf("bad audit record %+v", r)
		}
	}
}

func TestPolicyDeniesAndAudits(t *testing.T) {
	fx := fixture(t)
	audit := NewAuditor(nil)
	pol := Policy{
		Allow: map[string][]string{"*": {"*"}, "scribe": {"list_alerts", "list_changes"}},
		Deny:  map[string][]string{"scribe": {"get_trace"}},
	}
	srv := New(replaybackend.New(fx), Options{Policy: pol, Audit: audit})
	cs := connect(t, srv, "scribe")
	res, err := call(t, cs, "get_trace", map[string]any{})
	if err == nil && (res == nil || !res.IsError) {
		t.Fatal("denied tool call succeeded")
	}
	if res, err := call(t, cs, "list_alerts", map[string]any{}); err != nil || res.IsError {
		t.Fatalf("allowed call failed: %v", err)
	}
	recs := audit.Records()
	if len(recs) != 2 || recs[0].Allowed || recs[0].Error == "" || !recs[1].Allowed {
		t.Fatalf("audit should record the denial then the allowed call: %+v", recs)
	}
	if !(Policy{Allow: map[string][]string{"a": {"x"}}}).permits("a", "x") || (Policy{Allow: map[string][]string{"a": {"x"}}}).permits("b", "x") {
		t.Fatal("permits() logic wrong")
	}
}

func TestResultSizeCap(t *testing.T) {
	fx := fixture(t)
	audit := NewAuditor(nil)
	cs := connect(t, New(replaybackend.New(fx), Options{Audit: audit, MaxResultBytes: 4 << 10}), "signals")
	res, err := call(t, cs, "query_logs", map[string]any{"limit": 500})
	if err != nil || res.IsError {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if len(b) > 6<<10 {
		t.Fatalf("result %d bytes exceeds cap", len(b))
	}
	r := audit.Records()[0]
	if !r.Truncated || !strings.Contains(string(b), `"truncated":true`) {
		t.Fatalf("truncation not flagged: audit=%+v", r)
	}
}
