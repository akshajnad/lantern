package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"lantern/internal/chaos"
	"lantern/internal/chaos/label"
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
	fs.BoolVar(&o.Decoy, "decoy", o.Decoy, "add a benign rollout of an unrelated service first")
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
	if err != nil {
		return err
	}
	if *target != "" {
		v.Target = *target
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
