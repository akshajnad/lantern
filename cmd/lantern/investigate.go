package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/replay"
)

// lantern investigate --incident <id> [--mode replay] [--fixtures dir] [--model none|ranker|local] [--autonomy 1] [--json]
func runInvestigate(args []string) error {
	fs := flag.NewFlagSet("investigate", flag.ContinueOnError)
	incident := fs.String("incident", "", "incident ID (fixture directory name)")
	mode := fs.String("mode", "replay", "replay (live arrives with the live obs-mcp backend)")
	fixtures := fs.String("fixtures", "fixtures/ci", "fixture root")
	role := fs.String("model", "none", "LLM role for the ranker: none | ranker | local")
	autonomy := fs.Int("autonomy", 1, "0 observe, 1 suggest, 2 approve, 3 auto (whitelisted)")
	asJSON := fs.Bool("json", false, "print the full result as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *mode != "replay" {
		return fmt.Errorf("mode %q not implemented yet", *mode)
	}
	if *incident == "" {
		return fmt.Errorf("--incident is required")
	}
	fx, err := replay.Load(filepath.Join(*fixtures, *incident))
	if err != nil {
		return err
	}
	ctx := context.Background()
	rk, err := newRanker(ctx, *role)
	if err != nil {
		return err
	}
	m := graphMethod{name: "investigate", ranker: rk, autonomy: graph.Autonomy(*autonomy), auditDir: ".cache/audit"}
	inv, err := m.Investigate(ctx, fx)
	if err != nil {
		return err
	}
	if *asJSON {
		b, _ := json.MarshalIndent(inv, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("Incident %s, investigation started at %s\n\nRanked root causes:\n", *incident, fx.Manifest.AlertTime.Add(30e9).Format("15:04:05"))
	for i, h := range inv.Hypotheses {
		if i >= 3 {
			break
		}
		fmt.Printf("  %d. %s / %s  (confidence %.2f)\n", i+1, h.Service, h.Class, h.Confidence)
		for _, r := range h.Reasons {
			fmt.Printf("       %s\n", r)
		}
		fmt.Printf("       evidence: %s\n", strings.Join(first(h.Evidence, 4), ", "))
	}
	if len(inv.RuledOut) > 0 {
		fmt.Println("\nRuled out:")
		for i, r := range inv.RuledOut {
			if i >= 4 {
				break
			}
			fmt.Printf("  - %s: %s\n", r.Service, r.Reason)
		}
	}
	if inv.Mitigation != nil {
		fmt.Printf("\nMitigation (autonomy L%d): %s %s\n  %s\n", *autonomy, inv.Mitigation.Action, inv.Mitigation.Target, inv.Mitigation.DryRun)
	}
	if inv.Fallback != "" {
		fmt.Printf("\nLLM adjudication fell back to rules: %s\n", inv.Fallback)
	}
	fmt.Printf("\nTime to first hypothesis: %s, cost $%.4f, audit: .cache/audit/%s.audit.jsonl\n", inv.TimeToFirstHypothesis.Round(1e6), inv.CostUSD, *incident)
	return nil
}

func first(xs []string, n int) []string {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}
