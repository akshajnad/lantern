package cloudbackend

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
)

// TestLive exercises every read against a real project with exported
// telemetry. Skipped unless LANTERN_LIVE_PROJECT is set (it needs ADC and a
// demo window): LANTERN_LIVE_PROJECT=<id> go test -run TestLive -v ./internal/obs/cloudbackend
func TestLive(t *testing.T) {
	project := os.Getenv("LANTERN_LIVE_PROJECT")
	if project == "" {
		t.Skip("set LANTERN_LIVE_PROJECT to run against a real project")
	}
	ctx := context.Background()
	at := time.Now().UTC()
	if s := os.Getenv("LANTERN_LIVE_AT"); s != "" {
		var err error
		if at, err = time.Parse(time.RFC3339, s); err != nil {
			t.Fatal(err)
		}
	}
	b, err := New(ctx, Config{Project: project, Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	win := obs.TimeRange{Start: at.Add(-30 * time.Minute), End: at}

	topo, err := b.Topology(ctx, obs.TopologyQuery{})
	t.Logf("topology: services=%d edges=%d err=%v", len(topo.Nodes), len(topo.Edges), err)

	ch, err := b.Changes(ctx, obs.ChangeQuery{TimeRange: win})
	t.Logf("changes: %d err=%v", len(ch.Changes), err)
	for _, c := range ch.Changes {
		t.Logf("  %+v", c)
	}

	logs, err := b.Logs(ctx, obs.LogQuery{TimeRange: win, Severity: "error"})
	t.Logf("error logs: %d (matched %d) err=%v", len(logs.Lines), logs.TotalMatched, err)
	for i, l := range logs.Lines {
		if i == 3 {
			break
		}
		t.Logf("  %+v", l)
	}

	for _, m := range []string{"container_restarts", "server_error_ratio", "client_error_ratio", "deployment_available"} {
		res, err := b.Metrics(ctx, obs.MetricQuery{TimeRange: win, Metric: m})
		t.Logf("metric %s: series=%d err=%v", m, len(res.Series), err)
	}

	tr, err := b.Traces(ctx, obs.TraceQuery{TimeRange: win, ErrorsOnly: true})
	t.Logf("error traces: %d err=%v", len(tr.Traces), err)

	al, err := b.Alerts(ctx, obs.AlertQuery{TimeRange: win})
	t.Logf("alerts: %d err=%v", len(al.Alerts), err)
}
