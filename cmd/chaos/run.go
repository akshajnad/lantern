package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/akshajnad/lantern/internal/chaos"
	"github.com/akshajnad/lantern/internal/chaos/label"
)

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%s "+format+"\n", append([]any{time.Now().Format("15:04:05")}, args...)...)
}

func env(ctx context.Context) (*chaos.Env, error) { return chaos.NewEnv(ctx, logf) }

func runDoctor(ctx context.Context, _ []string) error {
	e, err := env(ctx)
	if err != nil {
		return err
	}
	r, err := chaos.CheckSteady(ctx, e)
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(r, "", "  ")
	fmt.Println(string(b))
	if !r.Steady {
		return fmt.Errorf("testbed not steady")
	}
	return nil
}

func runRevert(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("revert", flag.ContinueOnError)
	all := fs.Bool("all", false, "revert everything in the active state")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*all {
		return fmt.Errorf("only --all is supported")
	}
	e, err := env(ctx)
	if err != nil {
		return err
	}
	return chaos.RevertAll(context.WithoutCancel(ctx), e)
}

func runOpts(fs *flag.FlagSet) *chaos.RunOptions {
	o := chaos.DefaultRunOptions()
	fs.DurationVar(&o.Quiet, "quiet", o.Quiet, "steady time required before injecting")
	fs.DurationVar(&o.VerifyTimeout, "verify-timeout", o.VerifyTimeout, "max wait for an alert")
	fs.DurationVar(&o.Hold, "hold", o.Hold, "how long the fault stays after the first alert")
	fs.DurationVar(&o.RecoverTimeout, "recover-timeout", o.RecoverTimeout, "max wait for recovery")
	fs.BoolVar(&o.Decoy, "decoy", o.Decoy, "add a benign rollout of another service first")
	fs.BoolVar(&o.DecoyConfig, "decoy-config", o.DecoyConfig, "the decoy also changes config (LOG_LEVEL=debug)")
	fs.BoolVar(&o.DecoyAdjacent, "decoy-adjacent", o.DecoyAdjacent, "the decoy rolls a direct caller/callee of the target")
	fs.DurationVar(&o.DecoySettle, "decoy-settle", o.DecoySettle, "max wait for alerts a decoy's rollout causes to clear before injecting")
	fs.StringVar(&o.LabelsDir, "labels", o.LabelsDir, "directory for <split>.jsonl label files")
	fs.StringVar(&o.FixturesDir, "fixtures", o.FixturesDir, "record a replay fixture per verified incident into this directory")
	return &o
}

// chaos inject <class> [--seed N] [--target svc]
func runInject(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: chaos inject <class> [flags]; classes: %v", chaos.Classes())
	}
	class := label.FaultClass(args[0])
	fs := flag.NewFlagSet("inject", flag.ContinueOnError)
	seed := fs.Int64("seed", time.Now().UnixNano()%1_000_000, "variant seed")
	target := fs.String("target", "", "override the planned target service")
	o := runOpts(fs)
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	v, err := chaos.PlanVariant(class, *seed)
	if *target != "" {
		v, err = chaos.PlanVariantFor(class, *seed, *target)
	}
	if err != nil {
		return err
	}
	e, err := env(ctx)
	if err != nil {
		return err
	}
	l, err := chaos.Run(ctx, e, v, *o)
	b, _ := json.Marshal(l)
	fmt.Println(string(b))
	return err
}

// chaos smoke: one incident per class with short timings; labels go to
// labels/smoke/ so they never mix with the dataset.
func runSmoke(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("smoke", flag.ContinueOnError)
	only := fs.String("only", "", "run a single class")
	o := runOpts(fs)
	o.Quiet, o.Hold, o.LabelsDir = 60*time.Second, 60*time.Second, "labels/smoke"
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := env(ctx)
	if err != nil {
		return err
	}
	type result struct {
		class   label.FaultClass
		target  string
		impact  label.Impact
		ttAlert string
		err     error
	}
	var results []result
	for i, c := range chaos.Classes() {
		if *only != "" && string(c) != *only {
			continue
		}
		v, err := chaos.PlanVariant(c, int64(1000+i))
		if err != nil {
			return err
		}
		l, err := chaos.Run(ctx, e, v, *o)
		if err != nil {
			logf("smoke %s FAILED: %v", c, err)
		}
		r := result{class: c, target: v.Target, impact: l.Impact, err: err}
		if l.FirstAlert != nil {
			r.ttAlert = l.FirstAlert.Sub(l.Start).Round(time.Second).String()
		}
		results = append(results, r)
		if ctx.Err() != nil {
			break
		}
	}
	fmt.Printf("\n%-14s %-24s %-10s %-10s %s\n", "CLASS", "TARGET", "IMPACT", "TTALERT", "ERROR")
	failed := 0
	for _, r := range results {
		es := ""
		if r.err != nil {
			es, failed = r.err.Error(), failed+1
		} else if r.impact != label.ImpactVerified {
			failed++
		}
		fmt.Printf("%-14s %-24s %-10s %-10s %s\n", r.class, r.target, r.impact, r.ttAlert, es)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d classes failed or had no impact", failed, len(results))
	}
	return nil
}

// chaos gate: print faultgate listener state (debugging aid).
func runGate(ctx context.Context, _ []string) error {
	e, err := env(ctx)
	if err != nil {
		return err
	}
	st, err := e.Gate.State(ctx)
	if err != nil {
		return err
	}
	for _, l := range st {
		cert := ""
		if l.Cert != nil {
			cert = fmt.Sprintf(" cert_expired=%v not_after=%s", l.Cert.Expired, l.Cert.NotAfter.Format(time.RFC3339))
		}
		fmt.Printf("%-24s reqs=%-6d rejected=%-5d live=%-3d rule=%+v%s\n", l.Name, l.Requests, l.Rejected, l.LiveConns, l.Rule, cert)
	}
	return nil
}

// frac maps a seed to [0,1) deterministically; each knob uses its own
// multiplier so the knobs are independent.
func frac(seed int64, mul uint64) float64 { return float64(uint64(seed)*mul%1000) / 1000 }

// chaos campaign: record N labelled incidents, round-robin over classes with
// deterministic seeds. Resumable: seeds already labelled are skipped.
func runCampaign(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("campaign", flag.ContinueOnError)
	count := fs.Int("count", 60, "number of incidents (seeds base..base+count-1)")
	base := fs.Int64("seed-base", 10000, "first variant seed")
	decoyRate := fs.Float64("decoy-rate", 0.4, "fraction of incidents preceded by a decoy rollout")
	decoyConfigRate := fs.Float64("decoy-config-rate", 0, "fraction of decoys that also change config (LOG_LEVEL=debug)")
	decoyAdjacentRate := fs.Float64("decoy-adjacent-rate", 0, "fraction of decoys on a direct caller/callee of the target")
	o := runOpts(fs)
	o.FixturesDir = "fixtures/v1"
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := env(ctx)
	if err != nil {
		return err
	}
	done := map[int64]bool{}
	for _, split := range []label.Split{label.Dev, label.HeldOut} {
		ls, err := label.ReadFile(o.LabelsDir + "/" + string(split) + ".jsonl")
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, l := range ls {
			done[l.VariantSeed] = true
		}
	}
	classes := chaos.Classes()
	failStreak, ok, skipped, failed := 0, 0, 0, 0
	started := time.Now()
	for k := range *count {
		seed := *base + int64(k)
		if done[seed] {
			skipped++
			continue
		}
		if ctx.Err() != nil {
			break
		}
		v, err := chaos.PlanVariant(classes[k%len(classes)], seed)
		if err != nil {
			return err
		}
		opt := *o
		opt.Decoy = frac(seed, 2654435761) < *decoyRate
		opt.DecoyConfig = opt.Decoy && frac(seed, 2246822519) < *decoyConfigRate
		opt.DecoyAdjacent = opt.Decoy && frac(seed, 3266489917) < *decoyAdjacentRate
		logf("campaign %d/%d seed=%d %s on %s decoy=%v config=%v adjacent=%v (elapsed %s)", k+1, *count, seed, v.Class, v.Target,
			opt.Decoy, opt.DecoyConfig, opt.DecoyAdjacent, time.Since(started).Round(time.Minute))
		l, err := chaos.Run(ctx, e, v, opt)
		if err != nil {
			failed++
			failStreak++
			logf("campaign seed=%d FAILED: %v", seed, err)
			if rerr := chaos.RevertAll(context.WithoutCancel(ctx), e); rerr != nil {
				return fmt.Errorf("revert after failure: %w (original: %v)", rerr, err)
			}
			if failStreak >= 3 {
				return fmt.Errorf("3 consecutive failures; stopping (last: %w)", err)
			}
			continue
		}
		failStreak = 0
		ok++
		logf("campaign seed=%d -> %s impact=%s split=%s", seed, l.IncidentID, l.Impact, l.Split)
	}
	logf("campaign finished: %d recorded, %d skipped (already done), %d failed in %s", ok, skipped, failed, time.Since(started).Round(time.Minute))
	return nil
}
