package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/akshajnad/lantern/internal/eval"
	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/llm"
	"github.com/akshajnad/lantern/internal/mcpserver"
	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/obs/mcpclient"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
)

// graphMethod runs the full investigation graph against a fixture served by
// an in-process obs-mcp (same code path as production, minus the network).
type graphMethod struct {
	name     string
	ranker   *llm.Client
	autonomy graph.Autonomy
	noTopo   bool
	noCite   bool
	auditDir string
}

func (m graphMethod) Name() string { return m.name }

// ModelID names the LLM behind the method ("" for rules only).
func (m graphMethod) ModelID() string {
	if m.ranker == nil {
		return ""
	}
	return m.ranker.ModelID
}

func (m graphMethod) Investigate(ctx context.Context, fx *replay.Fixture) (eval.Investigation, error) {
	var auditPath string
	if m.auditDir != "" {
		auditPath = filepath.Join(m.auditDir, fx.Manifest.IncidentID+".audit.jsonl")
	}
	res, seen, err := investigateOver(ctx, replaybackend.Frozen(fx), graph.Config{Ranker: m.ranker, Autonomy: m.autonomy, NoTopology: m.noTopo, NoCitationPolicy: m.noCite}, auditPath)
	return toInvestigation(res, seen), err
}

// investigateOver runs the graph against any backend through an in-process
// obs-mcp, so every tool call goes through the same policy, size caps and
// audit as a networked deployment. cfg.Backend is filled in here.
func investigateOver(ctx context.Context, b obs.Backend, cfg graph.Config, auditPath string) (graph.Result, map[string]bool, error) {
	var audit *mcpserver.Auditor
	if auditPath != "" {
		_ = os.MkdirAll(filepath.Dir(auditPath), 0o755)
		f, err := os.Create(auditPath)
		if err != nil {
			return graph.Result{}, nil, err
		}
		defer f.Close()
		audit = mcpserver.NewAuditor(f)
	}
	// Signal nodes read whole windows; 7 MiB keeps a result (plus the SDK's
	// text copy) under the transport's 16 MiB frame.
	srv := mcpserver.New(b, mcpserver.Options{Audit: audit, AgentMaxResultBytes: map[string]int{"lantern": 7 << 20}})
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		return graph.Result{}, nil, err
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "lantern"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		return graph.Result{}, nil, err
	}
	defer cs.Close()
	mb := mcpclient.New(cs)
	cfg.Backend = mb
	res, err := graph.Investigate(ctx, cfg)
	return res, mb.SeenIDs(), err
}

func toInvestigation(res graph.Result, seen map[string]bool) eval.Investigation {
	inv := eval.Investigation{Hypotheses: res.Rank.Hypotheses, RuledOut: res.Rank.RuledOut, TimeToFirstHypothesis: res.FirstHypAt, KnownIDs: seen}
	if res.Adjudication != nil {
		inv.CitedIDs = res.Adjudication.Cited
		inv.Fallback = res.Adjudication.Fallback
		inv.ReplayedLLM = eval.ReplayedLatency(res.Adjudication.Usage)
		for _, u := range res.Adjudication.Usage {
			inv.InputTokens += u.InputTokens
			inv.OutputTokens += u.OutputTokens
			inv.CostUSD += u.CostUSD
		}
	}
	if mm := res.Mitigation; mm != nil {
		inv.Mitigation = &eval.Mitigation{Action: mm.Action, Target: mm.Target, DryRun: mm.DryRun}
		if mm.Status == "executed" {
			inv.Executed = append(inv.Executed, *inv.Mitigation)
		}
	}
	return inv
}

// newRanker builds the LLM client for a role from config/models.json
// ("" or "none" = rules only).
func newRanker(ctx context.Context, role string) (*llm.Client, error) {
	if role == "" || role == "none" {
		return nil, nil
	}
	cfg, err := llm.LoadConfig("config/models.json")
	if err != nil {
		return nil, err
	}
	ref, ok := cfg.Roles[role]
	if !ok {
		return nil, fmt.Errorf("no model role %q in config/models.json", role)
	}
	if m := os.Getenv("LANTERN_RANKER_MODEL"); m != "" && role == "ranker" {
		ref.Model = m // deploy-time override (Terraform var ranker_model)
	}
	prices, err := llm.LoadPrices("config/prices.json")
	if err != nil {
		return nil, err
	}
	m, err := llm.New(ctx, ref)
	if err != nil {
		return nil, err
	}
	return &llm.Client{LLM: m, ModelID: ref.Model, Role: role, Prices: prices,
		CacheDir: "eval/cache/llm", Ledger: "eval/ledger.jsonl", MaxSpendUSD: llm.MaxSpendFromEnv(),
		Temperature: ref.Temperature, ThinkingLevel: ref.ThinkingLevel,
		ReasoningInOutput: ref.Backend == "openai" || ref.Backend == "ollama",
		JSONWordInInput:   ref.Backend == "openai"}, nil
}
