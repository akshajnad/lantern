// Package chaos injects known faults into the Online Boutique testbed and
// reverts them. Every fault is reversible and idempotent to revert, and acts
// like an ordinary operator would (kubectl-style field managers and user
// agent) so the injection leaves no tool fingerprints (ADR-005).
package chaos

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/kube"
	"github.com/akshajnad/lantern/internal/chaos/label"
)

// Env is what faults act through.
type Env struct {
	Kube *kube.Client
	Gate *Gate
	Tox  *Toxiproxy
	Prom *Prom
	Log  func(format string, args ...any)
}

// NewEnv wires every client.
func NewEnv(ctx context.Context, log func(string, ...any)) (*Env, error) {
	k, err := kube.New()
	if err != nil {
		return nil, err
	}
	g, err := NewGate(ctx, k)
	if err != nil {
		return nil, err
	}
	return &Env{Kube: k, Gate: g, Tox: &Toxiproxy{c: k}, Prom: &Prom{c: k}, Log: log}, nil
}

// Variant fully specifies one injection. Given the same Variant, a fault
// does the same thing.
type Variant struct {
	Class  label.FaultClass `json:"class"`
	Target string           `json:"target"`
	Seed   int64            `json:"seed"`
	Params map[string]any   `json:"params"`
}

// Handle is what Revert needs. It is persisted to the active-state file so a
// crashed injector can still revert (chaos revert --all).
type Handle struct {
	IncidentID string           `json:"incident_id"`
	Class      label.FaultClass `json:"class"`
	Target     string           `json:"target"`
	Params     map[string]any   `json:"params"`
	Start      time.Time        `json:"start"`
	// Undo is fault-specific revert data (e.g. the original container spec).
	Undo json.RawMessage `json:"undo,omitempty"`
}

// Fault is one fault class.
type Fault interface {
	Class() label.FaultClass
	// Targets lists the services this fault can be applied to.
	Targets() []string
	// Plan picks parameters for a target, deterministically from rng.
	Plan(target string, rng *rand.Rand) map[string]any
	// Inject applies the fault. It must return a Handle that can undo
	// everything it did, even if it returns an error part-way.
	Inject(ctx context.Context, env *Env, v Variant) (Handle, error)
	// Revert undoes Inject. It must be idempotent.
	Revert(ctx context.Context, env *Env, h Handle) error
}

var registry = map[label.FaultClass]Fault{}

func register(f Fault) {
	if _, dup := registry[f.Class()]; dup {
		panic("duplicate fault " + f.Class())
	}
	registry[f.Class()] = f
}

// Get returns the fault for a class.
func Get(c label.FaultClass) (Fault, error) {
	f, ok := registry[c]
	if !ok {
		return nil, fmt.Errorf("no fault registered for class %q", c)
	}
	return f, nil
}

// Classes lists registered classes in the canonical order.
func Classes() []label.FaultClass {
	var out []label.FaultClass
	for _, c := range label.AllClasses {
		if _, ok := registry[c]; ok {
			out = append(out, c)
		}
	}
	return out
}

// PlanVariant draws a target and parameters for a class from a seed.
func PlanVariant(c label.FaultClass, seed int64) (Variant, error) {
	f, err := Get(c)
	if err != nil {
		return Variant{}, err
	}
	rng := rand.New(rand.NewPCG(uint64(seed), 0x6c616e7465726e)) // "lantern"
	ts := slices.Clone(f.Targets())
	sort.Strings(ts)
	t := ts[rng.IntN(len(ts))]
	return Variant{Class: c, Target: t, Seed: seed, Params: f.Plan(t, rng)}, nil
}

// PlanVariantFor plans a variant for a chosen target. Params depend on the
// target (bad_rollout breaks one of that service's own *_ADDR variables), so
// overriding Target after PlanVariant would inject the wrong thing.
func PlanVariantFor(c label.FaultClass, seed int64, target string) (Variant, error) {
	f, err := Get(c)
	if err != nil {
		return Variant{}, err
	}
	if !slices.Contains(f.Targets(), target) {
		ts := slices.Clone(f.Targets())
		sort.Strings(ts)
		return Variant{}, fmt.Errorf("%s can't target %q; one of %v", c, target, ts)
	}
	rng := rand.New(rand.NewPCG(uint64(seed), 0x6c616e7465726e))
	return Variant{Class: c, Target: target, Seed: seed, Params: f.Plan(target, rng)}, nil
}

func pick[T any](rng *rand.Rand, xs []T) T { return xs[rng.IntN(len(xs))] }

func param[T any](p map[string]any, key string) (T, error) {
	var zero T
	v, ok := p[key]
	if !ok {
		return zero, fmt.Errorf("missing param %q", key)
	}
	// Params may come back from JSON (float64 for numbers).
	if t, ok := v.(T); ok {
		return t, nil
	}
	b, _ := json.Marshal(v)
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return zero, fmt.Errorf("param %q: %w", key, err)
	}
	return out, nil
}
