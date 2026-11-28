// Package livebackend serves obs.Backend from the live testbed (Loki,
// Prometheus, Tempo, Kubernetes API + audit log).
//
// Each call fetches only the requested window, wraps it as a transient
// fixture, and delegates to the replay backend's filtering, so live and
// replay modes return identically shaped (and identically filtered) results.
package livebackend

import (
	"context"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/kube"
	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
)

// Backend is a live obs.Backend.
type Backend struct {
	rec *replay.Recorder
	now func() time.Time
}

// New connects to the kind-lantern cluster.
func New() (*Backend, error) {
	k, err := kube.New()
	if err != nil {
		return nil, err
	}
	return &Backend{rec: replay.NewRecorder(k), now: func() time.Time { return time.Now().UTC() }}, nil
}

func (b *Backend) Now() time.Time { return b.now() }

func (b *Backend) MetricNames() []string {
	out := make([]string, 0, len(replay.MetricCatalog))
	for n := range replay.MetricCatalog {
		out = append(out, n)
	}
	return out
}

// view builds a replay backend over a transient fixture for [start, end].
func (b *Backend) view(fx *replay.Fixture, start, end time.Time) *replaybackend.Backend {
	fx.Manifest.Window = replay.Window{Start: start, End: end}
	fx.Manifest.AlertTime = end.Add(-replaybackend.PageDelay)
	return replaybackend.New(fx, replaybackend.WithClock(func() time.Time { return end }))
}

func (b *Backend) Alerts(ctx context.Context, q obs.AlertQuery) (obs.AlertResult, error) {
	start, end := q.Resolve(b.Now(), 2*time.Hour)
	as, err := b.rec.Alerts(ctx, replay.Window{Start: start, End: end})
	if err != nil {
		return obs.AlertResult{}, err
	}
	return b.view(&replay.Fixture{Alerts: as}, start, end).Alerts(ctx, q)
}

func (b *Backend) Logs(ctx context.Context, q obs.LogQuery) (obs.LogResult, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	ls, err := b.rec.Logs(ctx, replay.Window{Start: start, End: end})
	if err != nil {
		return obs.LogResult{}, err
	}
	return b.view(&replay.Fixture{Logs: ls}, start, end).Logs(ctx, q)
}

func (b *Backend) Metrics(ctx context.Context, q obs.MetricQuery) (obs.MetricResult, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	ss, err := b.rec.MetricsFor(ctx, replay.Window{Start: start, End: end}, []string{q.Metric})
	if err != nil {
		return obs.MetricResult{}, err
	}
	return b.view(&replay.Fixture{Metrics: ss}, start, end).Metrics(ctx, q)
}

func (b *Backend) Traces(ctx context.Context, q obs.TraceQuery) (obs.TraceResult, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	sp, err := b.rec.Traces(ctx, replay.Window{Start: start, End: end})
	if err != nil {
		return obs.TraceResult{}, err
	}
	return b.view(&replay.Fixture{Spans: sp}, start, end).Traces(ctx, q)
}

func (b *Backend) Changes(ctx context.Context, q obs.ChangeQuery) (obs.ChangeResult, error) {
	start, end := q.Resolve(b.Now(), 2*time.Hour)
	// No pre-incident snapshot live: diff each object against its previous
	// audited version, looking back up to 6h for it.
	cs, err := b.rec.Changes(ctx, start, end, replay.Snapshot{}, start.Add(-6*time.Hour))
	if err != nil {
		return obs.ChangeResult{}, err
	}
	return b.view(&replay.Fixture{Changes: cs}, start, end).Changes(ctx, q)
}

func (b *Backend) Topology(ctx context.Context, q obs.TopologyQuery) (obs.Topology, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	snap, err := b.rec.TakeSnapshot(ctx)
	if err != nil {
		return obs.Topology{}, err
	}
	w := replay.Window{Start: start, End: end}
	sp, err := b.rec.Traces(ctx, w)
	if err != nil {
		return obs.Topology{}, err
	}
	ms, err := b.rec.MetricsFor(ctx, w, []string{"edge_request_rate"})
	if err != nil {
		return obs.Topology{}, err
	}
	return b.view(&replay.Fixture{Snapshot: snap, Spans: sp, Metrics: ms}, start, end).Topology(ctx, q)
}
