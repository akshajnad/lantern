package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/historian"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
	"github.com/akshajnad/lantern/internal/signals"
)

// devLabels is the only label file the Historian ever reads (ADR-023).
const devLabels = "labels/dev.jsonl"

// buildHistorian indexes every verified dev incident. Facts come from the
// rules-only pipeline over the replay fixture (cached under cacheDir, keyed
// by incident), labels from labels/dev.jsonl.
func buildHistorian(ctx context.Context, fixtureRoot, cacheDir string) (*historian.Index, error) {
	ls, err := label.ReadFile(devLabels)
	if err != nil {
		return nil, err
	}
	var entries []historian.Entry
	for _, l := range ls {
		if l.Split != label.Dev || l.Impact != label.ImpactVerified {
			continue
		}
		fs, err := devFacts(ctx, filepath.Join(fixtureRoot, l.IncidentID), filepath.Join(cacheDir, l.IncidentID+".facts.json"))
		if err != nil {
			return nil, fmt.Errorf("historian: %s: %w", l.IncidentID, err)
		}
		entries = append(entries, historian.Entry{IncidentID: l.IncidentID, Service: l.TargetService, Class: l.FaultClass, Tokens: historian.Tokens(fs)})
	}
	return historian.New(entries)
}

func devFacts(ctx context.Context, fixtureDir, cachePath string) (signals.Facts, error) {
	var fs signals.Facts
	if b, err := os.ReadFile(cachePath); err == nil && json.Unmarshal(b, &fs) == nil {
		return fs, nil
	}
	fx, err := replay.Load(fixtureDir)
	if err != nil {
		return fs, err
	}
	res, _, err := investigateOver(ctx, replaybackend.Frozen(fx), graph.Config{}, "")
	if err != nil {
		return fs, err
	}
	if b, err := json.Marshal(res.Facts); err == nil {
		_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
		_ = os.WriteFile(cachePath, b, 0o644)
	}
	return res.Facts, nil
}

// runHistorian reports, leave-one-out over dev, how often the nearest past
// incident alone names the right service and class. It is a diagnostic of
// the memory, not a method in the results table.
func runHistorian(args []string) error {
	fs := flag.NewFlagSet("historian", flag.ContinueOnError)
	fixtures := fs.String("fixtures", "fixtures/v1", "fixture root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	ix, err := buildHistorian(ctx, *fixtures, ".cache/historian")
	if err != nil {
		return err
	}
	ls, err := label.ReadFile(devLabels)
	if err != nil {
		return err
	}
	var n, any, top1, svc int
	for _, l := range ls {
		if l.Split != label.Dev || l.Impact != label.ImpactVerified {
			continue
		}
		f, err := devFacts(ctx, filepath.Join(*fixtures, l.IncidentID), filepath.Join(".cache/historian", l.IncidentID+".facts.json"))
		if err != nil {
			return err
		}
		n++
		ps := ix.Recall(f, l.IncidentID, 3)
		if len(ps) == 0 {
			continue
		}
		any++
		if ps[0].Service == l.TargetService {
			svc++
			if ps[0].Class == l.FaultClass {
				top1++
			}
		}
	}
	fmt.Printf("dev incidents: %d (memory: %d, leave-one-out)\nwith a precedent above %.2f: %d\nnearest precedent = truth (service+class): %d (%.0f%%)\nnearest precedent = truth (service only): %d (%.0f%%)\n",
		n, ix.Len(), historian.MinSimilarity, any, top1, 100*float64(top1)/float64(max(n, 1)), svc, 100*float64(svc)/float64(max(n, 1)))
	return nil
}
