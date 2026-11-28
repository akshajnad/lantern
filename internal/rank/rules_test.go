package rank

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
	"github.com/akshajnad/lantern/internal/signals"
)

// TestCIFixtures ranks each CI incident at its alert time and reports top-1/3.
// It is a regression guard, not the accuracy table (that's `make eval` on
// the dev split).
func TestCIFixtures(t *testing.T) {
	ls, err := label.ReadFile("../../labels/ci.jsonl")
	if err != nil {
		t.Skip("no CI labels")
	}
	top1, top3 := 0, 0
	for _, l := range ls {
		fx, err := replay.Load(filepath.Join("../../fixtures/ci", l.IncidentID))
		if err != nil {
			t.Fatal(err)
		}
		b := replaybackend.New(fx, replaybackend.WithClock(func() time.Time { return replaybackend.InvestigationStart(fx) }))
		fs, err := signals.All(context.Background(), b)
		if err != nil {
			t.Fatal(err)
		}
		var svcs []string
		for _, d := range fx.Snapshot.Deployments {
			svcs = append(svcs, d.Name)
		}
		r := Rules(fs, svcs)
		rank := -1
		for i, h := range r.Hypotheses {
			if h.Service == l.TargetService && h.Class == l.FaultClass {
				rank = i
				break
			}
		}
		if rank == 0 {
			top1++
		}
		if rank >= 0 && rank < 3 {
			top3++
		}
		t.Logf("%-13s %-22s rank=%d", l.FaultClass, l.TargetService, rank+1)
		for i, h := range r.Hypotheses {
			if i >= 3 {
				break
			}
			t.Logf("    #%d %.2f (conf %.2f) %s/%s %v", i+1, h.Score, h.Confidence, h.Service, h.Class, h.Reasons)
		}
		for _, h := range r.Hypotheses {
			if len(h.Evidence) == 0 {
				t.Errorf("hypothesis %s/%s cites no evidence", h.Service, h.Class)
			}
		}
	}
	t.Logf("CI top-1 %d/%d, top-3 %d/%d", top1, len(ls), top3, len(ls))
	if top3 < len(ls)*3/4 {
		t.Errorf("rules ranker regressed: top-3 %d/%d", top3, len(ls))
	}
}
