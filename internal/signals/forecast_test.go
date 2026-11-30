package signals

import (
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/tsfm"
)

func band(n int, median, half float64) tsfm.Forecast {
	f := tsfm.Forecast{}
	for range n {
		f.Median, f.Q10, f.Q90 = append(f.Median, median), append(f.Q10, median-half), append(f.Q90, median+half)
	}
	return f
}

func pts(t0 time.Time, vs ...float64) []obs.Point {
	var out []obs.Point
	for i, v := range vs {
		out = append(out, obs.Point{T: t0.Add(time.Duration(i) * 15 * time.Second), V: v})
	}
	return out
}

func TestForecastFactNeedsASustainedBreak(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0).UTC()
	s := obs.Series{ID: "ev:metric:lat", Metric: "client_latency_p95", Labels: map[string]string{"service_name": "frontend", "span_name": "hipstershop.CartService/GetCart"}}
	// Forecast 100 +/- 10 (sigma ~7.8): 400 twice in a row is a break (z ~38).
	f, ok := forecastFact(s, pts(t0, 101, 99, 400, 420, 100), band(5, 100, 10))
	if !ok || f.Signal != SigForecastBreak || f.Service != "frontend" || f.Target != "cartservice" || !f.At.Equal(t0.Add(30*time.Second)) || f.Strength != 1 {
		t.Fatalf("want a break at the third point: %+v ok=%v", f, ok)
	}
	// One spike is not sustained.
	if _, ok := forecastFact(s, pts(t0, 101, 400, 99, 100), band(4, 100, 10)); ok {
		t.Fatal("a single-point spike counted as a break")
	}
	// A drop counts too (traffic falling off a cliff).
	if f, ok := forecastFact(s, pts(t0, 10, 5, 100), band(3, 100, 10)); !ok || f.Values["z"] >= 0 {
		t.Fatalf("want a downward break: %+v", f)
	}
	// A flat history (zero-width band) needs a real move, not noise.
	if _, ok := forecastFact(s, pts(t0, 100.5, 101, 100.8), band(3, 100, 0)); ok {
		t.Fatal("noise on a flat series counted as a break")
	}
}
