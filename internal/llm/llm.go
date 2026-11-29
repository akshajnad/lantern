// Package llm wires model roles to ADK model.LLM backends, and accounts for
// every call: dated prices, a spend ledger with a hard cap, and a response
// cache keyed by prompt hash so unchanged reruns are free (ADR-009).
package llm

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/model/openaimodel"
)

// Ref names a model for a role.
type Ref struct {
	Backend string `json:"backend"` // gemini | openai | ollama | fake
	Model   string `json:"model"`
	BaseURL string `json:"base_url,omitempty"`
	// Temperature is sent only when set: OpenAI reasoning models reject it.
	Temperature *float32 `json:"temperature,omitempty"`
	// ThinkingLevel (LOW | MEDIUM | HIGH) maps to Gemini thinking level or
	// OpenAI reasoning effort; empty leaves the model's default.
	ThinkingLevel string `json:"thinking_level,omitempty"`
}

// Config maps roles to models.
type Config struct {
	Roles map[string]Ref `json:"roles"`
}

// LoadConfig reads config/models.json.
func LoadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// Price is an effective-dated price.
type Price struct {
	Model      string  `json:"model"`
	From       string  `json:"from"`
	InputPerM  float64 `json:"input_per_m"`
	OutputPerM float64 `json:"output_per_m"`
}

// Prices resolves cost by model and date.
type Prices struct{ list []Price }

// LoadPrices reads config/prices.json.
func LoadPrices(path string) (Prices, error) {
	var f struct {
		Prices []Price `json:"prices"`
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Prices{}, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return Prices{}, err
	}
	sort.Slice(f.Prices, func(i, j int) bool { return f.Prices[i].From < f.Prices[j].From })
	return Prices{list: f.Prices}, nil
}

// Cost returns USD for a call on a given date. Unknown models are an error:
// we never silently report $0 for a paid model.
func (p Prices) Cost(modelID string, at time.Time, in, out int) (float64, error) {
	day := at.UTC().Format("2006-01-02")
	var cur *Price
	for i := range p.list {
		if p.list[i].Model == modelID && p.list[i].From <= day {
			cur = &p.list[i]
		}
	}
	if cur == nil {
		return 0, fmt.Errorf("no price for model %q on %s", modelID, day)
	}
	return float64(in)/1e6*cur.InputPerM + float64(out)/1e6*cur.OutputPerM, nil
}

// New builds an ADK model for a ref. Gemini reads GEMINI_API_KEY (or
// GOOGLE_API_KEY); OpenAI reads OPENAI_API_KEY.
func New(ctx context.Context, r Ref) (model.LLM, error) {
	switch r.Backend {
	case "gemini":
		key := os.Getenv("GEMINI_API_KEY")
		if key == "" {
			key = os.Getenv("GOOGLE_API_KEY")
		}
		if key == "" {
			return nil, errors.New("GEMINI_API_KEY is not set")
		}
		return gemini.NewModel(ctx, r.Model, &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI})
	case "openai":
		key := os.Getenv("OPENAI_API_KEY")
		if key == "" {
			return nil, errors.New("OPENAI_API_KEY is not set")
		}
		return openaimodel.NewModel(ctx, r.Model, &openaimodel.ClientConfig{APIKey: key, BaseURL: r.BaseURL})
	case "ollama":
		base := r.BaseURL
		if base == "" {
			base = "http://localhost:11434/v1"
		}
		return openaimodel.NewModel(ctx, r.Model, &openaimodel.ClientConfig{APIKey: "ollama", BaseURL: base})
	}
	return nil, fmt.Errorf("unknown backend %q", r.Backend)
}

// Usage is one call's accounting.
type Usage struct {
	Model        string    `json:"model"`
	Role         string    `json:"role"`
	InputTokens  int       `json:"input_tokens"`
	OutputTokens int       `json:"output_tokens"`
	CostUSD      float64   `json:"cost_usd"`
	Cached       bool      `json:"cached"`
	At           time.Time `json:"at"`
	Latency      int64     `json:"latency_ms"`
}

// Client generates text with accounting, caching and a spend cap.
type Client struct {
	LLM      model.LLM
	ModelID  string
	Role     string
	Prices   Prices
	CacheDir string // "" disables caching
	Ledger   string // JSONL spend ledger ("" disables)
	// MaxSpendUSD is the hard cap across the whole ledger (0 = no cap).
	MaxSpendUSD float64
	// Temperature and ThinkingLevel come from the model's Ref (see Ref).
	Temperature   *float32
	ThinkingLevel string
	// ReasoningInOutput is set for OpenAI-API backends, whose output token
	// count already includes reasoning tokens (Gemini reports them apart).
	ReasoningInOutput bool
	// JSONWordInInput is set for OpenAI: its JSON mode rejects requests whose
	// input messages (not instructions) never mention "json".
	JSONWordInInput bool
	// Retries is how many times a transient error (429/500/503, overload,
	// deadline) is retried with jittered exponential backoff (default 6).
	Retries int
	// RetryBase is the first backoff delay (default 2s, doubling, capped at 30s).
	RetryBase time.Duration
	// AttemptTimeout bounds one request (default 45s), so a hung connection
	// is retried instead of eating the caller's whole budget.
	AttemptTimeout time.Duration

	mu sync.Mutex
}

// ErrBudget means the spend cap would be exceeded.
var ErrBudget = errors.New("LLM spend cap reached (LANTERN_MAX_SPEND_USD)")

// SpendSoFar sums the ledger.
func SpendSoFar(path string) (float64, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	total := 0.0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var u Usage
		if json.Unmarshal(sc.Bytes(), &u) == nil && !u.Cached {
			total += u.CostUSD
		}
	}
	return total, sc.Err()
}

// MaxSpendFromEnv reads LANTERN_MAX_SPEND_USD.
func MaxSpendFromEnv() float64 {
	v, _ := strconv.ParseFloat(os.Getenv("LANTERN_MAX_SPEND_USD"), 64)
	return v
}

// Request is a single-turn generation.
type Request struct {
	System      string
	User        string
	JSON        bool     // ask for application/json
	MaxOutput   int32    // output token cap (budget)
	Temperature *float32 // overrides the client's (nil = the client's setting)
}

type cached struct {
	Text  string `json:"text"`
	Usage Usage  `json:"usage"`
}

func (c *Client) key(r Request) string {
	h := sha256.Sum256([]byte(c.ModelID + "\x00" + r.System + "\x00" + r.User + "\x00" + strconv.FormatBool(r.JSON)))
	return hex.EncodeToString(h[:])
}

// Generate runs one call (or returns the cached response).
func (c *Client) Generate(ctx context.Context, r Request) (string, Usage, error) {
	k := c.key(r)
	if d := os.Getenv("LANTERN_DEBUG_PROMPTS"); d != "" { // debugging prompt reproducibility
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, k+".txt"), []byte(r.System+"\n=====\n"+r.User), 0o644)
	}
	if c.CacheDir != "" {
		if b, err := os.ReadFile(filepath.Join(c.CacheDir, k+".json")); err == nil {
			var cr cached
			if json.Unmarshal(b, &cr) == nil {
				// CostUSD stays what the call costs, so reported per-investigation
				// cost doesn't depend on cache state; Cached marks it as not spent
				// (SpendSoFar skips cached entries).
				u := cr.Usage
				u.Cached, u.At = true, time.Now().UTC()
				c.log(u)
				return cr.Text, u, nil
			}
		}
	}
	if c.MaxSpendUSD > 0 && c.Ledger != "" {
		spent, err := SpendSoFar(c.Ledger)
		if err != nil {
			return "", Usage{}, err
		}
		if spent >= c.MaxSpendUSD {
			return "", Usage{}, fmt.Errorf("%w: spent $%.4f of $%.2f", ErrBudget, spent, c.MaxSpendUSD)
		}
	}
	cfg := &genai.GenerateContentConfig{Temperature: c.Temperature}
	if r.Temperature != nil {
		cfg.Temperature = r.Temperature
	}
	if c.ThinkingLevel != "" {
		cfg.ThinkingConfig = &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevel(c.ThinkingLevel)}
	}
	if r.System != "" {
		cfg.SystemInstruction = genai.NewContentFromText(r.System, genai.RoleUser)
	}
	if r.JSON {
		cfg.ResponseMIMEType = "application/json"
	}
	if r.MaxOutput > 0 {
		cfg.MaxOutputTokens = r.MaxOutput
	}
	user := r.User
	if r.JSON && c.JSONWordInInput && !strings.Contains(strings.ToLower(user), "json") {
		user += "\n\nRespond with a single JSON object."
	}
	req := &model.LLMRequest{Model: c.ModelID, Contents: []*genai.Content{genai.NewContentFromText(user, genai.RoleUser)}, Config: cfg}

	start := time.Now()
	u := Usage{Model: c.ModelID, Role: c.Role, At: start.UTC()}
	text, err := c.callWithRetry(ctx, req, &u)
	if err != nil {
		return "", u, err
	}
	u.Latency = time.Since(start).Milliseconds()
	cost, err := c.Prices.Cost(c.ModelID, start, u.InputTokens, u.OutputTokens)
	if err != nil {
		return "", u, err
	}
	u.CostUSD = cost
	c.log(u)
	if c.CacheDir != "" {
		if err := os.MkdirAll(c.CacheDir, 0o755); err == nil {
			b, _ := json.Marshal(cached{Text: text, Usage: u})
			_ = os.WriteFile(filepath.Join(c.CacheDir, k+".json"), b, 0o644)
		}
	}
	return text, u, nil
}

func (c *Client) log(u Usage) {
	if c.Ledger == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(c.Ledger), 0o755)
	f, err := os.OpenFile(c.Ledger, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(u)
	_, _ = f.Write(append(b, '\n'))
}
