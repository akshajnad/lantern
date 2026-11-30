// Package tsfm is the client for the TimesFM 2.5 forecast sidecar
// (tools/tsfm). Responses are cached on disk by request hash, so evals that
// use the forecast signal are reproducible and reruns don't need the model.
// The cache also records how long the sidecar took: the graph waits on the
// forecast before ranking, so with ReplayLatency a cached forecast takes as
// long as the live one did and cached reruns report the same latency.
package tsfm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Series is one forecast request.
type Series struct {
	ID      string    `json:"id"`
	Context []float64 `json:"context"`
	Horizon int       `json:"horizon"`
}

// Forecast is the model's answer for one series.
type Forecast struct {
	ID     string    `json:"id"`
	Median []float64 `json:"median"`
	Q10    []float64 `json:"q10"`
	Q90    []float64 `json:"q90"`
}

// Client calls the sidecar.
type Client struct {
	URL      string // e.g. http://127.0.0.1:8099
	CacheDir string // "" = no cache
	HTTP     *http.Client
	// ReplayLatency makes a cache hit wait as long as the original call took.
	ReplayLatency bool
}

// cacheEntry is the on-disk cache format. Entries without a recorded
// latency (the format before took_ms) are treated as misses.
type cacheEntry struct {
	TookMS   int64           `json:"took_ms"`
	Response json.RawMessage `json:"response"`
}

// Forecast returns one forecast per series, in order.
func (c *Client) Forecast(ctx context.Context, ss []Series) ([]Forecast, error) {
	if len(ss) == 0 {
		return nil, nil
	}
	body, err := json.Marshal(map[string]any{"series": ss})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	key := hex.EncodeToString(sum[:])
	var resp struct {
		Model     string     `json:"model"`
		Forecasts []Forecast `json:"forecasts"`
		Error     string     `json:"error"`
	}
	path := ""
	if c.CacheDir != "" {
		path = filepath.Join(c.CacheDir, key[:2], key+".json")
		var e cacheEntry
		if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &e) == nil && e.TookMS > 0 &&
			json.Unmarshal(e.Response, &resp) == nil && len(resp.Forecasts) == len(ss) {
			if c.ReplayLatency {
				t := time.NewTimer(time.Duration(e.TookMS) * time.Millisecond)
				defer t.Stop()
				select {
				case <-t.C:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return resp.Forecasts, nil
		}
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 2 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/forecast", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	r, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tsfm sidecar: %w", err)
	}
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	took := max(time.Since(start).Milliseconds(), 1)
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("tsfm sidecar: HTTP %d: %w", r.StatusCode, err)
	}
	if r.StatusCode != http.StatusOK || resp.Error != "" {
		return nil, fmt.Errorf("tsfm sidecar: HTTP %d: %s", r.StatusCode, resp.Error)
	}
	if len(resp.Forecasts) != len(ss) {
		return nil, fmt.Errorf("tsfm sidecar: %d forecasts for %d series", len(resp.Forecasts), len(ss))
	}
	if path != "" {
		if b, err := json.Marshal(cacheEntry{TookMS: took, Response: data}); err == nil {
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			_ = os.WriteFile(path, b, 0o644)
		}
	}
	return resp.Forecasts, nil
}
