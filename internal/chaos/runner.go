package chaos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"lantern/internal/chaos/kube"
	"lantern/internal/chaos/label"
)

// ---- active state (crash-safe revert) --------------------------------------

// State is everything currently injected. It is written before and after
// every mutation so `chaos revert --all` can clean up after a crash.
type State struct {
	Faults []Handle     `json:"faults"`
	Decoys []deployUndo `json:"decoys"`
}

// StatePath is where the active state lives.
var StatePath = filepath.Join(".chaos", "active.json")

func loadState() (State, error) {
	var s State
	b, err := os.ReadFile(StatePath)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

func saveState(s State) error {
	if err := os.MkdirAll(filepath.Dir(StatePath), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := StatePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, StatePath)
}

// RevertAll reverts everything in the active state, decoys included.
func RevertAll(ctx context.Context, env *Env) error {
	s, err := loadState()
	if err != nil {
		return err
	}
	var errs []error
	for _, h := range s.Faults {
		f, err := Get(h.Class)
		if err == nil {
			err = f.Revert(ctx, env, h)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("revert %s/%s: %w", h.Class, h.Target, err))
			continue
		}
		env.Log("reverted %s on %s", h.Class, h.Target)
	}
	for _, d := range s.Decoys {
		if err := UndoDecoy(ctx, env, d); err != nil {
			errs = append(errs, fmt.Errorf("undo decoy %s: %w", d.Deployment, err))
			continue
		}
		env.Log("undid decoy rollout of %s", d.Deployment)
	}
	// Belt and braces: every proxy rule back to passthrough.
	if err := env.Gate.ClearAll(ctx); err != nil {
		errs = append(errs, err)
	}
	if err := env.Tox.RemoveLatency(ctx, "redis-cart"); err != nil {
		errs = append(errs, err)
	}
	if len(errs) == 0 {
		return saveState(State{})
	}
	return errors.Join(errs...)
}

// ---- steady state ----------------------------------------------------------

// SteadyReport describes why the testbed is or isn't steady.
type SteadyReport struct {
	Steady      bool     `json:"steady"`
	Unavailable []string `json:"unavailable,omitempty"`
	Alerts      []string `json:"alerts,omitempty"`
}

// CheckSteady reports whether every app Deployment is fully available and no
// app alert is pending or firing.
func CheckSteady(ctx context.Context, env *Env) (SteadyReport, error) {
	var r SteadyReport
	ds, err := env.Kube.K8s.AppsV1().Deployments(kube.AppNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return r, err
	}
	for _, d := range ds.Items {
		want := int32(1)
		if d.Spec.Replicas != nil {
			want = *d.Spec.Replicas
		}
		if d.Status.AvailableReplicas < want || d.Status.UpdatedReplicas < want || d.Status.Replicas != want {
			r.Unavailable = append(r.Unavailable, d.Name)
		}
	}
	as, err := env.Prom.Alerts(ctx)
	if err != nil {
		return r, err
	}
	for _, a := range as {
		r.Alerts = append(r.Alerts, fmt.Sprintf("%s{service=%s} %s", a.Name, a.Service, a.State))
	}
	r.Steady = len(r.Unavailable) == 0 && len(r.Alerts) == 0
	return r, nil
}

// WaitSteady waits until the testbed has been steady for `quiet`.
func WaitSteady(ctx context.Context, env *Env, quiet, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var since time.Time
	var last SteadyReport
	for time.Now().Before(deadline) {
		r, err := CheckSteady(ctx, env)
		if err == nil && r.Steady {
			if since.IsZero() {
				since = time.Now()
			}
			if time.Since(since) >= quiet {
				return nil
			}
		} else {
			since, last = time.Time{}, r
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
		}
	}
	return fmt.Errorf("not steady after %s: unavailable=%v alerts=%v", timeout, last.Unavailable, last.Alerts)
}

// ---- one incident ----------------------------------------------------------

// RunOptions tunes one incident.
type RunOptions struct {
	Quiet          time.Duration // steady time required before injecting
	VerifyTimeout  time.Duration // how long to wait for an alert to fire
	Hold           time.Duration // fault stays on this long after the first alert
	RecoverTimeout time.Duration
	Decoy          bool // add a benign rollout of an unrelated service first
	LabelsDir      string
}

// DefaultRunOptions are tuned for ~9-10 minute incidents.
func DefaultRunOptions() RunOptions {
	return RunOptions{Quiet: 2 * time.Minute, VerifyTimeout: 5 * time.Minute, Hold: 3 * time.Minute,
		RecoverTimeout: 8 * time.Minute, LabelsDir: "labels"}
}

// Run injects one fault, proves impact, reverts, waits for recovery, and
// appends the ground-truth label. Revert runs even if ctx is cancelled.
func Run(ctx context.Context, env *Env, v Variant, opt RunOptions) (label.Label, error) {
	f, err := Get(v.Class)
	if err != nil {
		return label.Label{}, err
	}
	l := label.Label{
		SchemaVersion: label.SchemaVersion, IncidentID: label.NewIncidentID(),
		FaultClass: v.Class, TargetService: v.Target, Params: v.Params,
		ExpectedMitigation: label.ExpectedMitigationFor(v.Class, v.Target),
		VariantSeed:        v.Seed, Split: label.SplitFor(v.Seed), Impact: label.ImpactPending,
	}
	if s, err := loadState(); err != nil {
		return l, err
	} else if len(s.Faults)+len(s.Decoys) > 0 {
		return l, fmt.Errorf("active state %s is not empty; run `chaos revert --all` first", StatePath)
	}

	env.Log("[%s] waiting for steady state (%s quiet)", l.IncidentID, opt.Quiet)
	if err := WaitSteady(ctx, env, opt.Quiet, 10*time.Minute); err != nil {
		return l, err
	}

	state := State{}
	// Revert with a context that survives Ctrl-C.
	cleanup := func() error {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
		defer cancel()
		return RevertAll(rctx, env)
	}

	if opt.Decoy {
		rng := rand.New(rand.NewPCG(uint64(v.Seed), 0xdec0))
		cands := slices.DeleteFunc(slices.Clone(DecoyTargets), func(s string) bool { return s == v.Target })
		d := pick(rng, cands)
		env.Log("[%s] decoy rollout of %s", l.IncidentID, d)
		u, err := DecoyRollout(ctx, env, d)
		state.Decoys = append(state.Decoys, u)
		if serr := saveState(state); serr != nil {
			return l, serr
		}
		if err != nil {
			return l, errors.Join(err, cleanup())
		}
		l.Noise = append(l.Noise, label.Noise{Kind: "decoy_rollout", Target: "deployment/" + d, At: time.Now().UTC()})
		// Let the decoy settle so it precedes the fault like a real deploy would.
		if err := sleep(ctx, 45*time.Second); err != nil {
			return l, errors.Join(err, cleanup())
		}
	}

	env.Log("[%s] inject %s on %s %v", l.IncidentID, v.Class, v.Target, v.Params)
	l.Start = time.Now().UTC()
	h, injErr := f.Inject(ctx, env, v)
	h.IncidentID, h.Start = l.IncidentID, l.Start
	state.Faults = append(state.Faults, h)
	if err := saveState(state); err != nil {
		return l, errors.Join(err, cleanup())
	}
	if injErr != nil {
		return l, errors.Join(fmt.Errorf("inject: %w", injErr), cleanup())
	}
	l.Params = h.Params

	first, err := waitFirstAlert(ctx, env, l.Start, opt.VerifyTimeout)
	switch {
	case err != nil:
		return l, errors.Join(err, cleanup())
	case first == nil:
		env.Log("[%s] NO alert within %s: marking no_impact", l.IncidentID, opt.VerifyTimeout)
		l.Impact = label.ImpactNone
	default:
		t := first.UTC()
		l.FirstAlert, l.Impact = &t, label.ImpactVerified
		env.Log("[%s] first alert after %s; holding %s", l.IncidentID, t.Sub(l.Start).Round(time.Second), opt.Hold)
		if err := sleep(ctx, opt.Hold); err != nil {
			return l, errors.Join(err, cleanup())
		}
	}

	env.Log("[%s] revert", l.IncidentID)
	if err := cleanup(); err != nil {
		return l, fmt.Errorf("revert: %w", err)
	}
	l.End = time.Now().UTC()

	env.Log("[%s] waiting for recovery", l.IncidentID)
	if err := WaitSteady(ctx, env, 30*time.Second, opt.RecoverTimeout); err != nil {
		env.Log("[%s] WARNING: slow recovery: %v", l.IncidentID, err)
	}

	if err := os.MkdirAll(opt.LabelsDir, 0o755); err != nil {
		return l, err
	}
	return l, label.AppendFile(filepath.Join(opt.LabelsDir, string(l.Split)+".jsonl"), l)
}

// waitFirstAlert returns when the first app alert that became active after
// `since` is firing, or nil if none fires within timeout.
func waitFirstAlert(ctx context.Context, env *Env, since time.Time, timeout time.Duration) (*time.Time, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		as, err := env.Prom.Alerts(ctx)
		if err == nil {
			for _, a := range Firing(as) {
				if !a.ActiveAt.Before(since.Add(-30 * time.Second)) {
					now := time.Now()
					return &now, nil
				}
			}
		}
		if err := sleep(ctx, 10*time.Second); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
