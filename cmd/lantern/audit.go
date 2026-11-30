package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/replay"
	"github.com/akshajnad/lantern/internal/signals"
)

// Host-contention audit (ADR-026). A probe *timeout* on a pod that is neither
// the fault's target nor its decoy, while the fault is active, means the
// laptop starved the kind VM (another heavy process, low-battery throttling,
// sleep): the fixture may hold symptoms the injected fault didn't cause.
// The rule was fixed before it was run on any incident and applies to every
// incident in both campaigns alike.

// faultTouches are components a fault class legitimately disturbs.
var faultTouches = map[label.FaultClass][]string{
	label.DNSFailure: {"coredns"},
	label.TLSExpired: {"faultgate"},
	label.RateLimit:  {"faultgate"},
	label.DepLatency: {"toxiproxy"},
}

// contention returns the events that flag l's fixture.
func contention(l label.Label, evs []replay.Event) []replay.Event {
	if l.End.IsZero() {
		return nil
	}
	exempt := map[string]bool{l.TargetService: true}
	for _, n := range l.Noise {
		exempt[strings.TrimPrefix(n.Target, "deployment/")] = true
	}
	for _, c := range faultTouches[l.FaultClass] {
		exempt[c] = true
	}
	var out []replay.Event
	for _, e := range evs {
		if e.Reason != "Unhealthy" || e.TS.Before(l.Start) || e.TS.After(l.End) {
			continue
		}
		msg := strings.ToLower(e.Message)
		if !strings.Contains(msg, "timeout") && !strings.Contains(msg, "deadline exceeded") {
			continue
		}
		svc := signals.PodService(e.Name)
		if exempt[svc] || (l.TargetService == "frontend-edge" && svc == "frontend") {
			continue
		}
		out = append(out, e)
	}
	return out
}

// fixturesAudit prints every incident the contention rule flags.
func fixturesAudit(args []string) error {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	root := fs.String("fixtures", "fixtures/v1", "fixture root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var flagged, n int
	for _, split := range []string{"dev", "heldout"} {
		ls, err := label.ReadFile(filepath.Join("labels", split+".jsonl"))
		if err != nil {
			return err
		}
		for _, l := range ls {
			if l.Impact != label.ImpactVerified {
				continue
			}
			fx, err := replay.Load(filepath.Join(*root, l.IncidentID))
			if err != nil {
				return fmt.Errorf("%s: %w", l.IncidentID, err)
			}
			n++
			if evs := contention(l, fx.Events); len(evs) > 0 {
				flagged++
				fmt.Printf("FLAG %s seed=%d %s/%s (%s): %d probe timeouts on unrelated pods, e.g. %s %s\n",
					l.IncidentID, l.VariantSeed, l.TargetService, l.FaultClass, split, len(evs), evs[0].Name, evs[0].TS.Format("15:04:05"))
			}
		}
	}
	fmt.Printf("audited %d incidents, flagged %d\n", n, flagged)
	return nil
}
