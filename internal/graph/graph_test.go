package graph

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/llm"
	"github.com/akshajnad/lantern/internal/mcpserver"
	"github.com/akshajnad/lantern/internal/obs/mcpclient"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
)

type ciCase struct {
	fx *replay.Fixture
	l  label.Label
}

func ciCases(t *testing.T) []ciCase {
	t.Helper()
	ls, err := label.ReadFile("../../labels/ci.jsonl")
	if err != nil {
		t.Skip("no CI labels")
	}
	var out []ciCase
	for _, l := range ls {
		fx, err := replay.Load(filepath.Join("../../fixtures/ci", l.IncidentID))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, ciCase{fx, l})
	}
	return out
}

// backend serves a fixture through obs-mcp, as in production.
func backend(t *testing.T, fx *replay.Fixture, audit *mcpserver.Auditor) *mcpclient.Backend {
	t.Helper()
	ctx := context.Background()
	rb := replaybackend.New(fx, replaybackend.WithClock(func() time.Time { return replaybackend.InvestigationStart(fx) }))
	srv := mcpserver.New(rb, mcpserver.Options{Audit: audit, AgentMaxResultBytes: map[string]int{"lantern": 64 << 20}})
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "lantern"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return mcpclient.New(cs)
}

func TestGraphRulesOnlyOverMCP(t *testing.T) {
	for _, c := range ciCases(t) {
		audit := mcpserver.NewAuditor(nil)
		res, err := Investigate(context.Background(), Config{Backend: backend(t, c.fx, audit), Autonomy: L1Suggest})
		if err != nil {
			t.Fatalf("%s: %v", c.l.IncidentID, err)
		}
		top := res.Rank.Hypotheses[0]
		if top.Service != c.l.TargetService || top.Class != c.l.FaultClass {
			t.Errorf("%s: top %s/%s, want %s/%s", c.l.IncidentID, top.Service, top.Class, c.l.TargetService, c.l.FaultClass)
		}
		if res.Mitigation == nil || res.Mitigation.Status != "suggested" || res.Mitigation.DryRun == "" {
			t.Errorf("%s: L1 must suggest with a dry run: %+v", c.l.IncidentID, res.Mitigation)
		}
		nodes := map[string]bool{}
		for _, s := range res.Steps {
			nodes[s.Node] = true
		}
		for _, n := range []string{"intake", "topology", "sig_logs", "sig_metrics", "sig_traces", "sig_changes", "rank", "mitigate"} {
			if !nodes[n] {
				t.Fatalf("%s: node %s did not run (%v)", c.l.IncidentID, n, nodes)
			}
		}
		if len(audit.Records()) < 7 || res.Groups == 0 || res.Pages < res.Groups {
			t.Fatalf("%s: audit=%d pages=%d groups=%d", c.l.IncidentID, len(audit.Records()), res.Pages, res.Groups)
		}
	}
}

func TestGraphWithLLMRanker(t *testing.T) {
	c := ciCases(t)[0]
	p, _ := llm.LoadPrices("../../config/prices.json")
	// The fake model echoes the first evidence ID shown for the true target.
	fake := &llm.Fake{InputTokens: 3000, OutputTokens: 150, Reply: func(prompt string) string {
		id := ""
		for _, line := range strings.Split(prompt, "\n") {
			if strings.Contains(line, " "+c.l.TargetService) && strings.Contains(line, "ev:") {
				i := strings.Index(line, "(ev:")
				id = strings.TrimSuffix(strings.SplitN(line[i+1:], ",", 2)[0], ")")
				break
			}
		}
		return `{"hypotheses":[{"service":"` + c.l.TargetService + `","class":"` + string(c.l.FaultClass) + `","confidence":0.8,"evidence":["` + id + `"],"why":"fake"}]}`
	}}
	client := &llm.Client{LLM: fake, ModelID: "fake", Role: "ranker", Prices: p}
	res, err := Investigate(context.Background(), Config{Backend: backend(t, c.fx, nil), Ranker: client, Autonomy: L1Suggest})
	if err != nil {
		t.Fatal(err)
	}
	if res.Adjudication == nil || res.Adjudication.Fallback != "" {
		t.Fatalf("adjudication failed: %+v", res.Adjudication)
	}
	if res.Rank.Hypotheses[0].Confidence != 0.8 || fake.Calls.Load() != 1 {
		t.Fatalf("LLM ranking not used: %+v", res.Rank.Hypotheses[0])
	}
}

func TestAutonomyGates(t *testing.T) {
	var rollout ciCase
	for _, c := range ciCases(t) {
		if c.l.FaultClass == label.BadRollout {
			rollout = c
		}
	}
	if rollout.fx == nil {
		t.Skip("no bad_rollout CI fixture")
	}
	run := func(a Autonomy, approve func(Mitigation) bool) Result {
		res, err := Investigate(context.Background(), Config{Backend: backend(t, rollout.fx, nil), Autonomy: a, Approve: approve})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if m := run(L0Observe, nil).Mitigation; m.Status != "observed" {
		t.Fatalf("L0: %+v", m)
	}
	if m := run(L2Approve, func(Mitigation) bool { return true }).Mitigation; m.Status != "approved" {
		t.Fatalf("L2 approve: %+v (graph must pause and resume)", m)
	}
	if m := run(L2Approve, nil).Mitigation; m.Status != "denied" {
		t.Fatalf("L2 deny: %+v", m)
	}
	m := run(L3Auto, nil).Mitigation
	if m.Status != "executed" && m.Status != "refused" {
		t.Fatalf("L3: %+v", m)
	}
	t.Logf("L3 on bad_rollout: %s %s %s", m.Status, m.Target, m.Reason)
}

func TestL3RefusesNonRollbacks(t *testing.T) {
	for _, c := range ciCases(t) {
		if c.l.FaultClass != label.RateLimit {
			continue
		}
		res, err := Investigate(context.Background(), Config{Backend: backend(t, c.fx, nil), Autonomy: L3Auto})
		if err != nil {
			t.Fatal(err)
		}
		if res.Mitigation.Status != "refused" {
			t.Fatalf("L3 must refuse non-rollback actions: %+v", res.Mitigation)
		}
	}
	_ = os.Getenv
}

// An overloaded model must degrade to the rules ranking, not fail the run.
func TestGraphFallsBackWhenLLMHangs(t *testing.T) {
	c := ciCases(t)[0]
	p, _ := llm.LoadPrices("../../config/prices.json")
	client := &llm.Client{LLM: &llm.Fake{Hang: true}, ModelID: "fake", Role: "ranker", Prices: p}
	res, err := Investigate(context.Background(), Config{Backend: backend(t, c.fx, nil), Ranker: client, Autonomy: L1Suggest,
		Timeout: 25 * time.Second, LLMBudget: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if res.Adjudication == nil || res.Adjudication.Fallback == "" || len(res.Rank.Hypotheses) == 0 || res.Mitigation == nil {
		t.Fatalf("want rules fallback with a mitigation, got adj=%+v hyps=%d mit=%v", res.Adjudication, len(res.Rank.Hypotheses), res.Mitigation)
	}
}
