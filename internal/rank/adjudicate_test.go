package rank

import (
	"context"
	"fmt"
	"github.com/akshajnad/lantern/internal/chaos/label"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/llm"
	"github.com/akshajnad/lantern/internal/signals"
)

func facts() signals.Facts {
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	return signals.Facts{Now: now, Facts: []signals.Fact{
		{Signal: signals.SigChangeEnv, Service: "frontend", At: now.Add(-3 * time.Minute), Strength: 1, Detail: "env CART_SERVICE_ADDR changed", Evidence: []string{"ev:change:aaa"}},
		{Signal: signals.SigClientErrors, Service: "frontend", Target: "cartservice", At: now.Add(-2 * time.Minute), Strength: 1, Detail: "frontend -> cart fail 100%", Evidence: []string{"ev:metric:bbb"}},
		{Signal: signals.SigAlert, Service: "frontend", At: now.Add(-time.Minute), Strength: 1, Detail: "ServiceErrorRateHigh", Evidence: []string{"ev:alert:ccc"}, Values: map[string]float64{"firing": 1}},
	}}
}

func client(t *testing.T, reply func(int, string) string) (*llm.Client, *atomic.Int32) {
	t.Helper()
	p, err := llm.LoadPrices("../../config/prices.json")
	if err != nil {
		t.Fatal(err)
	}
	var n atomic.Int32
	f := &llm.Fake{Reply: func(prompt string) string { return reply(int(n.Add(1)), prompt) }, InputTokens: 2000, OutputTokens: 200}
	return &llm.Client{LLM: f, ModelID: "fake", Role: "ranker", Prices: p}, &n
}

var svcs = []string{"frontend", "cartservice", "checkoutservice"}

func TestAdjudicateAcceptsValidAnswer(t *testing.T) {
	fs := facts()
	rules := Rules(fs, svcs)
	c, _ := client(t, func(int, string) string {
		return "```json\n" + `{"hypotheses":[{"service":"frontend","class":"config_drift","confidence":0.8,"evidence":["ev:change:aaa","ev:metric:bbb"],"why":"edited addr"},{"service":"cartservice","class":"dep_latency","confidence":0.1,"evidence":["ev:metric:bbb"],"why":"x"}],"ruled_out":[{"service":"checkoutservice","reason":"no symptoms"}]}` + "\n```"
	})
	a := Adjudicate(context.Background(), c, fs, rules, svcs, AdjudicateOptions{RequireCitations: true})
	if a.Fallback != "" || a.Attempts != 1 {
		t.Fatalf("valid answer rejected: %s", a.Fallback)
	}
	h := a.Result.Hypotheses
	if h[0].Service != "frontend" || h[0].Class != "config_drift" || h[1].Service != "cartservice" || len(a.Cited) != 3 {
		t.Fatalf("unexpected ranking %+v cited=%v", h[:2], a.Cited)
	}
	if len(a.Result.RuledOut) != 1 || len(a.Usage) != 1 {
		t.Fatal("ruled_out or usage missing")
	}
}

func TestAdjudicateRetriesOnInventedEvidence(t *testing.T) {
	fs := facts()
	c, n := client(t, func(call int, prompt string) string {
		if call == 1 {
			return `{"hypotheses":[{"service":"frontend","class":"config_drift","confidence":0.9,"evidence":["ev:log:madeup"],"why":"x"}]}`
		}
		if !strings.Contains(prompt, "not in FACTS") || !strings.Contains(prompt, "previous answer was rejected") {
			return `{}`
		}
		return `{"hypotheses":[{"service":"frontend","class":"config_drift","confidence":0.9,"evidence":["ev:change:aaa"],"why":"x"}]}`
	})
	a := Adjudicate(context.Background(), c, fs, Rules(fs, svcs), svcs, AdjudicateOptions{RequireCitations: true})
	if a.Fallback != "" || a.Attempts != 2 || n.Load() != 2 {
		t.Fatalf("want success on retry: fallback=%q attempts=%d calls=%d", a.Fallback, a.Attempts, n.Load())
	}
}

func TestAdjudicateFallsBackToRules(t *testing.T) {
	fs := facts()
	rules := Rules(fs, svcs)
	c, _ := client(t, func(int, string) string { return "I think it's DNS." })
	a := Adjudicate(context.Background(), c, fs, rules, svcs, AdjudicateOptions{RequireCitations: true})
	if a.Fallback == "" || a.Attempts != 2 || a.Result.Hypotheses[0].Service != rules.Hypotheses[0].Service || a.Result.Hypotheses[0].Class != rules.Hypotheses[0].Class {
		t.Fatalf("expected fallback to rules after 2 attempts: %+v", a)
	}
}

func TestCitationAblationAcceptsUncited(t *testing.T) {
	fs := facts()
	c, _ := client(t, func(int, string) string {
		return `{"hypotheses":[{"service":"frontend","class":"config_drift","confidence":0.9,"evidence":[],"why":"x"}]}`
	})
	if a := Adjudicate(context.Background(), c, fs, Rules(fs, svcs), svcs, AdjudicateOptions{RequireCitations: false}); a.Fallback != "" {
		t.Fatalf("ablation should accept uncited: %s", a.Fallback)
	}
	if a := Adjudicate(context.Background(), c, fs, Rules(fs, svcs), svcs, AdjudicateOptions{RequireCitations: true}); a.Fallback == "" {
		t.Fatal("citations required but uncited answer accepted")
	}
}

func TestPromptOnlyExposesKnownIDsAndIsDeterministic(t *testing.T) {
	fs := facts()
	r := Rules(fs, svcs)
	p1, known := Prompt(fs, r, svcs, AdjudicateOptions{})
	p2, _ := Prompt(fs, r, svcs, AdjudicateOptions{})
	if p1 != p2 {
		t.Fatal("prompt not deterministic (breaks the response cache)")
	}
	for _, id := range regexp.MustCompile(`ev:[a-z]+:[a-z0-9]+`).FindAllString(p1, -1) {
		if !known[id] {
			t.Fatalf("prompt shows %s but it is not in the known set", id)
		}
	}
	if !strings.Contains(p1, fmt.Sprintf("NOW: %s", fs.Now.Format("15:04:05"))) {
		t.Fatal("prompt missing clock")
	}
}

func TestNoCitationAblationChangesThePrompt(t *testing.T) {
	with, without := systemPrompt(true), systemPrompt(false)
	if !strings.Contains(with, citationRule) {
		t.Fatal("citation rule missing from the normal prompt")
	}
	if strings.Contains(without, "MUST cite") || strings.Contains(without, `"evidence"`) {
		t.Fatalf("ablation prompt still asks for citations:\n%s", without)
	}
}

func TestPromptWithoutPrecedentsIsUnchanged(t *testing.T) {
	fs := signals.Facts{Now: time.Unix(1000, 0), Facts: []signals.Fact{{Signal: "logs.error_burst", Service: "frontend", At: time.Unix(900, 0), Strength: 0.9, Detail: "x", Evidence: []string{"ev:log:1"}}}}
	plain, _ := Prompt(fs, Result{}, []string{"frontend"}, AdjudicateOptions{})
	with, _ := Prompt(fs, Result{}, []string{"frontend"}, AdjudicateOptions{Precedents: []Precedent{{Service: "cartservice", Class: label.OOMKill, Similarity: 0.7, Shared: []string{"metrics.restarts@cartservice"}}}})
	if !strings.HasPrefix(with, plain) || !strings.Contains(with, "root cause cartservice / oom") {
		t.Fatalf("precedents must only append a block:\n%s", with)
	}
	if strings.Contains(plain, "SIMILAR PAST") {
		t.Fatal("no historian should leave the prompt (and its cache key) unchanged")
	}
}
