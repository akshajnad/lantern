package eval

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/llm"
	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/rank"
	"github.com/akshajnad/lantern/internal/replay"
)

// DumpMethod is baseline (a): every telemetry source for the incident window
// is serialized into one prompt (capped at MaxPromptChars, ~100k tokens) and
// a single LLM call ranks causes. No signal extraction, no rules, no tools.
type DumpMethod struct {
	Client         *llm.Client
	MaxPromptChars int // default 400_000 (~100k tokens at ~4 chars/token)
}

func (DumpMethod) Name() string { return "dump" }

// ModelID names the LLM behind the baseline.
func (m DumpMethod) ModelID() string { return m.Client.ModelID }

func (m DumpMethod) Investigate(ctx context.Context, fx *replay.Fixture) (Investigation, error) {
	start := time.Now()
	b := replaybackend.Frozen(fx)
	maxChars := m.MaxPromptChars
	if maxChars <= 0 {
		maxChars = 400_000
	}
	prompt, known, err := DumpPrompt(ctx, b, fx, maxChars)
	if err != nil {
		return Investigation{}, err
	}
	var svcs []string
	for _, d := range fx.Snapshot.Deployments {
		svcs = append(svcs, d.Name)
	}
	// Reuse the adjudicator's schema, validation, retry and fallback, with no
	// rules candidates (the fallback is an empty ranking).
	adj := rank.AdjudicateRaw(ctx, m.Client, prompt, known, svcs, true)
	replayed := ReplayedLatency(adj.Usage)
	inv := Investigation{Hypotheses: adj.Result.Hypotheses, TimeToFirstHypothesis: time.Since(start) + replayed, ReplayedLLM: replayed,
		CitedIDs: adj.Cited, KnownIDs: known, Fallback: adj.Fallback}
	for _, u := range adj.Usage {
		inv.InputTokens += u.InputTokens
		inv.OutputTokens += u.OutputTokens
		inv.CostUSD += u.CostUSD
	}
	if len(inv.Hypotheses) > 0 {
		top := inv.Hypotheses[0]
		em := label.ExpectedMitigationFor(top.Class, top.Service)
		inv.Mitigation = &Mitigation{Action: em.Action, Target: em.Target}
	}
	return inv, nil
}

// DumpPrompt serializes alerts, changes, topology, error/warn logs, error
// traces and metric summaries, newest-first within each section, until the
// character budget is spent.
func DumpPrompt(ctx context.Context, b obs.Backend, fx *replay.Fixture, maxChars int) (string, map[string]bool, error) {
	known := map[string]bool{}
	var sb strings.Builder
	budget := func() bool { return sb.Len() < maxChars }
	line := func(format string, a ...any) {
		if budget() {
			fmt.Fprintf(&sb, format+"\n", a...)
		}
	}
	now := b.Now()
	line("NOW: %s", now.Format(time.RFC3339))
	al, err := b.Alerts(ctx, obs.AlertQuery{})
	if err != nil {
		return "", nil, err
	}
	line("\n## ALERTS")
	for _, a := range al.Alerts {
		known[a.ID] = true
		line("%s %s firing=%s %s", a.ID, a.Name, a.FiringAt.Format("15:04:05"), a.Summary)
	}
	ch, err := b.Changes(ctx, obs.ChangeQuery{})
	if err != nil {
		return "", nil, err
	}
	line("\n## CHANGES (newest first)")
	for _, c := range ch.Changes {
		known[c.ID] = true
		line("%s %s %s %s/%s: %s", c.ID, c.TS.Format("15:04:05"), c.Kind, c.Namespace, c.Name, strings.Join(c.Diff, "; "))
	}
	tp, err := b.Topology(ctx, obs.TopologyQuery{})
	if err != nil {
		return "", nil, err
	}
	line("\n## CALL GRAPH")
	for _, e := range tp.Edges {
		known[e.ID] = true
		line("%s %s -> %s", e.ID, e.From, e.To)
	}
	tr, err := b.Traces(ctx, obs.TraceQuery{ErrorsOnly: true, Limit: 60})
	if err != nil {
		return "", nil, err
	}
	line("\n## ERROR TRACES")
	for _, t := range tr.Traces {
		known[t.ID] = true
		var spans []string
		for _, s := range t.Spans {
			if s.Status == "error" {
				spans = append(spans, fmt.Sprintf("%s %s: %s", s.Service, s.Name, s.Message))
			}
		}
		line("%s %s %s", t.ID, t.Start.Format("15:04:05"), strings.Join(spans, " | "))
	}
	lg, err := b.Logs(ctx, obs.LogQuery{Severity: "warn", Limit: 3000})
	if err != nil {
		return "", nil, err
	}
	line("\n## WARN/ERROR LOGS (newest first)")
	for _, l := range lg.Lines {
		if !budget() {
			break
		}
		known[l.ID] = true
		body := l.Body
		if len(body) > 300 {
			body = body[:300]
		}
		line("%s %s %s %s", l.ID, l.TS.Format("15:04:05"), l.Service, body)
	}
	line("\n## METRICS (min / mean / max over the last 30m)")
	names := b.MetricNames()
	sort.Strings(names)
	for _, n := range names {
		mr, err := b.Metrics(ctx, obs.MetricQuery{Metric: n})
		if err != nil {
			return "", nil, err
		}
		for _, s := range mr.Series {
			if !budget() {
				break
			}
			lo, hi, sum := s.Points[0].V, s.Points[0].V, 0.0
			for _, p := range s.Points {
				lo, hi, sum = min(lo, p.V), max(hi, p.V), sum+p.V
			}
			known[s.ID] = true
			line("%s %s %v %.3g / %.3g / %.3g", s.ID, n, s.Labels, lo, sum/float64(len(s.Points)), hi)
		}
	}
	return sb.String(), known, nil
}
