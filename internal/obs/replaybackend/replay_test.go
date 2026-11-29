package replaybackend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/replay"
)

const ciDir = "../../../fixtures/ci"

func loadAll(t *testing.T) []*replay.Fixture {
	t.Helper()
	entries, err := os.ReadDir(ciDir)
	if err != nil {
		t.Skipf("no CI fixtures: %v", err)
	}
	var out []*replay.Fixture
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		fx, err := replay.Load(filepath.Join(ciDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, fx)
	}
	if len(out) == 0 {
		t.Skip("no CI fixtures")
	}
	return out
}

func fixedAt(t time.Time) Option { return WithClock(func() time.Time { return t }) }

// The core replay guarantee (ADR-003): no tool returns anything later than Now.
func TestNoDataFromTheFuture(t *testing.T) {
	ctx := context.Background()
	for _, fx := range loadAll(t) {
		now := fx.Manifest.AlertTime
		b := New(fx, fixedAt(now))
		far := obs.TimeRange{Start: fx.Manifest.Window.Start, End: fx.Manifest.Window.End.Add(time.Hour)}
		al, _ := b.Alerts(ctx, obs.AlertQuery{TimeRange: far})
		for _, a := range al.Alerts {
			if a.FiringAt.After(now) || (a.Resolved != nil && a.Resolved.After(now)) {
				t.Fatalf("%s: alert from the future %+v", fx.Manifest.IncidentID, a)
			}
		}
		lg, _ := b.Logs(ctx, obs.LogQuery{TimeRange: far, Limit: 1 << 20})
		for _, l := range lg.Lines {
			if l.TS.After(now) {
				t.Fatalf("%s: log from the future at %s", fx.Manifest.IncidentID, l.TS)
			}
		}
		for _, m := range b.MetricNames() {
			mr, err := b.Metrics(ctx, obs.MetricQuery{TimeRange: far, Metric: m})
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range mr.Series {
				for _, p := range s.Points {
					if p.T.After(now) {
						t.Fatalf("%s: %s point from the future", fx.Manifest.IncidentID, m)
					}
				}
			}
		}
		tr, _ := b.Traces(ctx, obs.TraceQuery{TimeRange: far, Limit: 1 << 20})
		for _, x := range tr.Traces {
			if x.Start.Add(x.Duration).After(now) {
				t.Fatalf("%s: trace ending in the future", fx.Manifest.IncidentID)
			}
		}
		ch, _ := b.Changes(ctx, obs.ChangeQuery{TimeRange: far})
		for _, c := range ch.Changes {
			if c.TS.After(now) {
				t.Fatalf("%s: change from the future", fx.Manifest.IncidentID)
			}
		}
		if lg.TotalMatched == 0 || len(ch.Changes) == 0 {
			t.Errorf("%s: suspiciously empty replay (logs=%d changes=%d)", fx.Manifest.IncidentID, lg.TotalMatched, len(ch.Changes))
		}
	}
}

func TestEvidenceIDsAreDeterministic(t *testing.T) {
	ctx := context.Background()
	fx := loadAll(t)[0]
	now := fx.Manifest.AlertTime
	a, _ := New(fx, fixedAt(now)).Logs(ctx, obs.LogQuery{Limit: 50})
	b, _ := New(fx, fixedAt(now)).Logs(ctx, obs.LogQuery{Limit: 50})
	if len(a.Lines) == 0 {
		t.Skip("no logs")
	}
	seen := map[string]bool{}
	for i := range a.Lines {
		if a.Lines[i].ID != b.Lines[i].ID || !strings.HasPrefix(a.Lines[i].ID, "ev:log:") {
			t.Fatalf("unstable or malformed id %q vs %q", a.Lines[i].ID, b.Lines[i].ID)
		}
		seen[a.Lines[i].ID] = true
	}
	if len(seen) < len(a.Lines)/2 {
		t.Fatalf("too many colliding ids: %d unique of %d", len(seen), len(a.Lines))
	}
}

func TestTopologyHasKnownEdges(t *testing.T) {
	fx := loadAll(t)[0]
	topo, err := New(fx, fixedAt(fx.Manifest.AlertTime)).Topology(context.Background(), obs.TopologyQuery{})
	if err != nil {
		t.Fatal(err)
	}
	has := map[string][]string{}
	for _, e := range topo.Edges {
		has[e.From+"->"+e.To] = e.Sources
	}
	for _, want := range []string{
		"frontend->currencyservice", "frontend->productcatalogservice", "frontend->cartservice",
		"checkoutservice->paymentservice", "cartservice->redis-cart", "loadgenerator->frontend-edge",
	} {
		if _, ok := has[want]; !ok {
			t.Errorf("missing edge %s (have %d edges)", want, len(topo.Edges))
		}
	}
	if s := has["frontend->currencyservice"]; len(s) < 2 {
		t.Errorf("frontend->currencyservice should be seen in config and traces, got %v", s)
	}
	for _, n := range topo.Nodes {
		if strings.Contains(n.Name, "faultgate") || strings.HasSuffix(n.Name, "-direct") {
			t.Fatalf("infra leaked into topology: %s", n.Name)
		}
	}
}

func TestFiltersAndErrors(t *testing.T) {
	ctx := context.Background()
	fx := loadAll(t)[0]
	b := New(fx, fixedAt(fx.Manifest.Window.End))
	if _, err := b.Metrics(ctx, obs.MetricQuery{Metric: "nope"}); err == nil {
		t.Fatal("unknown metric accepted")
	}
	errs, _ := b.Logs(ctx, obs.LogQuery{Severity: "error", Limit: 1000})
	for _, l := range errs.Lines {
		if sevRank[l.Severity] < sevRank["error"] {
			t.Fatalf("severity filter leaked %q", l.Severity)
		}
	}
	fr, _ := b.Logs(ctx, obs.LogQuery{Service: "frontend", Limit: 5})
	for _, l := range fr.Lines {
		if l.Service != "frontend" {
			t.Fatalf("service filter leaked %q", l.Service)
		}
	}
	if fr.TotalMatched > 5 && !fr.Truncated {
		t.Fatal("truncation not reported")
	}
}

func TestClockAdvancesButCapsAtWindowEnd(t *testing.T) {
	fx := loadAll(t)[0]
	b := New(fx)
	if d := b.Now().Sub(InvestigationStart(fx)); d < 0 || d > time.Second {
		t.Fatalf("clock should start when the page arrives, off by %s", d)
	}
	late := New(fx, WithClock(func() time.Time { return fx.Manifest.Window.End }))
	if !late.Now().Equal(fx.Manifest.Window.End) {
		t.Fatal("clock override ignored")
	}
}

func TestFrozenClockIsReproducible(t *testing.T) {
	fx := loadAll(t)[0]
	a, b := Frozen(fx), Frozen(fx)
	time.Sleep(20 * time.Millisecond)
	if !a.Now().Equal(b.Now()) || !a.Now().Equal(InvestigationStart(fx)) {
		t.Fatalf("frozen clocks differ: %s vs %s", a.Now(), b.Now())
	}
}
