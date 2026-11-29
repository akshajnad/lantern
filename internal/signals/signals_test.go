package signals

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
)

type ciCase struct {
	fx *replay.Fixture
	l  label.Label
}

func ciCases(t *testing.T) []ciCase {
	t.Helper()
	ls, err := label.ReadFile("../../labels/ci.jsonl")
	if err != nil {
		t.Skip("no CI labels")
	}
	var out []ciCase
	for _, l := range ls {
		fx, err := replay.Load(filepath.Join("../../fixtures/ci", l.IncidentID))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, ciCase{fx, l})
	}
	return out
}

func TestDumpFacts(t *testing.T) {
	if os.Getenv("DUMP") == "" {
		t.Skip("set DUMP=1")
	}
	for _, c := range ciCases(t) {
		b := replaybackend.New(c.fx, replaybackend.WithClock(func() time.Time { return c.fx.Manifest.AlertTime }))
		fs, err := All(context.Background(), b)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("==== %s %s on %s (%d facts)", c.l.IncidentID, c.l.FaultClass, c.l.TargetService, len(fs.Facts))
		for _, f := range fs.Facts {
			if f.Signal == SigAlert || f.Strength > 0.05 {
				t.Logf("  %-28s %-24s %-22s %.2f %s", f.Signal, f.Service, f.Target, f.Strength, trunc(f.Detail, 110))
			}
		}
	}
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func TestSortFactsIsATotalOrder(t *testing.T) {
	at := time.Date(2026, 11, 28, 20, 26, 40, 0, time.UTC)
	base := []Fact{
		{Signal: SigSpanErrors, Service: "frontend", Target: "checkoutservice", At: at, Detail: "a"},
		{Signal: SigSpanErrors, Service: "checkoutservice", At: at, Detail: "b"},
		{Signal: SigNewErrorLogs, Service: "frontend", At: at, Detail: "c"},
		{Signal: SigSpanErrors, Service: "checkoutservice", At: at, Detail: "a"},
	}
	want := ""
	for perm := 0; perm < 24; perm++ {
		fs := append([]Fact(nil), base...)
		rand.New(rand.NewPCG(uint64(perm), 0)).Shuffle(len(fs), func(i, j int) { fs[i], fs[j] = fs[j], fs[i] })
		SortFacts(fs)
		got := fmt.Sprint(fs)
		if want == "" {
			want = got
		} else if got != want {
			t.Fatalf("order depends on input order:\n%s\nvs\n%s", got, want)
		}
	}
}
