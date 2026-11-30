package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/eval"
	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/historian"
	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/rank"
	"github.com/akshajnad/lantern/internal/replay"
	"github.com/akshajnad/lantern/internal/report"
	"github.com/akshajnad/lantern/internal/signals"
	"github.com/akshajnad/lantern/internal/tsfm"
)

// lantern site [--out site] [--serve 127.0.0.1:8088] [--fragment]
//
// Generates the investigation viewer: a static page plus one JSON file per
// incident, from the same eval runs the README tables use. For each incident
// it replays the fixture through the rules pipeline (free, deterministic) to
// recover the facts and every evidence item behind them, so each evidence ID
// a method cited can be shown as the log line, series, span or change it
// names. --fragment writes index.html without the document wrapper (for
// hosts that add their own).

//go:embed siteassets/index.html
var siteIndexHTML string

const siteDocHead = "<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1, viewport-fit=cover\">\n"

type siteMethod struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Model string `json:"model,omitempty"`
}

type siteSummary struct {
	Method string  `json:"method"`
	N      int     `json:"n"`
	Top1   float64 `json:"top1"`
	Top3   float64 `json:"top3"`
	Cost   float64 `json:"cost"`
	TTFH   int64   `json:"ttfh_ms"`
	Total  int64   `json:"total_ms"`
}

type siteAnswer struct {
	Rank      int    `json:"rank"`
	Predicted string `json:"predicted"`
}

type siteRow struct {
	ID      string                `json:"id"`
	Split   string                `json:"split"`
	Class   string                `json:"class"`
	Target  string                `json:"target"`
	Variant string                `json:"variant"`
	Seed    int64                 `json:"seed"`
	Answers map[string]siteAnswer `json:"answers"`
}

type siteIndex struct {
	Generated time.Time                `json:"generated"`
	Final     string                   `json:"final"`
	Methods   []siteMethod             `json:"methods"`
	Summary   map[string][]siteSummary `json:"summary"` // split -> per method
	Rows      []siteRow                `json:"rows"`
}

type siteRun struct {
	Method        string          `json:"method"`
	Result        eval.Result     `json:"result"`
	Investigation json.RawMessage `json:"investigation"`
}

type siteEvidence struct {
	Kind string `json:"kind"`
	Item any    `json:"item"`
}

type siteIncident struct {
	ID         string                  `json:"id"`
	Label      label.Label             `json:"label"`
	Variant    string                  `json:"variant"`
	Window     replay.Window           `json:"window"`
	AlertTime  time.Time               `json:"alert_time"`
	Runs       []siteRun               `json:"runs"`
	Facts      []signals.Fact          `json:"facts"`
	Evidence   map[string]siteEvidence `json:"evidence"`
	Precedents []rank.Precedent        `json:"precedents,omitempty"`
	Postmortem string                  `json:"postmortem,omitempty"`
}

// captureBackend records every item a backend returns, keyed by evidence ID.
type captureBackend struct {
	obs.Backend
	mu    sync.Mutex
	items map[string]siteEvidence
}

func newCapture(b obs.Backend) *captureBackend {
	return &captureBackend{Backend: b, items: map[string]siteEvidence{}}
}

func (c *captureBackend) put(kind, id string, v any) {
	if id == "" {
		return
	}
	c.mu.Lock()
	c.items[id] = siteEvidence{Kind: kind, Item: v}
	c.mu.Unlock()
}

func (c *captureBackend) Alerts(ctx context.Context, q obs.AlertQuery) (obs.AlertResult, error) {
	r, err := c.Backend.Alerts(ctx, q)
	for _, a := range r.Alerts {
		c.put("alert", a.ID, a)
	}
	return r, err
}

func (c *captureBackend) Logs(ctx context.Context, q obs.LogQuery) (obs.LogResult, error) {
	r, err := c.Backend.Logs(ctx, q)
	for _, l := range r.Lines {
		c.put("log", l.ID, l)
	}
	return r, err
}

func (c *captureBackend) Metrics(ctx context.Context, q obs.MetricQuery) (obs.MetricResult, error) {
	r, err := c.Backend.Metrics(ctx, q)
	for _, s := range r.Series {
		c.put("series", s.ID, s)
	}
	return r, err
}

// maxSiteSpans caps a trace's spans in the viewer (errors are kept first).
const maxSiteSpans = 40

func (c *captureBackend) Traces(ctx context.Context, q obs.TraceQuery) (obs.TraceResult, error) {
	r, err := c.Backend.Traces(ctx, q)
	for _, t := range r.Traces {
		if len(t.Spans) > maxSiteSpans {
			t.Spans = slices.Clone(t.Spans)
			sort.SliceStable(t.Spans, func(i, j int) bool { return t.Spans[i].Status == "error" && t.Spans[j].Status != "error" })
			t.Spans = t.Spans[:maxSiteSpans]
		}
		c.put("trace", t.ID, t)
	}
	return r, err
}

func (c *captureBackend) Changes(ctx context.Context, q obs.ChangeQuery) (obs.ChangeResult, error) {
	r, err := c.Backend.Changes(ctx, q)
	for _, ch := range r.Changes {
		c.put("change", ch.ID, ch)
	}
	return r, err
}

func (c *captureBackend) Topology(ctx context.Context, q obs.TopologyQuery) (obs.Topology, error) {
	r, err := c.Backend.Topology(ctx, q)
	for _, n := range r.Nodes {
		c.put("node", n.ID, n)
	}
	for _, e := range r.Edges {
		c.put("edge", e.ID, e)
	}
	return r, err
}

var evidenceIDRe = regexp.MustCompile(`ev:[a-z_]+:[0-9a-f]{12}`)

func runSite(args []string) error {
	fs := flag.NewFlagSet("site", flag.ContinueOnError)
	out := fs.String("out", "site", "output directory")
	fixtures := fs.String("fixtures", "fixtures/v1", "fixture root")
	reports := fs.String("reports", "eval/reports", "eval report root")
	serve := fs.String("serve", "", "after generating, serve the site on this address (e.g. 127.0.0.1:8088)")
	fragment := fs.Bool("fragment", false, "write index.html without the document wrapper")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	ix, err := buildHistorian(ctx, *fixtures, ".cache/historian")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(*out, "data"), 0o755); err != nil {
		return err
	}
	idx := siteIndex{Generated: time.Now().UTC(), Final: report.Final, Summary: map[string][]siteSummary{}}
	methods := map[string]siteMethod{}
	unresolved, cited := 0, 0
	for _, split := range []label.Split{label.Dev, label.HeldOut} {
		ls, err := label.ReadFile("labels/" + string(split) + ".jsonl")
		if err != nil {
			return err
		}
		var verified []label.Label
		for _, l := range ls {
			if l.Impact == label.ImpactVerified {
				verified = append(verified, l)
			}
		}
		sums, dirs, err := report.LatestRuns(*reports, string(split), len(verified))
		if err != nil {
			return err
		}
		runs := map[string]map[string]siteRun{} // method -> incident -> run
		var ms []string
		for m, dir := range dirs {
			ms = append(ms, m)
			rs, err := readRuns(filepath.Join(dir, "runs.jsonl"), m)
			if err != nil {
				return err
			}
			runs[m] = rs
			s := sums[m]
			methods[m] = siteMethod{Key: m, Name: report.Name(m), Model: s.Model}
			idx.Summary[string(split)] = append(idx.Summary[string(split)], siteSummary{Method: m, N: s.N, Top1: s.Top1, Top3: s.Top3, Cost: s.CostMeanUSD, TTFH: s.TTFHp50.Milliseconds(), Total: s.TotalP50.Milliseconds()})
		}
		report.Order(ms)
		sort.SliceStable(idx.Summary[string(split)], func(i, j int) bool {
			return slices.Index(ms, idx.Summary[string(split)][i].Method) < slices.Index(ms, idx.Summary[string(split)][j].Method)
		})
		for _, l := range verified {
			inc, err := buildSiteIncident(ctx, l, *fixtures, ix)
			if err != nil {
				return fmt.Errorf("%s: %w", l.IncidentID, err)
			}
			row := siteRow{ID: l.IncidentID, Split: string(split), Class: string(l.FaultClass), Target: l.TargetService, Variant: inc.Variant, Seed: l.VariantSeed, Answers: map[string]siteAnswer{}}
			want := map[string]bool{}
			for _, f := range inc.Facts {
				for _, id := range f.Evidence {
					want[id] = true
				}
			}
			for _, m := range ms {
				r, ok := runs[m][l.IncidentID]
				if !ok {
					continue
				}
				inc.Runs = append(inc.Runs, r)
				row.Answers[m] = siteAnswer{Rank: r.Result.Rank, Predicted: r.Result.Predicted}
				for _, id := range evidenceIDRe.FindAllString(string(r.Investigation), -1) {
					want[id] = true
					cited++
					if _, ok := inc.Evidence[id]; !ok {
						unresolved++
					}
				}
				if m == report.Final {
					if b, err := os.ReadFile(filepath.Join(dirs[m], "postmortems", l.IncidentID+".md")); err == nil {
						inc.Postmortem = string(b)
						for _, id := range evidenceIDRe.FindAllString(inc.Postmortem, -1) {
							want[id] = true
						}
					}
				}
			}
			// Keep only the evidence something on the page points at.
			for id := range inc.Evidence {
				if !want[id] {
					delete(inc.Evidence, id)
				}
			}
			if err := writeJSON(filepath.Join(*out, "data", siteKey(l.IncidentID)+".json"), inc); err != nil {
				return err
			}
			idx.Rows = append(idx.Rows, row)
		}
	}
	var keys []string
	for k := range methods {
		keys = append(keys, k)
	}
	report.Order(keys)
	for _, k := range keys {
		idx.Methods = append(idx.Methods, methods[k])
	}
	if err := writeJSON(filepath.Join(*out, "data", "index.json"), idx); err != nil {
		return err
	}
	page := siteIndexHTML
	if !*fragment {
		page = siteDocHead + page
	}
	if err := os.WriteFile(filepath.Join(*out, "index.html"), []byte(page), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "site: %d incidents, %d methods -> %s (cited evidence resolved: %d of %d)\n", len(idx.Rows), len(idx.Methods), *out, cited-unresolved, cited)
	if *serve == "" {
		return nil
	}
	ln, err := net.Listen("tcp", *serve)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "serving http://%s/ (Ctrl-C to stop)\n", ln.Addr())
	if err := http.Serve(ln, http.FileServer(http.Dir(*out))); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// siteKey is the incident's hash part: the page routes on it (#de83ef46a51e).
func siteKey(id string) string { return strings.TrimPrefix(id, "inc_") }

func buildSiteIncident(ctx context.Context, l label.Label, fixtureRoot string, ix *historian.Index) (siteIncident, error) {
	inc := siteIncident{ID: l.IncidentID, Label: l, Variant: eval.VariantOf(l)}
	fx, err := replay.Load(filepath.Join(fixtureRoot, l.IncidentID))
	if err != nil {
		return inc, err
	}
	inc.Window, inc.AlertTime = fx.Manifest.Window, fx.Manifest.AlertTime
	cb := newCapture(replaybackend.Frozen(fx))
	res, _, err := investigateOver(ctx, cb, graph.Config{}, "")
	if err != nil {
		return inc, err
	}
	inc.Facts = slices.Clone(res.Facts.Facts)
	signals.SortFacts(inc.Facts)
	// Evidence-only passes, so other methods' citations resolve too:
	//   - the single-prompt baseline builds its prompt with its own queries
	//     (default size, as in eval);
	//   - the TimesFM node reads its own series (cached forecasts only: no
	//     sidecar call, no replayed wait; its facts are not shown).
	if _, _, err := eval.DumpPrompt(ctx, cb, fx, 400_000); err != nil {
		return inc, fmt.Errorf("dump prompt: %w", err)
	}
	// Best effort: without cached forecasts this pass adds nothing.
	_, _, _ = investigateOver(ctx, cb, graph.Config{Forecaster: &tsfm.Client{CacheDir: ".cache/tsfm"}}, "")
	inc.Evidence = cb.items
	if ix != nil {
		inc.Precedents = ix.Recall(res.Facts, l.IncidentID, 3)
	}
	return inc, nil
}

func readRuns(path, method string) (map[string]siteRun, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]siteRun{}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var r struct {
			Result        eval.Result     `json:"result"`
			Investigation json.RawMessage `json:"investigation"`
		}
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out[r.Result.IncidentID] = siteRun{Method: method, Result: r.Result, Investigation: r.Investigation}
	}
	return out, nil
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
