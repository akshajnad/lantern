package tsfm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func sidecar(t *testing.T, delay time.Duration) (*httptest.Server, *atomic.Int32) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(delay)
		var req struct{ Series []Series }
		_ = json.NewDecoder(r.Body).Decode(&req)
		out := map[string]any{"model": "fake"}
		var fs []Forecast
		for _, s := range req.Series {
			fs = append(fs, Forecast{ID: s.ID, Median: []float64{1}, Q10: []float64{0}, Q90: []float64{2}})
		}
		out["forecasts"] = fs
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestCacheHitReplaysTheRecordedLatency(t *testing.T) {
	srv, calls := sidecar(t, 150*time.Millisecond)
	c := &Client{URL: srv.URL, CacheDir: t.TempDir(), ReplayLatency: true}
	ss := []Series{{ID: "a", Context: []float64{1, 2, 3}, Horizon: 1}}
	if _, err := c.Forecast(context.Background(), ss); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	fs, err := c.Forecast(context.Background(), ss)
	if err != nil || len(fs) != 1 || fs[0].ID != "a" {
		t.Fatalf("cached forecast: %v %v", fs, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("want one sidecar call, got %d", calls.Load())
	}
	if d := time.Since(t0); d < 140*time.Millisecond {
		t.Fatalf("cache hit took %v, want the recorded ~150ms", d)
	}
	c.ReplayLatency = false
	t0 = time.Now()
	if _, err := c.Forecast(context.Background(), ss); err != nil || time.Since(t0) > 100*time.Millisecond {
		t.Fatalf("without replay a hit should be immediate: %v %v", time.Since(t0), err)
	}
}

func TestEntriesWithoutLatencyAreMisses(t *testing.T) {
	srv, calls := sidecar(t, 0)
	dir := t.TempDir()
	c := &Client{URL: srv.URL, CacheDir: dir}
	ss := []Series{{ID: "a", Context: []float64{1}, Horizon: 1}}
	if _, err := c.Forecast(context.Background(), ss); err != nil {
		t.Fatal(err)
	}
	// Rewrite the entry in the old format (raw response, no took_ms).
	paths, _ := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	if len(paths) != 1 {
		t.Fatalf("cache files: %v", paths)
	}
	_ = os.WriteFile(paths[0], []byte(`{"model":"fake","forecasts":[{"id":"a","median":[1],"q10":[0],"q90":[2]}]}`), 0o644)
	if _, err := c.Forecast(context.Background(), ss); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("old-format entry should be a miss: calls=%d", calls.Load())
	}
}
