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

func (m graphMethod) Investigate(ctx context.Context, fx *replay.Fixture) (eval.Investigation, error) {
	var audit *mcpserver.Auditor
	if m.auditDir != "" {
		_ = os.MkdirAll(m.auditDir, 0o755)
		f, err := os.Create(filepath.Join(m.auditDir, fx.Manifest.IncidentID+".audit.jsonl"))
		if err != nil {
			return eval.Investigation{}, err
		}
		defer f.Close()
		audit = mcpserver.NewAuditor(f)
	}
	srv := mcpserver.New(replaybackend.New(fx), mcpserver.Options{Audit: audit, AgentMaxResultBytes: map[string]int{"lantern": 64 << 20}})
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		return eval.Investigation{}, err
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "lantern"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		return eval.Investigation{}, err
	}
	defer cs.Close()
	b := mcpclient.New(cs)
	res, err := graph.Investigate(ctx, graph.Config{Backend: b, Ranker: m.ranker, Autonomy: m.autonomy, NoTopology: m.noTopo, NoCitationPolicy: m.noCite})
	inv := eval.Investigation{Hypotheses: res.Rank.Hypotheses, RuledOut: res.Rank.RuledOut, TimeToFirstHypothesis: res.FirstHypAt, KnownIDs: b.SeenIDs()}
	if res.Adjudication != nil {
		inv.CitedIDs = res.Adjudication.Cited
		inv.Fallback = res.Adjudication.Fallback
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
	return inv, err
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
	prices, err := llm.LoadPrices("config/prices.json")
	if err != nil {
		return nil, err
	}
	m, err := llm.New(ctx, ref)
	if err != nil {
		return nil, err
	}
	return &llm.Client{LLM: m, ModelID: ref.Model, Role: role, Prices: prices,
		CacheDir: "eval/cache/llm", Ledger: "eval/ledger.jsonl", MaxSpendUSD: llm.MaxSpendFromEnv()}, nil
}
