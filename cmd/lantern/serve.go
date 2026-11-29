package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"golang.org/x/oauth2/google"

	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/obs/cloudbackend"
)

// lantern serve: the Cloud Run investigator (ADR-004).
//
//	Cloud Monitoring alert policy -> Pub/Sub -> Eventarc -> POST /alerts
//
// Each open incident is investigated once over the cloud backend (read-only)
// and recorded as one BigQuery row. Pub/Sub redeliveries and alerts that
// open while a recent investigation covers them are grouped, not
// re-investigated: that grouping is the page-reduction metric.
func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", ":"+envOr("PORT", "8080"), "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	project := os.Getenv("GOOGLE_CLOUD_PROJECT")
	if project == "" {
		return fmt.Errorf("GOOGLE_CLOUD_PROJECT is required")
	}
	ctx := context.Background()
	cfg := cloudbackend.Config{Project: project}
	// LANTERN_CLOUD_NOW re-investigates a past page against live data with the
	// clock frozen at that moment (debugging and demos; unset in Cloud Run).
	if s := os.Getenv("LANTERN_CLOUD_NOW"); s != "" {
		at, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return fmt.Errorf("LANTERN_CLOUD_NOW: %w", err)
		}
		cfg.Now = func() time.Time { return at }
	}
	backend, err := cloudbackend.New(ctx, cfg)
	if err != nil {
		return err
	}
	rk, err := newRanker(ctx, "ranker")
	if err != nil {
		return err
	}
	if rk != nil {
		rk.CacheDir, rk.Ledger = "", "/tmp/lantern-ledger.jsonl" // Cloud Run's FS is per-instance tmpfs
	}
	// Cloud Run has no cluster credentials, so autonomy above "suggest" could
	// never execute anyway; refuse to pretend otherwise.
	autonomy, _ := strconv.Atoi(envOr("LANTERN_AUTONOMY", "1"))
	if autonomy > int(graph.L1Suggest) {
		return fmt.Errorf("LANTERN_AUTONOMY=%d: Cloud Run can only observe or suggest (0-1)", autonomy)
	}
	var sink sink = logSink{}
	if t := os.Getenv("LANTERN_BQ_TABLE"); t != "" {
		bq, err := newBigQuerySink(ctx, t)
		if err != nil {
			return err
		}
		sink = bq
	}
	h := &alertHandler{
		group:    newGrouper(10 * time.Minute),
		sink:     sink,
		autonomy: autonomy,
		investigate: func(ctx context.Context, a monitoringAlert) (graph.Result, map[string]bool, error) {
			return investigateOver(ctx, backend, graph.Config{Ranker: rk, Autonomy: graph.Autonomy(autonomy)}, "")
		},
		model: func() string {
			if rk == nil {
				return ""
			}
			return rk.ModelID
		}(),
	}
	mux := http.NewServeMux()
	mux.Handle("POST /alerts", h)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	slog.Info("lantern serve", "addr", *addr, "project", project, "autonomy", autonomy, "model", h.model)
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// monitoringAlert is the Cloud Monitoring Pub/Sub notification (schema 1.2).
type monitoringAlert struct {
	Incident struct {
		IncidentID    string `json:"incident_id"`
		State         string `json:"state"` // open | closed
		StartedAt     int64  `json:"started_at"`
		PolicyName    string `json:"policy_name"`
		ConditionName string `json:"condition_name"`
		Summary       string `json:"summary"`
		Metric        struct {
			Labels map[string]string `json:"labels"`
		} `json:"metric"`
		Resource struct {
			Labels map[string]string `json:"labels"`
		} `json:"resource"`
	} `json:"incident"`
	Version string `json:"version"`
}

func (a monitoringAlert) service() string {
	for _, k := range []string{"service_name", "service", "deployment"} {
		if s := a.Incident.Metric.Labels[k]; s != "" {
			return s
		}
		if s := a.Incident.Resource.Labels[k]; s != "" {
			return s
		}
	}
	return ""
}

// parseEventarc decodes an Eventarc Pub/Sub CloudEvent (binary mode: the
// body is the Pub/Sub push envelope) into a Monitoring notification.
func parseEventarc(r *http.Request) (monitoringAlert, error) {
	var a monitoringAlert
	if t := r.Header.Get("Ce-Type"); t != "" && t != "google.cloud.pubsub.topic.v1.messagePublished" {
		return a, fmt.Errorf("unexpected event type %q", t)
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return a, err
	}
	var env struct {
		Message struct {
			Data      string `json:"data"`
			MessageID string `json:"messageId"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return a, fmt.Errorf("not a Pub/Sub envelope: %w", err)
	}
	data, err := base64.StdEncoding.DecodeString(env.Message.Data)
	if err != nil {
		return a, fmt.Errorf("message data: %w", err)
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return a, fmt.Errorf("not a Monitoring notification: %w", err)
	}
	if a.Incident.IncidentID == "" {
		return a, fmt.Errorf("notification has no incident_id")
	}
	return a, nil
}

// grouper decides which alerts start an investigation. An incident ID is
// investigated once (Pub/Sub delivers at least once), and an alert opening
// within window of an earlier investigation joins it as a page, not a new
// investigation.
type grouper struct {
	mu     sync.Mutex
	window time.Duration
	seen   map[string]string // incident ID -> run ID it belongs to
	last   time.Time
	lastID string
}

func newGrouper(window time.Duration) *grouper {
	return &grouper{window: window, seen: map[string]string{}}
}

type admission int

const (
	admitNew       admission = iota // start an investigation
	admitGrouped                    // a different alert joining an open investigation: one row, a page saved
	admitDuplicate                  // the same incident delivered again (Pub/Sub is at-least-once): no row
)

// admit returns the run ID an alert belongs to and what to do with it.
func (g *grouper) admit(incidentID string, now time.Time) (string, admission) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if run, ok := g.seen[incidentID]; ok {
		return run, admitDuplicate
	}
	if g.lastID != "" && now.Sub(g.last) < g.window {
		g.seen[incidentID] = g.lastID
		return g.lastID, admitGrouped
	}
	run := fmt.Sprintf("run_%s_%s", now.UTC().Format("20060102T150405"), incidentID[:min(8, len(incidentID))])
	g.seen[incidentID], g.last, g.lastID = run, now, run
	return run, admitNew
}

// runRow is one BigQuery lantern.runs row (deploy/terraform/runs_schema.json).
type runRow struct {
	RunID            string          `json:"run_id"`
	Trigger          string          `json:"trigger"`
	AlertID          string          `json:"alert_id"`
	AlertName        string          `json:"alert_name"`
	AlertService     string          `json:"alert_service,omitempty"`
	StartedAt        time.Time       `json:"started_at"`
	TTFHMs           int64           `json:"ttfh_ms"`
	TotalMs          int64           `json:"total_ms"`
	TopService       string          `json:"top_service,omitempty"`
	TopClass         string          `json:"top_class,omitempty"`
	TopConfidence    float64         `json:"top_confidence"`
	HypothesesJSON   json.RawMessage `json:"hypotheses_json,omitempty"`
	MitigationAction string          `json:"mitigation_action,omitempty"`
	MitigationTarget string          `json:"mitigation_target,omitempty"`
	MitigationStatus string          `json:"mitigation_status"`
	Autonomy         int             `json:"autonomy"`
	Model            string          `json:"model,omitempty"`
	InputTokens      int             `json:"input_tokens"`
	OutputTokens     int             `json:"output_tokens"`
	CostUSD          float64         `json:"cost_usd"`
	Fallback         string          `json:"fallback,omitempty"`
	Version          string          `json:"version"`
}

type sink interface {
	Write(ctx context.Context, r runRow) error
}

type alertHandler struct {
	group       *grouper
	sink        sink
	investigate func(context.Context, monitoringAlert) (graph.Result, map[string]bool, error)
	model       string
	autonomy    int
	now         func() time.Time
}

func (h *alertHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	if h.now != nil {
		now = h.now()
	}
	a, err := parseEventarc(r)
	if err != nil {
		// A malformed message will never parse; ack it (2xx) so Pub/Sub
		// doesn't redeliver it forever, and log why.
		slog.Warn("dropping event", "err", err)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if a.Incident.State != "open" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	row := runRow{Trigger: "cloud-monitoring", AlertID: a.Incident.IncidentID, AlertName: a.Incident.PolicyName,
		AlertService: a.service(), StartedAt: now, Version: buildVersion(), Model: h.model, Autonomy: h.autonomy}
	run, adm := h.group.admit(a.Incident.IncidentID, now)
	row.RunID = run
	switch adm {
	case admitDuplicate:
		// A redelivery (the first delivery outlived the ack deadline while
		// investigating). Writing a row would reuse the investigation's
		// insertId, and BigQuery's dedupe could keep this one instead.
		slog.Info("duplicate delivery", "run_id", run, "alert", a.Incident.IncidentID)
		w.WriteHeader(http.StatusOK)
		return
	case admitGrouped:
		row.MitigationStatus = "grouped"
		h.write(r.Context(), row)
		w.WriteHeader(http.StatusOK)
		return
	}
	t0 := time.Now()
	res, seen, err := h.investigate(r.Context(), a)
	row.TotalMs = time.Since(t0).Milliseconds()
	if err != nil {
		slog.Error("investigation failed", "run", run, "err", err)
		row.MitigationStatus = "failed"
		row.Fallback = "error: " + err.Error()
		h.write(r.Context(), row)
		// 200: a retry would re-run a failed investigation on the same data;
		// the failure is recorded instead.
		w.WriteHeader(http.StatusOK)
		return
	}
	inv := toInvestigation(res, seen)
	row.TTFHMs = res.FirstHypAt.Milliseconds()
	if len(inv.Hypotheses) > 0 {
		top := inv.Hypotheses[0]
		row.TopService, row.TopClass, row.TopConfidence = top.Service, string(top.Class), top.Confidence
	}
	row.HypothesesJSON, _ = json.Marshal(inv.Hypotheses)
	if m := res.Mitigation; m != nil {
		row.MitigationAction, row.MitigationTarget, row.MitigationStatus = string(m.Action), m.Target, m.Status
	}
	row.InputTokens, row.OutputTokens, row.CostUSD, row.Fallback = inv.InputTokens, inv.OutputTokens, inv.CostUSD, inv.Fallback
	h.write(r.Context(), row)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(row)
}

func (h *alertHandler) write(ctx context.Context, row runRow) {
	// Always log the row: Cloud Logging keeps it even if BigQuery is down.
	slog.Info("run", "run_id", row.RunID, "alert", row.AlertName, "status", row.MitigationStatus,
		"top", row.TopService+"/"+row.TopClass, "total_ms", row.TotalMs, "cost_usd", row.CostUSD)
	if err := h.sink.Write(ctx, row); err != nil {
		slog.Error("run record not written", "run", row.RunID, "err", err)
	}
}

func buildVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return s.Value[:7]
			}
		}
	}
	return "dev"
}

type logSink struct{}

func (logSink) Write(context.Context, runRow) error { return nil }

// bigQuerySink streams rows with tabledata.insertAll (insertId = run ID +
// alert ID, so a redelivered write is deduplicated by BigQuery too).
type bigQuerySink struct {
	hc                      *http.Client
	project, dataset, table string
	baseURL                 string
}

func newBigQuerySink(ctx context.Context, fq string) (*bigQuerySink, error) {
	var p, d, t string
	if n, _ := fmt.Sscanf(replaceDots(fq), "%s %s %s", &p, &d, &t); n != 3 {
		return nil, fmt.Errorf("LANTERN_BQ_TABLE must be project.dataset.table, got %q", fq)
	}
	hc, err := google.DefaultClient(ctx, "https://www.googleapis.com/auth/bigquery.insertdata")
	if err != nil {
		return nil, err
	}
	return &bigQuerySink{hc: hc, project: p, dataset: d, table: t, baseURL: "https://bigquery.googleapis.com"}, nil
}

func replaceDots(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] == '.' {
			b[i] = ' '
		}
	}
	return string(b)
}

func (s *bigQuerySink) Write(ctx context.Context, r runRow) error {
	row, err := json.Marshal(r)
	if err != nil {
		return err
	}
	var m map[string]any
	_ = json.Unmarshal(row, &m)
	if h, ok := m["hypotheses_json"]; ok { // JSON columns take a string
		j, _ := json.Marshal(h)
		m["hypotheses_json"] = string(j)
	}
	body, _ := json.Marshal(map[string]any{"rows": []any{map[string]any{"insertId": r.RunID + "/" + r.AlertID, "json": m}}})
	u := fmt.Sprintf("%s/bigquery/v2/projects/%s/datasets/%s/tables/%s/insertAll", s.baseURL, s.project, s.dataset, s.table)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var res struct {
		InsertErrors []any `json:"insertErrors"`
	}
	_ = json.Unmarshal(out, &res)
	if resp.StatusCode/100 != 2 || len(res.InsertErrors) > 0 {
		return fmt.Errorf("bigquery insertAll: HTTP %d: %s", resp.StatusCode, truncateStr(string(out), 300))
	}
	return nil
}

func truncateStr(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}
