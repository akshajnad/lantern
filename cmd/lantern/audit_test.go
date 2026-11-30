package main

import (
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/replay"
)

func TestContentionRule(t *testing.T) {
	t0 := time.Date(2026, 11, 29, 21, 36, 0, 0, time.UTC)
	l := label.Label{FaultClass: label.DNSFailure, TargetService: "recommendationservice", Start: t0, End: t0.Add(4 * time.Minute),
		Noise: []label.Noise{{Kind: "decoy_rollout", Target: "deployment/adservice"}}}
	ev := func(name, msg string, at time.Duration) replay.Event {
		return replay.Event{Reason: "Unhealthy", Name: name, Message: msg, TS: t0.Add(at)}
	}
	evs := []replay.Event{
		ev("recommendationservice-85fd5ccb89-pn2wh", "Liveness probe failed: timeout", time.Minute),               // target: exempt
		ev("adservice-56b74b9f59-6m7fc", "Readiness probe failed: timeout", time.Minute),                          // decoy: exempt
		ev("coredns-559f6c778d-zhwn6", "Readiness probe failed: context deadline exceeded", time.Minute),          // dns touches coredns
		ev("cartservice-86c46b6466-vblv2", "Readiness probe failed: connection refused", time.Minute),             // not a timeout
		ev("currencyservice-64d869b58c-qzjdn", "Liveness probe failed: timeout", 10*time.Minute),                  // after the fault
		{Reason: "BackOff", Name: "paymentservice-844b5fc7bb-zglj5", Message: "timeout", TS: t0.Add(time.Minute)}, // not a probe
	}
	if got := contention(l, evs); len(got) != 0 {
		t.Fatalf("nothing should flag: %+v", got)
	}
	evs = append(evs, ev("currencyservice-64d869b58c-qzjdn", "Liveness probe failed: timeout: health rpc did not complete within 1s", 2*time.Minute))
	if got := contention(l, evs); len(got) != 1 || got[0].Name != "currencyservice-64d869b58c-qzjdn" {
		t.Fatalf("an unrelated probe timeout in the window must flag: %+v", got)
	}
}
