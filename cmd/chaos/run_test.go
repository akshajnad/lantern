package main

import (
	"testing"

	"github.com/akshajnad/lantern/internal/chaos/label"
)

// Campaign 1's decoy decisions must replay exactly: the recorded labels say
// which incidents had a decoy, and frac must agree for every seed.
func TestFracReproducesCampaignOneDecoys(t *testing.T) {
	n := 0
	for _, split := range []string{"dev", "heldout"} {
		ls, err := label.ReadFile("../../labels/" + split + ".jsonl")
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range ls {
			if l.VariantSeed < 10000 || l.VariantSeed >= 10060 {
				continue
			}
			n++
			had := len(l.Noise) > 0
			if want := frac(l.VariantSeed, 2654435761) < 0.4; had != want {
				t.Errorf("seed %d: label has decoy=%v, frac says %v", l.VariantSeed, had, want)
			}
		}
	}
	if n < 58 {
		t.Fatalf("checked %d campaign-1 labels, want 58", n)
	}
}

func TestDecoyKnobsAreIndependent(t *testing.T) {
	var both, cfg, adj int
	for s := int64(20000); s < 21000; s++ {
		c, a := frac(s, 2246822519) < 0.5, frac(s, 3266489917) < 0.5
		if c {
			cfg++
		}
		if a {
			adj++
		}
		if c && a {
			both++
		}
	}
	if cfg < 400 || cfg > 600 || adj < 400 || adj > 600 || both < 150 || both > 350 {
		t.Fatalf("knobs not ~independent halves: config=%d adjacent=%d both=%d of 1000", cfg, adj, both)
	}
}
