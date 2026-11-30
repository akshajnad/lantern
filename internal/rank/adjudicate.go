package rank

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/llm"
	"github.com/akshajnad/lantern/internal/signals"
)

// AdjudicateOptions configures the LLM step.
type AdjudicateOptions struct {
	// RequireCitations rejects hypotheses that cite no (or unknown)
	// evidence IDs. Disabled only for the "no citation requirement" ablation.
	RequireCitations bool
	MaxFacts         int // facts shown to the model (default 45)
	MaxCandidates    int // rules candidates shown (default 6)
	// Precedents are similar resolved incidents from the Historian (empty =
	// no historian; the prompt is then byte-identical to before).
	Precedents []Precedent
}

// Precedent is a similar past incident recalled by the Historian.
type Precedent struct {
	Service    string           `json:"service"`
	Class      label.FaultClass `json:"class"`
	Similarity float64          `json:"similarity"`
	Shared     []string         `json:"shared"` // most specific shared signals
}

// Adjudication is the LLM ranker's output plus its accounting.
type Adjudication struct {
	Result   Result      `json:"result"`
	Cited    []string    `json:"cited"`
	Usage    []llm.Usage `json:"usage"`
	Attempts int         `json:"attempts"`
	Fallback string      `json:"fallback,omitempty"` // why rules were used instead
}

type llmHypothesis struct {
	Service    string   `json:"service"`
	Class      string   `json:"class"`
	Confidence float64  `json:"confidence"`
	Evidence   []string `json:"evidence"`
	Why        string   `json:"why"`
}

type llmAnswer struct {
	Hypotheses []llmHypothesis `json:"hypotheses"`
	RuledOut   []struct {
		Service string `json:"service"`
		Reason  string `json:"reason"`
	} `json:"ruled_out"`
}

const adjudicatorSystem = `You are an SRE incident investigator. You receive FACTS (observations with evidence IDs) and CANDIDATES (scored by a rules engine) about one incident in a Kubernetes microservices app.
Rank the most likely root causes. A root cause is a (service, fault class) pair where the fault was introduced, which is often NOT where symptoms appear: follow the call graph from symptoms back to the origin.
Fault classes:
- bad_rollout: a new version (image change) that also broke config; that service's calls fail.
- config_drift: config edited without a new version; that service's calls fail.
- oom: memory limit too low; restarts / OOMKilled / allocation failures.
- cpu_throttle: CPU limit too low; throttling and latency in that service.
- dep_latency: a dependency is slow while nothing changed on it; callers see high client latency.
- rate_limit: a service rejects calls with quota / RESOURCE_EXHAUSTED errors.
- dns: DNS for a service name changed; callers can't reach it.
- tls_expired: the edge TLS certificate is invalid; users can't connect (target service: frontend-edge).
Rules:
- Benign version bumps (image only, no config change, no downstream failures) and changes long before the first symptom are usually NOT the cause.
- Every hypothesis MUST cite evidence IDs copied exactly from FACTS (ev:...). Never invent IDs.
- Return 1 to 5 hypotheses, most likely first, with confidence in [0,1] (sum <= 1).
Respond with JSON only: {"hypotheses":[{"service":"...","class":"...","confidence":0.0,"evidence":["ev:..."],"why":"one sentence"}],"ruled_out":[{"service":"...","reason":"..."}]}`

const citationRule = "- Every hypothesis MUST cite evidence IDs copied exactly from FACTS (ev:...). Never invent IDs.\n"

// systemPrompt is the adjudicator's instructions. The "no citation
// requirement" ablation removes the citation rule from the prompt as well as
// from validation, so it measures what the requirement itself buys.
func systemPrompt(requireCitations bool) string {
	if requireCitations {
		return adjudicatorSystem
	}
	return strings.Replace(strings.Replace(adjudicatorSystem, citationRule, "", 1),
		`"evidence":["ev:..."],`, "", 1)
}

// Prompt renders the adjudicator input. It is deterministic for identical
// inputs, so the response cache makes reruns free.
func Prompt(fs signals.Facts, rules Result, services []string, opt AdjudicateOptions) (string, map[string]bool) {
	maxFacts, maxCands := opt.MaxFacts, opt.MaxCandidates
	if maxFacts <= 0 {
		maxFacts = 45
	}
	if maxCands <= 0 {
		maxCands = 6
	}
	facts := slices.Clone(fs.Facts)
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].Strength > facts[j].Strength }) // input order is already total (signals.All)
	if len(facts) > maxFacts {
		facts = facts[:maxFacts]
	}
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].At.Before(facts[j].At) })
	known := map[string]bool{}
	var b strings.Builder
	fmt.Fprintf(&b, "NOW: %s\nFIRST PAGE: %s\nSERVICES: %s\n\nFACTS (oldest first):\n", fs.Now.Format("15:04:05"), rules.FirstSymptom.Format("15:04:05"), strings.Join(services, ", "))
	for _, f := range facts {
		ids := f.Evidence
		if len(ids) > 2 {
			ids = ids[:2]
		}
		for _, id := range ids {
			known[id] = true
		}
		tgt := ""
		if f.Target != "" {
			tgt = " -> " + f.Target
		}
		fmt.Fprintf(&b, "- [%s] %s %s%s: %s (%s)\n", f.At.Format("15:04:05"), f.Signal, f.Service, tgt, f.Detail, strings.Join(ids, ","))
	}
	b.WriteString("\nCANDIDATES (rules engine, best first):\n")
	for i, h := range rules.Hypotheses {
		if i >= maxCands {
			break
		}
		fmt.Fprintf(&b, "%d. %s / %s score=%.2f: %s\n", i+1, h.Service, h.Class, h.Score, strings.Join(h.Reasons, "; "))
	}
	if len(opt.Precedents) > 0 {
		b.WriteString("\nSIMILAR PAST INCIDENTS (memory of resolved incidents; similar symptoms can have different causes, so weigh them against FACTS and never cite them as evidence):\n")
		for i, p := range opt.Precedents {
			fmt.Fprintf(&b, "%d. similarity %.2f: root cause %s / %s; shared signals: %s\n", i+1, p.Similarity, p.Service, p.Class, strings.Join(p.Shared, ", "))
		}
	}
	return b.String(), known
}

// Validate checks an answer against the known services, classes and IDs.
func Validate(a llmAnswer, services []string, known map[string]bool, requireCitations bool) error {
	if len(a.Hypotheses) == 0 {
		return fmt.Errorf("no hypotheses")
	}
	svc := map[string]bool{"frontend-edge": true}
	for _, s := range services {
		svc[s] = true
	}
	var errs []string
	for i, h := range a.Hypotheses {
		if !svc[h.Service] {
			errs = append(errs, fmt.Sprintf("hypothesis %d: unknown service %q", i+1, h.Service))
		}
		if !label.FaultClass(h.Class).Valid() {
			errs = append(errs, fmt.Sprintf("hypothesis %d: unknown class %q", i+1, h.Class))
		}
		if requireCitations {
			if len(h.Evidence) == 0 {
				errs = append(errs, fmt.Sprintf("hypothesis %d cites no evidence", i+1))
			}
			for _, id := range h.Evidence {
				if !known[id] {
					errs = append(errs, fmt.Sprintf("hypothesis %d cites %q, which is not in FACTS", i+1, id))
				}
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func parseAnswer(text string) (llmAnswer, error) {
	var a llmAnswer
	err := json.Unmarshal([]byte(llm.StripFences(text)), &a)
	return a, err
}

// Adjudicate asks the LLM to rank root causes, validates the answer, retries
// once with the validation error, and falls back to the rules ranking.
func Adjudicate(ctx context.Context, c *llm.Client, fs signals.Facts, rules Result, services []string, opt AdjudicateOptions) Adjudication {
	prompt, known := Prompt(fs, rules, services, opt)
	return adjudicate(ctx, c, prompt, known, services, opt.RequireCitations, rules)
}

// AdjudicateRaw runs the same validate/retry loop on an arbitrary prompt
// (used by the single-prompt baseline); the fallback is an empty ranking.
func AdjudicateRaw(ctx context.Context, c *llm.Client, prompt string, known map[string]bool, services []string, requireCitations bool) Adjudication {
	return adjudicate(ctx, c, prompt, known, services, requireCitations, Result{})
}

func adjudicate(ctx context.Context, c *llm.Client, prompt string, known map[string]bool, services []string, requireCitations bool, rules Result) Adjudication {
	out := Adjudication{Result: rules}
	user := prompt
	for attempt := 1; attempt <= 2; attempt++ {
		out.Attempts = attempt
		text, u, err := c.Generate(ctx, llm.Request{System: systemPrompt(requireCitations), User: user, JSON: true, MaxOutput: 1500})
		out.Usage = append(out.Usage, u)
		if err != nil {
			out.Fallback = "llm error: " + err.Error()
			return out
		}
		a, err := parseAnswer(text)
		if err == nil {
			err = Validate(a, services, known, requireCitations)
		}
		if err != nil {
			out.Fallback = "invalid answer: " + err.Error()
			user = prompt + "\n\nYour previous answer was rejected: " + err.Error() + "\nAnswer again with valid JSON."
			if requireCitations {
				user += " Cite only IDs from the input."
			}
			continue
		}
		out.Fallback = ""
		res := Result{FirstSymptom: rules.FirstSymptom}
		for _, h := range a.Hypotheses {
			res.Hypotheses = append(res.Hypotheses, Hypothesis{Service: h.Service, Class: label.FaultClass(h.Class),
				Score: h.Confidence, Confidence: h.Confidence, Evidence: h.Evidence, Reasons: []string{h.Why}})
			out.Cited = append(out.Cited, h.Evidence...)
		}
		for _, r := range a.RuledOut {
			res.RuledOut = append(res.RuledOut, RuledOut{Service: r.Service, Reason: r.Reason})
		}
		// Keep the rules engine's further candidates below the LLM's picks so
		// top-3 never shrinks just because the model returned fewer.
		for _, h := range rules.Hypotheses {
			if !slices.ContainsFunc(res.Hypotheses, func(x Hypothesis) bool { return x.Service == h.Service && x.Class == h.Class }) {
				h.Confidence = 0
				res.Hypotheses = append(res.Hypotheses, h)
			}
		}
		out.Result = res
		return out
	}
	return out
}
