package livebackend

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
)

// Integration test against the kind-lantern testbed. Opt in with
// LANTERN_LIVE=1 (needs `make up`). Read-only.
func TestLiveBackend(t *testing.T) {
	if os.Getenv("LANTERN_LIVE") == "" {
		t.Skip("set LANTERN_LIVE=1 with the testbed running")
	}
	ctx := context.Background()
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}
	now := b.Now()
	lg, err := b.Logs(ctx, obs.LogQuery{TimeRange: obs.TimeRange{Start: now.Add(-5 * time.Minute)}, Limit: 20})
	if err != nil || lg.TotalMatched == 0 {
		t.Fatalf("logs: %v (matched %d)", err, lg.TotalMatched)
	}
	for _, l := range lg.Lines {
		if l.TS.After(now) || !strings.HasPrefix(l.ID, "ev:log:") {
			t.Fatalf("bad log line %+v", l)
		}
	}
	mr, err := b.Metrics(ctx, obs.MetricQuery{TimeRange: obs.TimeRange{Start: now.Add(-10 * time.Minute)}, Metric: "request_rate"})
	if err != nil || len(mr.Series) == 0 {
		t.Fatalf("metrics: %v (%d series)", err, len(mr.Series))
	}
	if _, err := b.Alerts(ctx, obs.AlertQuery{}); err != nil {
		t.Fatalf("alerts: %v", err)
	}
	ch, err := b.Changes(ctx, obs.ChangeQuery{TimeRange: obs.TimeRange{Start: now.Add(-45 * time.Minute)}})
	if err != nil {
		t.Fatalf("changes: %v", err)
	}
	for _, c := range ch.Changes {
		if strings.Contains(c.Name, "faultgate") || strings.HasSuffix(c.Name, "-direct") {
			t.Fatalf("infra leaked into live changes: %+v", c)
		}
	}
	t.Logf("live: %d log lines, %d request_rate series, %d changes in 45m", lg.TotalMatched, len(mr.Series), len(ch.Changes))
	for i, c := range ch.Changes {
		if i < 4 {
			t.Logf("  %s %s/%s: %s", c.TS.Format("15:04:05"), c.Kind, c.Name, c.Summary)
		}
	}
}
