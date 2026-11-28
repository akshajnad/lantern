package signals

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"time"

	"lantern/internal/obs"
)

var podSuffix = regexp.MustCompile(`-[a-z0-9]{8,10}-[a-z0-9]{5}$`)

// PodService maps "cartservice-86c46b6466-csvmg" to "cartservice".
func PodService(pod string) string { return podSuffix.ReplaceAllString(pod, "") }

type split struct {
	base, recent   []float64
	firstRecent    time.Time
	firstAnomalous time.Time
}

func splitSeries(pts []obs.Point, rStart time.Time) split {
	var s split
	for _, p := range pts {
		if p.T.Before(rStart) {
			s.base = append(s.base, p.V)
		} else {
			if s.firstRecent.IsZero() {
				s.firstRecent = p.T
			}
			s.recent = append(s.recent, p.V)
		}
	}
	return s
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t / float64(len(xs))
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	c := slices.Clone(xs)
	sort.Float64s(c)
	return c[len(c)/2]
}

func maxOf(xs []float64) float64 {
	m := math.Inf(-1)
	for _, x := range xs {
		m = max(m, x)
	}
	if len(xs) == 0 {
		return 0
	}
	return m
}

// firstAbove returns the first recent point above thr.
func firstAbove(pts []obs.Point, rStart time.Time, thr float64) time.Time {
	for _, p := range pts {
		if !p.T.Before(rStart) && p.V > thr {
			return p.T
		}
	}
	return time.Time{}
}

// Metrics flags anomalous series from the recorded catalog.
func Metrics(ctx context.Context, b obs.Backend, now time.Time) ([]Fact, error) {
	bStart, _, rStart := windows(now)
	tr := obs.TimeRange{Start: bStart, End: now}
	get := func(m string) ([]obs.Series, error) {
		if !slices.Contains(b.MetricNames(), m) {
			return nil, nil
		}
		r, err := b.Metrics(ctx, obs.MetricQuery{TimeRange: tr, Metric: m})
		return r.Series, err
	}
	var out []Fact
	add := func(f Fact) {
		if f.At.IsZero() {
			f.At = rStart
		}
		out = append(out, f)
	}

	// Error ratios.
	for _, m := range []string{"server_error_ratio", "client_error_ratio"} {
		ss, err := get(m)
		if err != nil {
			return nil, err
		}
		for _, s := range ss {
			sp := splitSeries(s.Points, rStart)
			peak, base := maxOf(sp.recent), mean(sp.base)
			if peak < 0.05 || base > 0.02 || peak < 3*base {
				continue
			}
			f := Fact{Service: s.Labels["service_name"], Strength: clamp01(peak / 0.5), Evidence: []string{s.ID},
				At: firstAbove(s.Points, rStart, 0.05), Values: map[string]float64{"peak": peak, "baseline": base}}
			if m == "server_error_ratio" {
				f.Signal, f.Detail = SigServerErrors, fmt.Sprintf("%s server errors peak %s (baseline %s)", f.Service, fmtPct(peak), fmtPct(base))
			} else {
				f.Signal, f.Target = SigClientErrors, rpcService(s.Labels["span_name"])
				f.Detail = fmt.Sprintf("%s calls to %s fail %s (baseline %s)", f.Service, s.Labels["span_name"], fmtPct(peak), fmtPct(base))
			}
			add(f)
		}
	}

	// Latency.
	for _, m := range []string{"server_latency_p95", "client_latency_p95"} {
		ss, err := get(m)
		if err != nil {
			return nil, err
		}
		for _, s := range ss {
			sp := splitSeries(s.Points, rStart)
			cur, base := median(sp.recent), median(sp.base)
			if len(sp.recent) < 2 || cur < 150 || cur < 2*base || cur < base+100 {
				continue
			}
			f := Fact{Service: s.Labels["service_name"], Strength: clamp01(math.Log10(cur/math.Max(base, 1)) / 2),
				Evidence: []string{s.ID}, At: firstAbove(s.Points, rStart, math.Max(2*base, 150)),
				Values: map[string]float64{"p95_ms": cur, "baseline_ms": base}}
			if m == "server_latency_p95" {
				f.Signal, f.Detail = SigServerLatency, fmt.Sprintf("%s p95 %.0fms (baseline %.0fms)", f.Service, cur, base)
			} else {
				f.Signal, f.Target = SigClientLatency, rpcService(s.Labels["span_name"])
				f.Detail = fmt.Sprintf("%s -> %s p95 %.0fms (baseline %.0fms)", f.Service, s.Labels["span_name"], cur, base)
			}
			add(f)
		}
	}

	// Per-service pod metrics (aggregated across a rollout's old and new pods).
	type agg struct {
		base, recent []float64
		ids          []string
		first        time.Time
	}
	bySvc := func(m string, thr float64) (map[string]*agg, error) {
		ss, err := get(m)
		if err != nil {
			return nil, err
		}
		res := map[string]*agg{}
		for _, s := range ss {
			svc := PodService(s.Labels["pod"])
			a := res[svc]
			if a == nil {
				a = &agg{}
				res[svc] = a
			}
			sp := splitSeries(s.Points, rStart)
			a.base = append(a.base, sp.base...)
			a.recent = append(a.recent, sp.recent...)
			a.ids = append(a.ids, s.ID)
			if t := firstAbove(s.Points, rStart, thr); !t.IsZero() && (a.first.IsZero() || t.Before(a.first)) {
				a.first = t
			}
		}
		return res, nil
	}
	thr, err := bySvc("cpu_throttled_ratio", 0.3)
	if err != nil {
		return nil, err
	}
	for svc, a := range thr {
		if cur, base := mean(a.recent), mean(a.base); cur > 0.3 && base < 0.15 {
			add(Fact{Signal: SigThrottled, Service: svc, At: a.first, Strength: clamp01(cur), Evidence: a.ids,
				Detail: fmt.Sprintf("%s CPU-throttled in %s of periods (baseline %s)", svc, fmtPct(cur), fmtPct(base)),
				Values: map[string]float64{"throttled": cur, "baseline": base}})
		}
	}

	// Memory vs limit, per pod.
	ws, err := get("memory_working_set")
	if err != nil {
		return nil, err
	}
	lim, err := get("memory_limit")
	if err != nil {
		return nil, err
	}
	limits := map[string]float64{}
	for _, s := range lim {
		if len(s.Points) > 0 {
			limits[s.Labels["pod"]] = s.Points[len(s.Points)-1].V
		}
	}
	for _, s := range ws {
		l := limits[s.Labels["pod"]]
		if l <= 0 {
			continue
		}
		sp := splitSeries(s.Points, rStart)
		if r := maxOf(sp.recent) / l; r > 0.9 {
			add(Fact{Signal: SigMemoryNearLimit, Service: PodService(s.Labels["pod"]), At: sp.firstRecent, Strength: clamp01(r),
				Evidence: []string{s.ID}, Detail: fmt.Sprintf("%s working set at %s of its %.0fMi limit", s.Labels["pod"], fmtPct(r), l/1048576),
				Values: map[string]float64{"ratio": r, "limit_bytes": l}})
		}
	}

	// Restarts: increase within the recent window, per service.
	rs, err := get("container_restarts")
	if err != nil {
		return nil, err
	}
	restarts := map[string]float64{}
	restartIDs := map[string][]string{}
	restartAt := map[string]time.Time{}
	for _, s := range rs {
		svc := PodService(s.Labels["pod"])
		var before, last float64
		seenBefore := false
		for _, p := range s.Points {
			if p.T.Before(rStart) {
				before, seenBefore = p.V, true
			} else {
				if p.V > before && (restartAt[svc].IsZero() || p.T.Before(restartAt[svc])) {
					restartAt[svc] = p.T
				}
				last = p.V
			}
		}
		inc := last - before
		if !seenBefore {
			inc = last // a new pod that has already restarted
		}
		if inc > 0 {
			restarts[svc] += inc
			restartIDs[svc] = append(restartIDs[svc], s.ID)
		}
	}
	for svc, n := range restarts {
		add(Fact{Signal: SigRestarts, Service: svc, At: restartAt[svc], Strength: clamp01(n / 3), Evidence: restartIDs[svc],
			Detail: fmt.Sprintf("%s containers restarted %.0f times in the last 4m", svc, n), Values: map[string]float64{"restarts": n}})
	}

	// OOMKilled: only for services that are restarting now.
	lt, err := get("last_terminated")
	if err != nil {
		return nil, err
	}
	for _, s := range lt {
		svc := PodService(s.Labels["pod"])
		if s.Labels["reason"] != "OOMKilled" || restarts[svc] == 0 {
			continue
		}
		if sp := splitSeries(s.Points, rStart); maxOf(sp.recent) >= 1 {
			add(Fact{Signal: SigOOMKilled, Service: svc, At: sp.firstRecent, Strength: 1, Evidence: []string{s.ID},
				Detail: fmt.Sprintf("%s last terminated: OOMKilled", s.Labels["pod"])})
		}
	}

	// Unavailable replicas.
	av, err := get("deployment_available")
	if err != nil {
		return nil, err
	}
	des, err := get("deployment_desired")
	if err != nil {
		return nil, err
	}
	want := map[string]float64{}
	for _, s := range des {
		if len(s.Points) > 0 {
			want[s.Labels["deployment"]] = s.Points[len(s.Points)-1].V
		}
	}
	for _, s := range av {
		d := s.Labels["deployment"]
		short, first := 0, time.Time{}
		for _, p := range s.Points {
			if !p.T.Before(rStart) && p.V < want[d] {
				short++
				if first.IsZero() {
					first = p.T
				}
			}
		}
		if short >= 2 {
			add(Fact{Signal: SigUnavailable, Service: d, At: first, Strength: 0.7, Evidence: []string{s.ID},
				Detail: fmt.Sprintf("deployment %s below desired replicas for %ds", d, short*15)})
		}
	}

	// Front-door traffic drop.
	rr, err := get("request_rate")
	if err != nil {
		return nil, err
	}
	var fb, fr []float64
	var ids []string
	byT := map[time.Time]float64{}
	for _, s := range rr {
		if s.Labels["service_name"] != "frontend" || s.Labels["span_kind"] != "SPAN_KIND_SERVER" {
			continue
		}
		ids = append(ids, s.ID)
		for _, p := range s.Points {
			byT[p.T] += p.V
		}
	}
	for t, v := range byT {
		if t.Before(rStart) {
			fb = append(fb, v)
		} else {
			fr = append(fr, v)
		}
	}
	if base, cur := median(fb), median(fr); base > 0.2 && cur < 0.5*base {
		add(Fact{Signal: SigTrafficDrop, Service: "frontend", Strength: clamp01(1 - cur/base), Evidence: ids,
			Detail: fmt.Sprintf("frontend traffic %.2f rps vs %.2f baseline", cur, base), Values: map[string]float64{"rps": cur, "baseline": base}})
	}
	return out, nil
}
