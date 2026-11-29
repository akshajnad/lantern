package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/rank"
)

func eventarcRequest(t *testing.T, incidentID, state string) *http.Request {
	t.Helper()
	n := map[string]any{"version": "1.2", "incident": map[string]any{
		"incident_id": incidentID, "state": state, "started_at": 1764360000, "policy_name": "ServiceErrorRateHigh",
		"condition_name": "server error ratio > 5% (3m)", "summary": "error ratio for frontend is above the threshold",
		"metric": map[string]any{"type": "prometheus.googleapis.com/traces_span_metrics_calls_total/counter", "labels": map[string]string{"service_name": "frontend"}},
	}}
	data, _ := json.Marshal(n)
	env, _ := json.Marshal(map[string]any{"subscription": "projects/p/subscriptions/eventarc-x",
		"message": map[string]any{"data": base64.StdEncoding.EncodeToString(data), "messageId": "m1"}})
	r := httptest.NewRequest(http.MethodPost, "/alerts", strings.NewReader(string(env)))
	r.Header.Set("Ce-Type", "google.cloud.pubsub.topic.v1.messagePublished")
	return r
}

type memSink struct {
	mu   sync.Mutex
	rows []runRow
}

func (m *memSink) Write(_ context.Context, r runRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, r)
	return nil
}

func TestAlertHandlerInvestigatesOnceAndGroups(t *testing.T) {
	sink := &memSink{}
	calls := 0
	now := time.Date(2026, 11, 28, 21, 0, 0, 0, time.UTC)
	h := &alertHandler{group: newGrouper(10 * time.Minute), sink: sink, model: "gemini-3.8-flash", now: func() time.Time { return now },
		investigate: func(ctx context.Context, a monitoringAlert) (graph.Result, map[string]bool, error) {
			calls++
			if a.service() != "frontend" {
				t.Errorf("alert service %q", a.service())
			}
			return graph.Result{
				Rank:       rank.Result{Hypotheses: []rank.Hypothesis{{Service: "currencyservice", Class: label.BadRollout, Confidence: 0.8, Evidence: []string{"ev:change:abc"}}}},
				Mitigation: &graph.Mitigation{Action: label.ActRollback, Target: "deployment/currencyservice", Status: "suggested"},
				FirstHypAt: 900 * time.Millisecond,
			}, map[string]bool{"ev:change:abc": true}, nil
		}}
	serve := func(r *http.Request) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := serve(eventarcRequest(t, "0.abc123", "open")); c != http.StatusOK {
		t.Fatalf("status %d", c)
	}
	serve(eventarcRequest(t, "0.abc123", "open")) // Pub/Sub redelivery
	now = now.Add(3 * time.Minute)
	serve(eventarcRequest(t, "0.def456", "open"))   // a second page for the same incident
	serve(eventarcRequest(t, "0.abc123", "closed")) // close notifications are ignored
	if calls != 1 {
		t.Fatalf("want exactly one investigation for three pages, got %d", calls)
	}
	if len(sink.rows) != 2 {
		t.Fatalf("want 2 rows (1 investigated, 1 grouped; the redelivery writes none), got %+v", sink.rows)
	}
	ids := map[string]bool{}
	for _, r := range sink.rows {
		k := r.RunID + "/" + r.AlertID // the BigQuery insertId
		if ids[k] {
			t.Fatalf("two rows share insertId %s; BigQuery would drop one", k)
		}
		ids[k] = true
	}
	first := sink.rows[0]
	if first.TopService != "currencyservice" || first.TopClass != "bad_rollout" || first.MitigationStatus != "suggested" || first.TTFHMs != 900 {
		t.Fatalf("investigation row wrong: %+v", first)
	}
	for _, r := range sink.rows[1:] {
		if r.MitigationStatus != "grouped" || r.RunID != first.RunID {
			t.Fatalf("page not grouped into %s: %+v", first.RunID, r)
		}
	}
	now = now.Add(15 * time.Minute)
	serve(eventarcRequest(t, "0.ghi789", "open"))
	if calls != 2 {
		t.Fatal("an alert outside the grouping window should start a new investigation")
	}
}

func TestMalformedEventsAreAckedNotRetried(t *testing.T) {
	h := &alertHandler{group: newGrouper(time.Minute), sink: &memSink{}, investigate: func(context.Context, monitoringAlert) (graph.Result, map[string]bool, error) {
		t.Fatal("must not investigate garbage")
		return graph.Result{}, nil, nil
	}}
	for _, body := range []string{"not json", `{"message":{"data":"!!!"}}`, `{"message":{"data":"e30="}}`} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/alerts", strings.NewReader(body)))
		if w.Code/100 != 2 {
			t.Fatalf("%q: status %d (non-2xx makes Pub/Sub redeliver forever)", body, w.Code)
		}
	}
	r := eventarcRequest(t, "x", "open")
	r.Header.Set("Ce-Type", "google.cloud.storage.object.v1.finalized")
	if _, err := parseEventarc(r); err == nil {
		t.Fatal("wrong event type accepted")
	}
}

func TestFailedInvestigationIsRecorded(t *testing.T) {
	sink := &memSink{}
	h := &alertHandler{group: newGrouper(time.Minute), sink: sink, investigate: func(context.Context, monitoringAlert) (graph.Result, map[string]bool, error) {
		return graph.Result{}, nil, fmt.Errorf("cloud logging: HTTP 403")
	}}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, eventarcRequest(t, "0.f", "open"))
	if w.Code != http.StatusOK || len(sink.rows) != 1 || sink.rows[0].MitigationStatus != "failed" || !strings.Contains(sink.rows[0].Fallback, "403") {
		t.Fatalf("code=%d rows=%+v", w.Code, sink.rows)
	}
}

func TestBigQuerySinkInsertAll(t *testing.T) {
	var got map[string]any
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = io.WriteString(w, `{"kind":"bigquery#tableDataInsertAllResponse"}`)
	}))
	defer srv.Close()
	s := &bigQuerySink{hc: srv.Client(), project: "p", dataset: "lantern", table: "runs", baseURL: srv.URL}
	row := runRow{RunID: "run_1", AlertID: "0.a", Trigger: "cloud-monitoring", StartedAt: time.Now().UTC(), HypothesesJSON: json.RawMessage(`[{"service":"x"}]`)}
	if err := s.Write(context.Background(), row); err != nil {
		t.Fatal(err)
	}
	if path != "/bigquery/v2/projects/p/datasets/lantern/tables/runs/insertAll" {
		t.Fatalf("path %s", path)
	}
	rows := got["rows"].([]any)
	r0 := rows[0].(map[string]any)
	if r0["insertId"] != "run_1/0.a" {
		t.Fatalf("insertId %v", r0["insertId"])
	}
	if h, _ := r0["json"].(map[string]any)["hypotheses_json"].(string); h != `[{"service":"x"}]` {
		t.Fatalf("JSON column must be sent as a string, got %#v", r0["json"].(map[string]any)["hypotheses_json"])
	}
	if _, err := newBigQuerySink(context.Background(), "nodots"); err == nil {
		t.Fatal("bad table name accepted")
	}
}
