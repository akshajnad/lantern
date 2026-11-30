package scribe

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/llm"
	"github.com/akshajnad/lantern/internal/rank"
	"github.com/akshajnad/lantern/internal/signals"
)

var t0 = time.Date(2026, 11, 29, 23, 26, 0, 0, time.UTC)

func result() graph.Result {
	return graph.Result{
		Pages: 2,
		Facts: signals.Facts{Facts: []signals.Fact{
			{Signal: "changes.deploy", Service: "checkoutservice", At: t0, Strength: 0.9, Detail: "image v0.10.7 -> v0.10.8, env EMAIL_SERVICE_ADDR changed", Evidence: []string{"ev:change:aaa"}},
			{Signal: "logs.error_burst", Service: "checkoutservice", At: t0.Add(90 * time.Second), Strength: 0.8, Detail: "failed to send order confirmation", Evidence: []string{"ev:log:bbb"}},
			{Signal: "metrics.server_latency_up", Service: "checkoutservice", At: t0.Add(2 * time.Minute), Strength: 0.7, Detail: "p95 2.1s", Evidence: []string{"ev:metric:ccc"}},
		}},
		Rank: rank.Result{FirstSymptom: t0.Add(150 * time.Second), Hypotheses: []rank.Hypothesis{
			{Service: "checkoutservice", Class: label.BadRollout, Confidence: 0.55, Evidence: []string{"ev:change:aaa", "ev:log:bbb"}, Reasons: []string{"new version broke config"}},
			{Service: "emailservice", Class: label.DNSFailure, Confidence: 0.2, Evidence: []string{"ev:log:bbb"}},
		}},
		Mitigation: &graph.Mitigation{Action: label.ActRollback, Target: "deployment/checkoutservice", Status: "suggested"},
	}
}

const good = `{"title":"Checkout latency after checkoutservice v0.10.8","summary":"A rollout broke a dependency address.","impact":"Checkouts slowed.",
"timeline":[{"at":"23:26:00","event":"checkoutservice v0.10.8 rolled out","evidence":["ev:change:aaa"]},{"at":"23:27:30","event":"order confirmation errors","evidence":["ev:log:bbb"]}],
"root_cause":{"service":"checkoutservice","class":"bad_rollout","explanation":"EMAIL_SERVICE_ADDR changed with the new version.","evidence":["ev:change:aaa"]},
"mitigation":"Roll back deployment/checkoutservice.","follow_ups":["Validate *_ADDR values in CI"]}`

func client(replies ...string) (*llm.Client, *llm.Fake) {
	p, _ := llm.LoadPrices("../../config/prices.json")
	n := 0
	f := &llm.Fake{InputTokens: 1500, OutputTokens: 300, Reply: func(string) string {
		r := replies[min(n, len(replies)-1)]
		n++
		return r
	}}
	return &llm.Client{LLM: f, ModelID: "fake", Role: "summarizer", Prices: p}, f
}

func TestWriteRendersAValidDraft(t *testing.T) {
	c, _ := client(good)
	pm := Write(context.Background(), c, result())
	if pm.Fallback != "" {
		t.Fatalf("fallback: %s", pm.Fallback)
	}
	for _, want := range []string{"# Checkout latency", "**checkoutservice / bad_rollout.**", "- **23:26:00** checkoutservice v0.10.8 rolled out (ev:change:aaa)", "## Follow-ups"} {
		if !strings.Contains(pm.Markdown, want) {
			t.Fatalf("missing %q in:\n%s", want, pm.Markdown)
		}
	}
	if strings.Join(pm.Cited, ",") != "ev:change:aaa,ev:log:bbb" {
		t.Fatalf("cited %v", pm.Cited)
	}
	// The eval subtracts Took from the ranking's time, so it must be set.
	if pm.Took <= 0 {
		t.Fatalf("Took not recorded: %v", pm.Took)
	}
	if pm := Write(context.Background(), nil, result()); pm.Took <= 0 {
		t.Fatalf("template path: Took not recorded: %v", pm.Took)
	}
}

func TestDraftMustMatchTheRankingAndCiteRealEvidence(t *testing.T) {
	wrongCause := strings.Replace(good, `"service":"checkoutservice","class":"bad_rollout"`, `"service":"emailservice","class":"dns"`, 1)
	madeUp := strings.Replace(good, `"evidence":["ev:log:bbb"]`, `"evidence":["ev:log:zzz"]`, 1)
	for name, bad := range map[string]string{"different root cause": wrongCause, "invented evidence": madeUp, "not json": "the root cause was a rollout"} {
		c, f := client(bad, good)
		pm := Write(context.Background(), c, result())
		if pm.Fallback != "" || f.Calls.Load() != 2 {
			t.Fatalf("%s: want a rejected first draft then a valid retry, got calls=%d fallback=%q", name, f.Calls.Load(), pm.Fallback)
		}
		c, _ = client(bad)
		if pm := Write(context.Background(), c, result()); !strings.Contains(pm.Markdown, "(template)") || pm.Fallback == "" {
			t.Fatalf("%s: two bad drafts should fall back to the template, got fallback=%q", name, pm.Fallback)
		}
	}
}

func TestTemplateWithoutModelOrHypothesis(t *testing.T) {
	pm := Write(context.Background(), nil, result())
	if pm.Fallback != "no model" || !strings.Contains(pm.Markdown, "checkoutservice / bad_rollout") || !strings.Contains(pm.Markdown, "rollback deployment/checkoutservice") {
		t.Fatalf("template: %q\n%s", pm.Fallback, pm.Markdown)
	}
	empty := result()
	empty.Rank.Hypotheses = nil
	if pm := Write(context.Background(), nil, empty); !strings.Contains(pm.Markdown, "no hypothesis") {
		t.Fatalf("empty: %s", pm.Markdown)
	}
}
