package eval

import (
	"context"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/rank"
	"github.com/akshajnad/lantern/internal/replay"
	"github.com/akshajnad/lantern/internal/signals"
)

// RulesMethod is baseline (b): deterministic signals + the rules ranker, no
// LLM. Its mitigation is the runbook action for the top hypothesis's class.
type RulesMethod struct{}

func (RulesMethod) Name() string { return "rules" }

func (RulesMethod) Investigate(ctx context.Context, fx *replay.Fixture) (Investigation, error) {
	start := time.Now()
	b := replaybackend.Frozen(fx)
	fs, err := signals.All(ctx, b)
	if err != nil {
		return Investigation{}, err
	}
	var svcs []string
	for _, d := range fx.Snapshot.Deployments {
		svcs = append(svcs, d.Name)
	}
	r := rank.Rules(fs, svcs)
	inv := Investigation{Hypotheses: r.Hypotheses, RuledOut: r.RuledOut, TimeToFirstHypothesis: time.Since(start)}
	if len(r.Hypotheses) > 0 {
		top := r.Hypotheses[0]
		m := label.ExpectedMitigationFor(top.Class, top.Service)
		inv.Mitigation = &Mitigation{Action: m.Action, Target: m.Target}
	}
	return inv, nil
}
