// Package replaybackend serves obs.Backend from a recorded fixture.
//
// The clock starts at the fixture's alert time and advances with wall-clock
// time from New (capped at the window end). Nothing later than Now is ever
// returned, so an investigation can't peek at how the incident unfolds
// (ADR-003).
package replaybackend

import (
	"context"
	"fmt"
	"net"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/replay"
)

// Backend is a replay obs.Backend.
type Backend struct {
	fx    *replay.Fixture
	clock func() time.Time
	ipSvc map[string]string // ClusterIP -> service name
}

// Option configures a Backend.
type Option func(*Backend)

// WithClock overrides the investigation clock (tests, deterministic evals).
func WithClock(f func() time.Time) Option { return func(b *Backend) { b.clock = f } }

// Frozen is the scored-eval view of a fixture: the clock stays at the moment
// the page arrives, so every run of an incident sees identical evidence
// regardless of how long earlier steps (or the LLM) took. Runs are then
// reproducible and cacheable (ADR-018).
func Frozen(fx *replay.Fixture) *Backend {
	t := InvestigationStart(fx)
	return New(fx, WithClock(func() time.Time { return t }))
}

// PageDelay is how long after an alert fires its page reaches Lantern:
// Alertmanager's group_wait (15s) plus webhook delivery. It also absorbs the
// 15s step at which alert firing times were recorded.
const PageDelay = 30 * time.Second

// InvestigationStart is when a replayed investigation begins.
func InvestigationStart(fx *replay.Fixture) time.Time { return fx.Manifest.AlertTime.Add(PageDelay) }

// New wraps a loaded fixture. The clock starts when the page arrives.
func New(fx *replay.Fixture, opts ...Option) *Backend {
	b := &Backend{fx: fx, ipSvc: map[string]string{}}
	start := time.Now()
	b.clock = func() time.Time {
		t := InvestigationStart(fx).Add(time.Since(start))
		if t.After(fx.Manifest.Window.End) {
			t = fx.Manifest.Window.End
		}
		return t
	}
	for _, o := range opts {
		o(b)
	}
	for _, s := range fx.Snapshot.Services {
		if s.ClusterIP != "" && s.ClusterIP != "None" {
			b.ipSvc[s.ClusterIP] = s.Name
		}
	}
	return b
}

// Now is the investigation clock.
func (b *Backend) Now() time.Time { return b.clock() }

// IncidentID returns the fixture's incident.
func (b *Backend) IncidentID() string { return b.fx.Manifest.IncidentID }

// MetricNames lists the recorded metric catalog.
func (b *Backend) MetricNames() []string {
	seen := map[string]bool{}
	for _, s := range b.fx.Metrics {
		seen[s.Metric] = true
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func within(t, start, end time.Time) bool { return !t.Before(start) && !t.After(end) }

// ---- alerts ------------------------------------------------------------

func (b *Backend) Alerts(_ context.Context, q obs.AlertQuery) (obs.AlertResult, error) {
	now := b.Now()
	start, end := q.Resolve(now, 2*time.Hour)
	var out obs.AlertResult
	for _, a := range b.fx.Alerts {
		if !within(a.FiringAt, start, end) {
			continue
		}
		al := obs.Alert{Name: a.Name, Service: a.Service, FiringAt: a.FiringAt, Summary: a.Summary, Labels: a.Labels}
		if !a.ResolvedAt.IsZero() && !a.ResolvedAt.After(now) {
			r := a.ResolvedAt
			al.Resolved = &r
		}
		al.ID = obs.EvidenceID("alert", []any{al.Name, al.Labels, al.FiringAt})
		out.Alerts = append(out.Alerts, al)
	}
	return out, nil
}

// ---- logs --------------------------------------------------------------

var sevRank = map[string]int{"debug": 0, "info": 1, "warn": 2, "error": 3, "fatal": 4, "critical": 4}

func (b *Backend) Logs(_ context.Context, q obs.LogQuery) (obs.LogResult, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	minSev, filterSev := sevRank[strings.ToLower(q.Severity)]
	needle := strings.ToLower(q.Contains)
	var out obs.LogResult
	// Newest first: what an SRE looks at.
	for i := len(b.fx.Logs) - 1; i >= 0; i-- {
		l := b.fx.Logs[i]
		if !within(l.TS, start, end) {
			continue
		}
		if q.Service != "" && l.Service != q.Service {
			continue
		}
		if filterSev && q.Severity != "" {
			r, ok := sevRank[l.Severity]
			if !ok || r < minSev {
				continue
			}
		}
		if needle != "" && !strings.Contains(strings.ToLower(l.Body), needle) {
			continue
		}
		out.TotalMatched++
		if len(out.Lines) < limit {
			out.Lines = append(out.Lines, obs.LogLine{
				ID: obs.EvidenceID("log", []any{l.TS, l.Service, l.Body}),
				TS: l.TS, Service: l.Service, Pod: l.Pod, Severity: l.Severity, Body: l.Body,
			})
		}
	}
	out.Truncated = out.TotalMatched > len(out.Lines)
	return out, nil
}

// ---- metrics -----------------------------------------------------------

func (b *Backend) Metrics(_ context.Context, q obs.MetricQuery) (obs.MetricResult, error) {
	if q.Metric == "" {
		return obs.MetricResult{}, fmt.Errorf("metric is required; one of %v", b.MetricNames())
	}
	if !slices.Contains(b.MetricNames(), q.Metric) {
		return obs.MetricResult{}, fmt.Errorf("unknown metric %q; one of %v", q.Metric, b.MetricNames())
	}
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	var out obs.MetricResult
	for _, s := range b.fx.Metrics {
		if s.Metric != q.Metric || !matches(s.Labels, q.Match) {
			continue
		}
		ser := obs.Series{Metric: s.Metric, Labels: s.Labels}
		for _, p := range s.Points {
			t := time.Unix(p.T, 0).UTC()
			if within(t, start, end) {
				ser.Points = append(ser.Points, obs.Point{T: t, V: p.V})
			}
		}
		if len(ser.Points) == 0 {
			continue
		}
		ser.ID = obs.EvidenceID("metric", []any{s.Metric, s.Labels, start.Unix(), end.Unix()})
		out.Series = append(out.Series, ser)
	}
	return out, nil
}

func matches(labels, want map[string]string) bool {
	for k, v := range want {
		if labels[k] != v {
			return false
		}
	}
	return true
}

// ---- traces ------------------------------------------------------------

func (b *Backend) traces(start, end time.Time) []obs.Trace {
	byID := map[string][]replay.Span{}
	for _, s := range b.fx.Spans {
		byID[s.TraceID] = append(byID[s.TraceID], s)
	}
	var out []obs.Trace
	for id, spans := range byID {
		sort.Slice(spans, func(i, j int) bool { return spans[i].Start.Before(spans[j].Start) })
		tr := obs.Trace{TraceID: id, Start: spans[0].Start}
		var last time.Time
		for _, s := range spans {
			if s.End.After(last) {
				last = s.End
			}
			if s.ParentID == "" {
				tr.Root = s.Service + " " + s.Name
			}
			if s.Status == "error" {
				tr.Error = true
			}
			tr.Spans = append(tr.Spans, obs.Span{SpanID: s.SpanID, ParentID: s.ParentID, Service: s.Service, Name: s.Name,
				Kind: s.Kind, Start: s.Start, Duration: s.End.Sub(s.Start), Status: s.Status, Message: s.Message, Attrs: s.Attrs})
		}
		// A trace is visible only once it has fully completed before now.
		if !within(tr.Start, start, end) || last.After(end) {
			continue
		}
		if tr.Root == "" {
			tr.Root = spans[0].Service + " " + spans[0].Name
		}
		tr.Duration = last.Sub(tr.Start)
		tr.ID = obs.EvidenceID("trace", id)
		out = append(out, tr)
	}
	return out
}

func (b *Backend) Traces(_ context.Context, q obs.TraceQuery) (obs.TraceResult, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	all := b.traces(start, end)
	var hits []obs.Trace
	for _, t := range all {
		if q.TraceID != "" && t.TraceID != q.TraceID {
			continue
		}
		if q.ErrorsOnly && !t.Error {
			continue
		}
		if q.MinDurationMs > 0 && t.Duration < time.Duration(q.MinDurationMs)*time.Millisecond {
			continue
		}
		if q.Service != "" && !slices.ContainsFunc(t.Spans, func(s obs.Span) bool { return s.Service == q.Service }) {
			continue
		}
		hits = append(hits, t)
	}
	// Most interesting first: errors, then slowest, then newest.
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Error != hits[j].Error {
			return hits[i].Error
		}
		if hits[i].Duration != hits[j].Duration {
			return hits[i].Duration > hits[j].Duration
		}
		return hits[i].Start.After(hits[j].Start)
	})
	res := obs.TraceResult{TotalMatched: len(hits)}
	if len(hits) > limit {
		hits, res.Truncated = hits[:limit], true
	}
	res.Traces = hits
	return res, nil
}

// ---- changes -----------------------------------------------------------

func (b *Backend) Changes(_ context.Context, q obs.ChangeQuery) (obs.ChangeResult, error) {
	start, end := q.Resolve(b.Now(), 2*time.Hour)
	var out obs.ChangeResult
	for i := len(b.fx.Changes) - 1; i >= 0; i-- {
		c := b.fx.Changes[i]
		if !within(c.TS, start, end) || (q.Kind != "" && c.Kind != q.Kind) {
			continue
		}
		out.Changes = append(out.Changes, obs.Change{
			ID: obs.EvidenceID("change", []any{c.TS, c.Kind, c.Namespace, c.Name, c.Diff}),
			TS: c.TS, Kind: c.Kind, Namespace: c.Namespace, Name: c.Name, Verb: c.Verb, User: c.User,
			Cause: c.Cause, Summary: c.Summary, Diff: c.Diff,
		})
	}
	return out, nil
}

// ---- topology ----------------------------------------------------------

func (b *Backend) Topology(_ context.Context, q obs.TopologyQuery) (obs.Topology, error) {
	start, end := q.Resolve(b.Now(), 30*time.Minute)
	svcs := map[string]bool{}
	for _, s := range b.fx.Snapshot.Services {
		svcs[s.Name] = true
	}
	var topo obs.Topology
	for _, d := range b.fx.Snapshot.Deployments {
		kind := "service"
		switch {
		case strings.HasPrefix(d.Name, "redis"):
			kind = "datastore"
		case d.Name == "loadgenerator":
			kind = "client"
		}
		topo.Nodes = append(topo.Nodes, obs.Node{ID: obs.EvidenceID("node", d.Name), Name: d.Name, Kind: kind, Image: d.Image, Resources: d.Resources})
	}
	if svcs["frontend-edge"] {
		topo.Nodes = append(topo.Nodes, obs.Node{ID: obs.EvidenceID("node", "frontend-edge"), Name: "frontend-edge", Kind: "edge"})
	}

	edges := map[[2]string]map[string]bool{}
	add := func(from, to, src string) {
		if from == "" || to == "" || from == to {
			return
		}
		k := [2]string{from, to}
		if edges[k] == nil {
			edges[k] = map[string]bool{}
		}
		edges[k][src] = true
	}
	// Declared dependencies: *_ADDR env vars of the pre-incident snapshot.
	for _, d := range b.fx.Snapshot.Deployments {
		for k, v := range d.Env {
			if !strings.HasSuffix(k, "_ADDR") || k == "COLLECTOR_SERVICE_ADDR" {
				continue
			}
			host := v
			if h, _, err := net.SplitHostPort(v); err == nil {
				host = h
			}
			host = strings.SplitN(host, ".", 2)[0]
			if svcs[host] {
				add(d.Name, host, "config")
			}
		}
	}
	if svcs["frontend-edge"] {
		add("loadgenerator", "frontend-edge", "config")
		add("frontend-edge", "frontend", "config")
	}
	// Observed calls: client spans resolved by ClusterIP, or by child server span.
	byID := map[string]replay.Span{}
	for _, s := range b.fx.Spans {
		byID[s.SpanID] = s
	}
	for _, s := range b.fx.Spans {
		if !within(s.Start, start, end) {
			continue
		}
		if s.Kind == "server" && s.ParentID != "" {
			if p, ok := byID[s.ParentID]; ok && p.Kind == "client" {
				add(p.Service, s.Service, "traces")
			}
		}
		if s.Kind == "client" {
			if to := b.ipSvc[s.Attrs["server.address"]]; to != "" {
				add(s.Service, to, "traces")
			}
		}
	}
	// Service-graph metrics.
	for _, m := range b.fx.Metrics {
		if m.Metric != "edge_request_rate" || m.Labels["server"] == "unknown" || m.Labels["client"] == "user" {
			continue
		}
		for _, p := range m.Points {
			if within(time.Unix(p.T, 0), start, end) && p.V > 0 {
				add(m.Labels["client"], m.Labels["server"], "servicegraph")
				break
			}
		}
	}
	for k, src := range edges {
		srcs := make([]string, 0, len(src))
		for s := range src {
			srcs = append(srcs, s)
		}
		sort.Strings(srcs)
		topo.Edges = append(topo.Edges, obs.Edge{ID: obs.EvidenceID("edge", k), From: k[0], To: k[1], Sources: srcs})
	}
	sort.Slice(topo.Nodes, func(i, j int) bool { return topo.Nodes[i].Name < topo.Nodes[j].Name })
	sort.Slice(topo.Edges, func(i, j int) bool {
		if topo.Edges[i].From != topo.Edges[j].From {
			return topo.Edges[i].From < topo.Edges[j].From
		}
		return topo.Edges[i].To < topo.Edges[j].To
	})
	return topo, nil
}
