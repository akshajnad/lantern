package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/akshajnad/lantern/internal/tsfm"
	"os"
	"path/filepath"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/eval"
	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/replay"
)

// lantern eval --split dev|heldout|ci [--method rules] [--fixtures dir] [--labels path]
func runEval(args []string) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	split := fs.String("split", "dev", "dev | heldout | ci")
	methodName := fs.String("method", "rules", "rules (baseline b) | dump (baseline a, single prompt) | lantern (full graph over MCP)")
	role := fs.String("model", "none", "LLM role for the lantern method's ranker: none | ranker | ranker-lite | ranker-gemini | ranker-gemini-lite | local")
	autonomy := fs.Int("autonomy", 1, "autonomy level 0-3 for the lantern method")
	noTopo := fs.Bool("no-topology", false, "ablation: drop caller->callee knowledge")
	noCite := fs.Bool("no-citations", false, "ablation: don't require evidence citations")
	withHist := fs.Bool("historian", false, "lantern: show the ranker similar past dev incidents (leave-one-out on dev)")
	withScribe := fs.Bool("scribe", false, "lantern: write a postmortem per incident with the summarizer role")
	forecastURL := fs.String("forecast", "", "lantern: add the TimesFM forecast-residual signal from this sidecar URL (e.g. http://127.0.0.1:8099)")
	fixtures := fs.String("fixtures", "", "fixture root (default fixtures/v1, or fixtures/ci for --split ci)")
	labels := fs.String("labels", "", "label file (default labels/<split>.jsonl)")
	outRoot := fs.String("out", "eval/reports", "report root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *fixtures == "" {
		*fixtures = map[bool]string{true: "fixtures/ci", false: "fixtures/v1"}[*split == "ci"]
	}
	if *labels == "" {
		*labels = "labels/" + *split + ".jsonl"
	}
	var m eval.Method
	switch *methodName {
	case "rules":
		m = eval.RulesMethod{}
	case "lantern":
		rk, err := newRanker(context.Background(), *role)
		if err != nil {
			return err
		}
		name := "lantern-" + *role
		if *noTopo {
			name += "-notopo"
		}
		if *noCite {
			name += "-nocite"
		}
		gm := graphMethod{name: name, ranker: rk, autonomy: graph.Autonomy(*autonomy), noTopo: *noTopo, noCite: *noCite}
		if *withHist {
			// Memory is always the dev incidents, whatever split is scored.
			ix, err := buildHistorian(context.Background(), "fixtures/v1", ".cache/historian")
			if err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "historian: %d dev incidents in memory\n", ix.Len())
			gm.hist = ix
			gm.name += "-historian"
		}
		if *forecastURL != "" {
			gm.fc = &tsfm.Client{URL: *forecastURL, CacheDir: ".cache/tsfm", ReplayLatency: true}
			gm.name += "-timesfm"
		}
		if *withScribe {
			if gm.scribe, err = newRanker(context.Background(), "summarizer"); err != nil {
				return err
			}
			gm.name += "-scribe"
		}
		m = gm
	case "dump":
		r := *role
		if r == "none" {
			r = "baseline"
		}
		c, err := newRanker(context.Background(), r)
		if err != nil {
			return err
		}
		m = eval.DumpMethod{Client: c}
	default:
		return fmt.Errorf("unknown method %q", *methodName)
	}
	ls, err := label.ReadFile(*labels)
	if err != nil {
		return err
	}
	runID := time.Now().UTC().Format("20060102T150405Z") + "-" + m.Name() + "-" + *split
	out := filepath.Join(*outRoot, runID)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if *split == string(label.HeldOut) {
		// ADR-007: every held-out run is logged, and the count is reported.
		f, err := os.OpenFile("eval/heldout_runs.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		b, _ := json.Marshal(map[string]any{"run": runID, "method": m.Name(), "at": time.Now().UTC()})
		_, _ = f.Write(append(b, '\n'))
		f.Close()
		fmt.Fprintln(os.Stderr, "NOTE: held-out run logged to eval/heldout_runs.jsonl")
	}

	runs, err := os.Create(filepath.Join(out, "runs.jsonl"))
	if err != nil {
		return err
	}
	defer runs.Close()
	var results []eval.Result
	ctx := context.Background()
	for _, l := range ls {
		if l.Impact != label.ImpactVerified {
			continue // no_impact incidents are excluded from scoring (ADR-006)
		}
		fx, err := replay.Load(filepath.Join(*fixtures, l.IncidentID))
		if err != nil {
			return fmt.Errorf("%s: %w", l.IncidentID, err)
		}
		t0 := time.Now()
		inv, err := m.Investigate(ctx, fx)
		inv.Total = time.Since(t0) + inv.ReplayedLLM
		if inv.Postmortem != nil {
			inv.Total -= inv.Postmortem.Took // the ranking's time, not the write-up's
			_ = os.MkdirAll(filepath.Join(out, "postmortems"), 0o755)
			_ = os.WriteFile(filepath.Join(out, "postmortems", l.IncidentID+".md"), []byte(inv.Postmortem.Markdown), 0o644)
		}
		r := eval.Score(l, inv)
		if err != nil {
			r.Error = err.Error()
		}
		results = append(results, r)
		b, err := json.Marshal(map[string]any{"result": r, "investigation": inv})
		if err != nil {
			return fmt.Errorf("%s: encode run record: %w", l.IncidentID, err)
		}
		if _, err := runs.Write(append(b, '\n')); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "%-17s %-13s %-22s rank=%d pred=%s\n", l.IncidentID, l.FaultClass, l.TargetService, r.Rank, r.Predicted)
	}
	s := eval.Summarize(m.Name(), label.Split(*split), results)
	if mm, ok := m.(interface{ ModelID() string }); ok {
		s.Model = mm.ModelID()
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode summary: %w", err)
	}
	if err := os.WriteFile(filepath.Join(out, "results.json"), b, 0o644); err != nil {
		return err
	}
	md := s.Markdown()
	if err := os.WriteFile(filepath.Join(out, "results.md"), []byte(md), 0o644); err != nil {
		return err
	}
	fmt.Println(md)
	fmt.Fprintln(os.Stderr, "report:", out)
	return nil
}
