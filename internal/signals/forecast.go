package signals

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/tsfm"
)

// SigForecastBreak: a metric left the band a TimesFM forecast (from its own
// pre-incident history) expected. Unlike the fixed thresholds above, it adapts
// to each series' level and trend (ADR-024).
const SigForecastBreak = "metrics.forecast_break"

// Forecaster forecasts series from their context (the TimesFM sidecar).
type Forecaster interface {
	Forecast(ctx context.Context, ss []tsfm.Series) ([]tsfm.Forecast, error)
}

var forecastMetrics = []string{"request_rate", "server_latency_p95", "client_latency_p95", "cpu_usage_cores", "memory_working_set"}

const (
	// ForecastZ is how many band-sigmas from the median counts as a break;
	// the 10-90% band is about 2.56 sigma wide for a normal forecast.
	ForecastZ        = 4.0
	forecastMinRun   = 2 // consecutive points beyond ForecastZ
	forecastMinCtx   = 16
	forecastMaxFacts = 15
)

// ForecastBreaks returns the forecast-residual extractor.
func ForecastBreaks(f Forecaster) func(context.Context, obs.Backend, time.Time) ([]Fact, error) {
	return func(ctx context.Context, b obs.Backend, now time.Time) ([]Fact, error) {
		bStart, _, rStart := windows(now)
		type cand struct {
			s      obs.Series
			actual []obs.Point
		}
		var cands []cand
		var reqs []tsfm.Series
		for _, m := range forecastMetrics {
			if !slices.Contains(b.MetricNames(), m) {
				continue
			}
			r, err := b.Metrics(ctx, obs.MetricQuery{TimeRange: obs.TimeRange{Start: bStart, End: now}, Metric: m})
			if err != nil {
				return nil, err
			}
			for _, s := range r.Series {
				if m == "request_rate" && s.Labels["span_kind"] != "SPAN_KIND_SERVER" {
					continue
				}
				var ctxv []float64
				var actual []obs.Point
				for _, p := range s.Points {
					if p.T.Before(rStart) {
						ctxv = append(ctxv, p.V)
					} else {
						actual = append(actual, p)
					}
				}
				if len(ctxv) < forecastMinCtx || len(actual) < forecastMinRun {
					continue
				}
				cands = append(cands, cand{s, actual})
				reqs = append(reqs, tsfm.Series{ID: s.ID, Context: ctxv, Horizon: len(actual)})
			}
		}
		fcs, err := f.Forecast(ctx, reqs)
		if err != nil {
			return nil, err
		}
		var out []Fact
		for i, c := range cands {
			if fact, ok := forecastFact(c.s, c.actual, fcs[i]); ok {
				out = append(out, fact)
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Strength > out[j].Strength })
		if len(out) > forecastMaxFacts {
			out = out[:forecastMaxFacts]
		}
		return out, nil
	}
}

// forecastFact scores one series against its forecast.
func forecastFact(s obs.Series, actual []obs.Point, fc tsfm.Forecast) (Fact, bool) {
	var maxZ, atActual, atMedian float64
	run, first := 0, -1
	breakAt := -1
	for i, p := range actual {
		if i >= len(fc.Median) {
			break
		}
		sigma := (fc.Q90[i] - fc.Q10[i]) / 2.563
		// Floor the band so a perfectly flat history doesn't make any wiggle "infinite".
		sigma = math.Max(sigma, 0.05*math.Abs(fc.Median[i])+1e-9)
		z := (p.V - fc.Median[i]) / sigma
		if math.Abs(z) >= ForecastZ {
			if run == 0 {
				first = i
			}
			run++
			if run >= forecastMinRun && breakAt < 0 {
				breakAt = first
			}
		} else {
			run = 0
		}
		if math.Abs(z) > math.Abs(maxZ) {
			maxZ, atActual, atMedian = z, p.V, fc.Median[i]
		}
	}
	if breakAt < 0 {
		return Fact{}, false
	}
	svc := s.Labels["service_name"]
	if svc == "" {
		svc = PodService(s.Labels["pod"])
	}
	dir := "above"
	if maxZ < 0 {
		dir = "below"
	}
	f := Fact{Signal: SigForecastBreak, Service: svc, At: actual[breakAt].T, Strength: clamp01(math.Abs(maxZ) / 12),
		Evidence: []string{s.ID}, Values: map[string]float64{"z": maxZ, "actual": atActual, "forecast": atMedian},
		Detail: fmt.Sprintf("%s %s %s its TimesFM forecast: %.3g vs expected %.3g (z=%.1f)", svc, s.Metric, dir, atActual, atMedian, maxZ)}
	if s.Metric == "client_latency_p95" {
		f.Target = rpcService(s.Labels["span_name"])
	}
	return f, true
}
