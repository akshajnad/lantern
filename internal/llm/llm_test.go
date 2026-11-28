package llm

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"testing"
	"time"
)

func prices(t *testing.T) Prices {
	p, err := LoadPrices("../../config/prices.json")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDatedPrices(t *testing.T) {
	p := prices(t)
	dec, _ := p.Cost("gemini-3.8-flash", time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), 1_000_000, 1_000_000)
	jan, _ := p.Cost("gemini-3.8-flash", time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC), 1_000_000, 1_000_000)
	if math.Abs(dec-4.5) > 1e-9 || math.Abs(jan-9.0) > 1e-9 {
		t.Fatalf("dec=%v jan=%v, want 4.50 then 9.00 (price doubles 2027-01-01)", dec, jan)
	}
	if _, err := p.Cost("gemini-9-ultra", time.Now(), 1, 1); err == nil {
		t.Fatal("unknown model must error, never silently cost $0")
	}
}

func TestGenerateCachesLedgersAndCaps(t *testing.T) {
	dir := t.TempDir()
	f := &Fake{Reply: func(string) string { return `{"ok":true}` }, Thought: "let me think...", InputTokens: 10_000, OutputTokens: 1_000}
	c := &Client{LLM: f, ModelID: "gemini-3.8-flash", Role: "ranker", Prices: prices(t),
		CacheDir: filepath.Join(dir, "cache"), Ledger: filepath.Join(dir, "ledger.jsonl")}
	ctx := context.Background()
	txt, u, err := c.Generate(ctx, Request{User: "hello", JSON: true})
	if err != nil || txt != `{"ok":true}` {
		t.Fatalf("txt=%q err=%v (thought text must be dropped)", txt, err)
	}
	if u.CostUSD <= 0 || u.InputTokens != 10_000 {
		t.Fatalf("usage not accounted: %+v", u)
	}
	_, u2, _ := c.Generate(ctx, Request{User: "hello", JSON: true})
	if !u2.Cached || u2.CostUSD != 0 || f.Calls.Load() != 1 {
		t.Fatalf("second identical call should hit the cache: %+v calls=%d", u2, f.Calls.Load())
	}
	spent, _ := SpendSoFar(c.Ledger)
	if math.Abs(spent-u.CostUSD) > 1e-12 {
		t.Fatalf("ledger total %v, want %v (cached calls are free)", spent, u.CostUSD)
	}
	c.MaxSpendUSD = spent // cap reached
	if _, _, err := c.Generate(ctx, Request{User: "a new prompt"}); !errors.Is(err, ErrBudget) {
		t.Fatalf("spend cap not enforced: %v", err)
	}
	if _, _, err := c.Generate(ctx, Request{User: "hello", JSON: true}); err != nil {
		t.Fatalf("cached responses must still work past the cap: %v", err)
	}
}

func TestTransientErrorsAreRetried(t *testing.T) {
	f := &Fake{Reply: func(string) string { return "ok" }, FailFirst: 2}
	c := &Client{LLM: f, ModelID: "gemini-3.8-flash", Prices: prices(t), RetryBase: time.Millisecond}
	txt, _, err := c.Generate(context.Background(), Request{User: "x"})
	if err != nil || txt != "ok" || f.Calls.Load() != 3 {
		t.Fatalf("txt=%q err=%v calls=%d, want success on the 3rd call", txt, err, f.Calls.Load())
	}
}

func TestPermanentErrorsAreNotRetried(t *testing.T) {
	f := &Fake{Reply: func(string) string { return "ok" }, FailFirst: 5, FailWith: errors.New("Error 400, Message: API key not valid, Status: INVALID_ARGUMENT")}
	c := &Client{LLM: f, ModelID: "gemini-3.8-flash", Prices: prices(t), RetryBase: time.Millisecond}
	if _, _, err := c.Generate(context.Background(), Request{User: "x"}); err == nil || f.Calls.Load() != 1 {
		t.Fatalf("err=%v calls=%d, want one failed call", err, f.Calls.Load())
	}
}

func TestRetriesGiveUp(t *testing.T) {
	f := &Fake{Reply: func(string) string { return "ok" }, FailFirst: 100}
	c := &Client{LLM: f, ModelID: "gemini-3.8-flash", Prices: prices(t), Retries: 3, RetryBase: time.Millisecond}
	if _, _, err := c.Generate(context.Background(), Request{User: "x"}); err == nil || f.Calls.Load() != 4 {
		t.Fatalf("err=%v calls=%d, want 4 attempts then failure", err, f.Calls.Load())
	}
}

func TestHungAttemptIsRetried(t *testing.T) {
	f := &Fake{Reply: func(string) string { return "ok" }, Hang: true}
	c := &Client{LLM: f, ModelID: "gemini-3.8-flash", Prices: prices(t), Retries: 2, RetryBase: time.Millisecond, AttemptTimeout: 20 * time.Millisecond}
	start := time.Now()
	_, _, err := c.Generate(context.Background(), Request{User: "x"})
	if err == nil || f.Calls.Load() != 3 || time.Since(start) > 2*time.Second {
		t.Fatalf("err=%v calls=%d took=%s, want 3 timed-out attempts", err, f.Calls.Load(), time.Since(start))
	}
}

func TestDailyQuotaIsNotRetried(t *testing.T) {
	f := &Fake{Reply: func(string) string { return "ok" }, FailFirst: 5, FailWith: errors.New("Error 429, Message: You exceeded your current quota ... quotaId: GenerateRequestsPerDayPerProjectPerModel-FreeTier, Status: RESOURCE_EXHAUSTED")}
	c := &Client{LLM: f, ModelID: "gemini-3.8-flash", Prices: prices(t), RetryBase: time.Millisecond}
	if _, _, err := c.Generate(context.Background(), Request{User: "x"}); err == nil || f.Calls.Load() != 1 {
		t.Fatalf("err=%v calls=%d, want fail-fast on a daily quota", err, f.Calls.Load())
	}
}
