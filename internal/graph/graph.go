// Package graph is Lantern's investigation pipeline as an ADK Go workflow
// (ADR-001):
//
//	START -> intake -> topology -+-> sig_logs ----+-> join -> rank -> mitigate
//	                             +-> sig_metrics -+
//	                             +-> sig_traces --+
//	                             +-> sig_changes -+
//
// Signal nodes are deterministic (ADR-002); only `rank` may call an LLM.
// `mitigate` applies the autonomy gate; at L2 it raises an ADK
// human-in-the-loop interrupt and resumes with the approver's answer.
package graph

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/llm"
	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/rank"
	"github.com/akshajnad/lantern/internal/signals"
)

// Autonomy levels.
type Autonomy int

const (
	L0Observe Autonomy = iota
	L1Suggest
	L2Approve
	L3Auto
)

// Config configures one investigation.
type Config struct {
	Backend  obs.Backend
	Ranker   *llm.Client // nil = rules only (baseline b)
	Autonomy Autonomy
	// Approve answers L2 approval requests (nil = deny).
	Approve func(m Mitigation) bool
	// Ablations.
	NoTopology       bool // drop topology-derived evidence from the prompt
	NoCitationPolicy bool
	// Budget for the whole investigation.
	Timeout time.Duration
	// LLMBudget caps the ranker's adjudication (default 2m, and always at
	// least 20s inside Timeout so mitigation still runs).
	LLMBudget time.Duration
	// Recall returns similar past incidents for the ranker's prompt (the
	// Historian; nil = off). It must exclude the incident being investigated.
	Recall func(signals.Facts) []rank.Precedent
	// Forecaster adds the TimesFM forecast-residual signal (nil = off).
	Forecaster signals.Forecaster
}

// Mitigation is a proposed action with a dry-run rendering.
type Mitigation struct {
	Action label.Action `json:"action"`
	Target string       `json:"target"`
	DryRun string       `json:"dry_run"`
	Status string       `json:"status"` // observed | suggested | approved | denied | executed | refused
	Reason string       `json:"reason,omitempty"`
}

// Step is one node's timing.
type Step struct {
	Node  string        `json:"node"`
	Start time.Time     `json:"start"`
	Took  time.Duration `json:"took_ns"`
}

// Result is the investigation output.
type Result struct {
	Pages        int                `json:"pages"`  // raw alert instances
	Groups       int                `json:"groups"` // after grouping
	Topology     obs.Topology       `json:"topology"`
	Facts        signals.Facts      `json:"facts"`
	Rank         rank.Result        `json:"rank"`
	Adjudication *rank.Adjudication `json:"adjudication,omitempty"`
	Precedents   []rank.Precedent   `json:"precedents,omitempty"`
	Mitigation   *Mitigation        `json:"mitigation,omitempty"`
	FirstHypAt   time.Duration      `json:"first_hypothesis_after_ns"`
	Steps        []Step             `json:"steps"`
}

type run struct {
	cfg   Config
	start time.Time
	mu    sync.Mutex
	res   Result
}

func (r *run) step(name string, t0 time.Time) {
	r.mu.Lock()
	r.res.Steps = append(r.res.Steps, Step{Node: name, Start: t0, Took: time.Since(t0)})
	r.mu.Unlock()
}

// Investigate runs the graph to completion (resolving any L2 interrupt with
// cfg.Approve) and returns the result.
func Investigate(ctx context.Context, cfg Config) (Result, error) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 3 * time.Minute
	}
	if cfg.LLMBudget <= 0 {
		cfg.LLMBudget = 2 * time.Minute
	}
	cfg.LLMBudget = min(cfg.LLMBudget, cfg.Timeout-20*time.Second)
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	r := &run{cfg: cfg, start: time.Now()}
	root, err := r.build()
	if err != nil {
		return Result{}, err
	}
	rn, err := runner.New(runner.Config{AppName: "lantern", Agent: root, SessionService: session.InMemoryService(), AutoCreateSession: true})
	if err != nil {
		return Result{}, err
	}
	const user, sid = "lantern", "investigation"
	msg := genai.NewContentFromText("investigate", genai.RoleUser)
	for turn := 0; turn < 3; turn++ {
		interrupt := ""
		for ev, err := range rn.Run(ctx, user, sid, msg, agent.RunConfig{}) {
			if err != nil {
				return r.res, err
			}
			if ev.RequestedInput != nil {
				interrupt = ev.RequestedInput.InterruptID
			}
		}
		if interrupt == "" {
			break
		}
		// L2: ask the approver, then resume the graph with the answer.
		answer := "denied"
		if m := r.res.Mitigation; m != nil && cfg.Approve != nil && cfg.Approve(*m) {
			answer = "approved"
		}
		msg = genai.NewContentFromFunctionResponse(workflow.WorkflowInputFunctionCallName, map[string]any{"response": answer}, genai.RoleUser)
		msg.Parts[0].FunctionResponse.ID = interrupt
	}
	if ctx.Err() != nil {
		return r.res, fmt.Errorf("investigation budget exceeded: %w", ctx.Err())
	}
	return r.res, nil
}

type topoOut struct {
	Services []string
}

func (r *run) build() (agent.Agent, error) {
	b := r.cfg.Backend
	intake := workflow.NewFunctionNode("intake", func(ctx agent.Context, _ any) (time.Time, error) {
		t0 := time.Now()
		defer r.step("intake", t0)
		now := b.Now()
		a, err := b.Alerts(ctx, obs.AlertQuery{TimeRange: obs.TimeRange{Start: now.Add(-signals.BaselineStart)}})
		if err != nil {
			return now, err
		}
		groups := map[string]bool{}
		for _, al := range a.Alerts {
			if al.Resolved == nil {
				groups[al.Service] = true // group by the service paging
			}
		}
		r.mu.Lock()
		r.res.Pages, r.res.Groups = len(a.Alerts), len(groups)
		r.mu.Unlock()
		return now, nil
	}, workflow.NodeConfig{})

	topology := workflow.NewFunctionNode("topology", func(ctx agent.Context, now time.Time) (topoOut, error) {
		t0 := time.Now()
		defer r.step("topology", t0)
		t, err := b.Topology(ctx, obs.TopologyQuery{})
		if err != nil {
			return topoOut{}, err
		}
		var svcs []string
		for _, n := range t.Nodes {
			if n.Kind != "client" {
				svcs = append(svcs, n.Name)
			}
		}
		sort.Strings(svcs)
		r.mu.Lock()
		r.res.Topology = t
		r.mu.Unlock()
		return topoOut{Services: svcs}, nil
	}, workflow.NodeConfig{})

	sig := func(name string, ex func(context.Context, obs.Backend, time.Time) ([]signals.Fact, error)) *workflow.FunctionNode {
		return workflow.NewFunctionNode(name, func(ctx agent.Context, _ topoOut) ([]signals.Fact, error) {
			t0 := time.Now()
			defer r.step(name, t0)
			return ex(ctx, b, b.Now())
		}, workflow.NodeConfig{})
	}
	sLogs, sMetrics := sig("sig_logs", signals.Logs), sig("sig_metrics", signals.Metrics)
	sTraces, sChanges := sig("sig_traces", signals.Traces), sig("sig_changes", signals.Changes)
	sAlerts := sig("sig_alerts", signals.Alerts)
	sigNodes := []workflow.Node{sAlerts, sLogs, sMetrics, sTraces, sChanges}
	if r.cfg.Forecaster != nil {
		sigNodes = append(sigNodes, sig("sig_forecast", signals.ForecastBreaks(r.cfg.Forecaster)))
	}
	join := workflow.NewJoinNode("join")

	rk := workflow.NewFunctionNode("rank", func(ctx agent.Context, in map[string]any) (string, error) {
		t0 := time.Now()
		defer r.step("rank", t0)
		fs := signals.Facts{Now: b.Now()}
		for _, k := range []string{"sig_alerts", "sig_logs", "sig_metrics", "sig_traces", "sig_changes", "sig_forecast"} {
			if v, ok := in[k].([]signals.Fact); ok {
				fs.Facts = append(fs.Facts, v...)
			}
		}
		signals.SortFacts(fs.Facts)
		if r.cfg.NoTopology {
			// Ablation: no knowledge of who calls whom.
			for i := range fs.Facts {
				fs.Facts[i].Target = ""
			}
		}
		var svcs []string
		for _, n := range r.res.Topology.Nodes {
			if n.Kind != "client" {
				svcs = append(svcs, n.Name)
			}
		}
		res := rank.Rules(fs, svcs)
		r.mu.Lock()
		r.res.Facts, r.res.Rank = fs, res
		r.res.FirstHypAt = time.Since(r.start) // rules hypotheses exist from here on
		r.mu.Unlock()
		if r.cfg.Ranker != nil {
			// The LLM gets its own deadline inside the graph's, so a slow or
			// overloaded model degrades to the rules ranking instead of
			// failing the whole investigation.
			opts := rank.AdjudicateOptions{RequireCitations: !r.cfg.NoCitationPolicy}
			if r.cfg.Recall != nil {
				opts.Precedents = r.cfg.Recall(fs)
			}
			actx, acancel := context.WithTimeout(ctx, r.cfg.LLMBudget)
			adj := rank.Adjudicate(actx, r.cfg.Ranker, fs, res, svcs, opts)
			acancel()
			r.mu.Lock()
			r.res.Adjudication, r.res.Rank, r.res.Precedents = &adj, adj.Result, opts.Precedents
			r.mu.Unlock()
		}
		return "ranked", nil
	}, workflow.NodeConfig{})

	mitigate := workflow.NewEmittingFunctionNode("mitigate", func(ctx agent.Context, _ any, emit func(*session.Event) error) (string, error) {
		t0 := time.Now()
		defer r.step("mitigate", t0)
		m := r.propose()
		if m == nil {
			return "no hypothesis", nil
		}
		r.mu.Lock()
		r.res.Mitigation = m
		r.mu.Unlock()
		switch r.cfg.Autonomy {
		case L0Observe:
			m.Status = "observed"
		case L1Suggest:
			m.Status = "suggested"
		case L2Approve:
			resp, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{
				InterruptID: "approve-mitigation",
				Message:     fmt.Sprintf("Approve %s %s?\n%s", m.Action, m.Target, m.DryRun),
			})
			if err != nil {
				return "", err // ErrNodeInterrupted: the graph pauses for approval
			}
			if fmt.Sprint(resp) == "approved" {
				m.Status = "approved"
			} else {
				m.Status = "denied"
			}
		case L3Auto:
			if ok, why := r.autoExecutable(m); ok {
				m.Status = "executed"
			} else {
				m.Status, m.Reason = "refused", why
			}
		}
		return m.Status, nil
	}, workflow.NodeConfig{RerunOnResume: new(true)})

	eb := workflow.NewEdgeBuilder()
	eb.Add(workflow.Start, intake)
	eb.Add(intake, topology)
	eb.AddFanOut(topology, sigNodes...)
	eb.AddFanIn(join, sigNodes...)
	eb.Add(join, rk)
	eb.Add(rk, mitigate)
	return workflowagent.New(workflowagent.Config{Name: "lantern_investigation", Description: "root-cause investigation", Edges: eb.Build()})
}

// propose maps the top hypothesis to its runbook action, with a dry run.
func (r *run) propose() *Mitigation {
	if len(r.res.Rank.Hypotheses) == 0 {
		return nil
	}
	top := r.res.Rank.Hypotheses[0]
	em := label.ExpectedMitigationFor(top.Class, top.Service)
	m := &Mitigation{Action: em.Action, Target: em.Target}
	switch em.Action {
	case label.ActRollback:
		m.DryRun = fmt.Sprintf("kubectl -n boutique rollout undo %s --dry-run=server", em.Target)
	case label.ActRevertDNS:
		m.DryRun = "kubectl -n kube-system apply -f coredns-last-known-good.yaml --dry-run=server"
	case label.ActRotateCert:
		m.DryRun = "kubectl -n boutique create secret tls edge-tls --cert=... --key=... --dry-run=server -o yaml | kubectl apply -f -"
	case label.ActRaiseQuota:
		m.DryRun = "# request a quota increase for " + em.Target + " (no automated action)"
	default:
		m.DryRun = "# page the owning team for " + em.Target
	}
	return m
}

// autoExecutable is the L3 whitelist: only a rollback (reversible), only
// with high confidence, and only of a deployment that changed shortly
// before the first page.
func (r *run) autoExecutable(m *Mitigation) (bool, string) {
	if m.Action != label.ActRollback {
		return false, "only rollbacks are auto-executable"
	}
	top := r.res.Rank.Hypotheses[0]
	if top.Confidence < 0.6 {
		return false, fmt.Sprintf("confidence %.2f below 0.60", top.Confidence)
	}
	svc := m.Target[len("deployment/"):]
	for _, f := range r.res.Facts.Facts {
		if f.Service == svc && (f.Signal == signals.SigChangeImage || f.Signal == signals.SigChangeEnv ||
			f.Signal == signals.SigChangeMemoryLimit || f.Signal == signals.SigChangeCPULimit) {
			lead := r.res.Rank.FirstSymptom.Sub(f.At)
			if lead >= -time.Minute && lead <= 15*time.Minute {
				return true, ""
			}
		}
	}
	return false, "no change to " + svc + " within 15m before the page; nothing to roll back to"
}
