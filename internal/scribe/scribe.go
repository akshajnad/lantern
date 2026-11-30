// Package scribe writes the incident postmortem from a finished
// investigation. It documents the ranking; it doesn't make a new one. The
// LLM returns a structured draft that is validated (the root cause must be
// the ranked top hypothesis, every cited evidence ID must exist) and rendered
// to markdown here, so the prose can't drift from what was measured. If the
// LLM fails twice, a deterministic template is used instead.
package scribe

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/akshajnad/lantern/internal/graph"
	"github.com/akshajnad/lantern/internal/llm"
	"github.com/akshajnad/lantern/internal/signals"
)

// Postmortem is Scribe's output.
type Postmortem struct {
	Markdown string      `json:"markdown"`
	Cited    []string    `json:"cited"`
	Usage    []llm.Usage `json:"usage"`
	Fallback string      `json:"fallback,omitempty"` // why the template was used
	Took     time.Duration
}

// Draft is the structure the LLM fills in.
type Draft struct {
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Impact    string `json:"impact"`
	Timeline  []Beat `json:"timeline"`
	RootCause struct {
		Service     string   `json:"service"`
		Class       string   `json:"class"`
		Explanation string   `json:"explanation"`
		Evidence    []string `json:"evidence"`
	} `json:"root_cause"`
	Mitigation string   `json:"mitigation"`
	FollowUps  []string `json:"follow_ups"`
}

// Beat is one timeline entry.
type Beat struct {
	At       string   `json:"at"` // HH:MM:SS UTC
	Event    string   `json:"event"`
	Evidence []string `json:"evidence"`
}

const system = `You are writing a blameless incident postmortem for SREs from an automated investigation.
You document the investigation's conclusion; you do not change it. The root cause MUST be the RANKED #1 hypothesis exactly (same service and class).
Every timeline entry and the root cause must cite evidence IDs copied exactly from FACTS (ev:...). Never invent IDs, times, numbers or services.
Keep it short and factual: summary 2-3 sentences, 3-10 timeline entries (oldest first, times as HH:MM:SS from FACTS), 2-4 follow-ups that would prevent recurrence or speed up detection.
Respond with JSON only: {"title":"...","summary":"...","impact":"...","timeline":[{"at":"HH:MM:SS","event":"...","evidence":["ev:..."]}],"root_cause":{"service":"...","class":"...","explanation":"...","evidence":["ev:..."]},"mitigation":"...","follow_ups":["..."]}`

// Prompt renders the investigation for the LLM and returns the evidence IDs
// it shows (the only ones a draft may cite).
func Prompt(res graph.Result) (string, map[string]bool) {
	facts := slices.Clone(res.Facts.Facts)
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].Strength > facts[j].Strength })
	if len(facts) > 30 {
		facts = facts[:30]
	}
	signals.SortFacts(facts)
	known := map[string]bool{}
	var b strings.Builder
	fmt.Fprintf(&b, "FIRST PAGE: %s UTC\nPAGES: %d\n\nFACTS (oldest first):\n", res.Rank.FirstSymptom.UTC().Format("15:04:05"), res.Pages)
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
		fmt.Fprintf(&b, "- [%s] %s %s%s: %s (%s)\n", f.At.UTC().Format("15:04:05"), f.Signal, f.Service, tgt, f.Detail, strings.Join(ids, ","))
	}
	b.WriteString("\nRANKED HYPOTHESES:\n")
	for i, h := range res.Rank.Hypotheses {
		if i == 3 {
			break
		}
		for _, id := range h.Evidence {
			if !known[id] {
				// Ranked evidence the fact list above didn't show is still citable.
				known[id] = true
			}
		}
		fmt.Fprintf(&b, "%d. %s / %s confidence=%.2f evidence=%s: %s\n", i+1, h.Service, h.Class, h.Confidence, strings.Join(h.Evidence, ","), strings.Join(h.Reasons, "; "))
	}
	for _, r := range res.Rank.RuledOut {
		fmt.Fprintf(&b, "ruled out %s: %s\n", r.Service, r.Reason)
	}
	if m := res.Mitigation; m != nil {
		fmt.Fprintf(&b, "\nMITIGATION: %s %s (status: %s)\n", m.Action, m.Target, m.Status)
	}
	return b.String(), known
}

// Validate checks a draft against the ranking and the evidence shown.
func Validate(d Draft, res graph.Result, known map[string]bool) error {
	if len(res.Rank.Hypotheses) == 0 {
		return fmt.Errorf("no ranked hypothesis to document")
	}
	top := res.Rank.Hypotheses[0]
	if d.RootCause.Service != top.Service || d.RootCause.Class != string(top.Class) {
		return fmt.Errorf("root cause %s/%s is not the ranked #1 (%s/%s)", d.RootCause.Service, d.RootCause.Class, top.Service, top.Class)
	}
	if len(d.Timeline) == 0 || len(d.Timeline) > 12 {
		return fmt.Errorf("timeline has %d entries, want 1-12", len(d.Timeline))
	}
	check := func(where string, ids []string) error {
		if len(ids) == 0 {
			return fmt.Errorf("%s cites no evidence", where)
		}
		for _, id := range ids {
			if !known[id] {
				return fmt.Errorf("%s cites unknown evidence %q", where, id)
			}
		}
		return nil
	}
	if err := check("root cause", d.RootCause.Evidence); err != nil {
		return err
	}
	for i, t := range d.Timeline {
		if _, err := time.Parse("15:04:05", t.At); err != nil {
			return fmt.Errorf("timeline %d: time %q is not HH:MM:SS", i+1, t.At)
		}
		if err := check(fmt.Sprintf("timeline %d", i+1), t.Evidence); err != nil {
			return err
		}
	}
	return nil
}

// Write drafts, validates (one retry with the reason), and renders.
func Write(ctx context.Context, c *llm.Client, res graph.Result) (out Postmortem) {
	t0 := time.Now()
	// Named result: the deferred assignment must land in the returned value.
	defer func() { out.Took = time.Since(t0) }()
	if len(res.Rank.Hypotheses) == 0 {
		out.Fallback = "no ranked hypothesis"
		out.Markdown = Template(res)
		return out
	}
	prompt, known := Prompt(res)
	user := prompt
	for attempt := 1; attempt <= 2 && c != nil; attempt++ {
		text, u, err := c.Generate(ctx, llm.Request{System: system, User: user, JSON: true, MaxOutput: 1500})
		out.Usage = append(out.Usage, u)
		if err != nil {
			out.Fallback = "llm error: " + err.Error()
			break
		}
		var d Draft
		if err = json.Unmarshal([]byte(llm.StripFences(text)), &d); err == nil {
			err = Validate(d, res, known)
		}
		if err != nil {
			out.Fallback = "invalid draft: " + err.Error()
			user = prompt + "\n\nYour previous draft was rejected: " + err.Error() + "\nWrite it again as valid JSON."
			continue
		}
		out.Fallback = ""
		out.Markdown = Render(d, res)
		out.Cited = cited(d)
		return out
	}
	if c == nil {
		out.Fallback = "no model"
	}
	out.Markdown = Template(res)
	return out
}

func cited(d Draft) []string {
	ids := slices.Clone(d.RootCause.Evidence)
	for _, t := range d.Timeline {
		ids = append(ids, t.Evidence...)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Render turns a validated draft into markdown.
func Render(d Draft, res graph.Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", d.Title, d.Summary)
	if d.Impact != "" {
		fmt.Fprintf(&b, "**Impact.** %s\n\n", d.Impact)
	}
	fmt.Fprintf(&b, "## Root cause\n\n**%s / %s.** %s (%s)\n\n## Timeline (UTC)\n\n", d.RootCause.Service, d.RootCause.Class, d.RootCause.Explanation, strings.Join(d.RootCause.Evidence, ", "))
	for _, t := range d.Timeline {
		fmt.Fprintf(&b, "- **%s** %s (%s)\n", t.At, t.Event, strings.Join(t.Evidence, ", "))
	}
	if d.Mitigation != "" {
		fmt.Fprintf(&b, "\n## Mitigation\n\n%s\n", d.Mitigation)
	}
	if len(d.FollowUps) > 0 {
		b.WriteString("\n## Follow-ups\n\n")
		for _, f := range d.FollowUps {
			fmt.Fprintf(&b, "- %s\n", f)
		}
	}
	fmt.Fprintf(&b, "\n_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._\n")
	return b.String()
}

// Template is the deterministic postmortem used without (or after a failed) LLM.
func Template(res graph.Result) string {
	var b strings.Builder
	b.WriteString("# Incident postmortem (template)\n\n")
	if len(res.Rank.Hypotheses) == 0 {
		b.WriteString("The investigation produced no hypothesis.\n")
		return b.String()
	}
	top := res.Rank.Hypotheses[0]
	fmt.Fprintf(&b, "## Root cause\n\n**%s / %s** (confidence %.2f): %s (%s)\n\n## Timeline (UTC)\n\n",
		top.Service, top.Class, top.Confidence, strings.Join(top.Reasons, "; "), strings.Join(top.Evidence, ", "))
	facts := slices.Clone(res.Facts.Facts)
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].Strength > facts[j].Strength })
	if len(facts) > 8 {
		facts = facts[:8]
	}
	signals.SortFacts(facts)
	for _, f := range facts {
		ev := ""
		if len(f.Evidence) > 0 {
			ev = " (" + f.Evidence[0] + ")"
		}
		fmt.Fprintf(&b, "- **%s** %s %s: %s%s\n", f.At.UTC().Format("15:04:05"), f.Signal, f.Service, f.Detail, ev)
	}
	if m := res.Mitigation; m != nil {
		fmt.Fprintf(&b, "\n## Mitigation\n\n%s %s (%s)\n", m.Action, m.Target, m.Status)
	}
	return b.String()
}
