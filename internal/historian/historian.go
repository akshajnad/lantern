// Package historian is Lantern's incident memory: given the facts of a new
// incident, it recalls resolved incidents whose symptoms looked alike and
// what their root cause was.
//
// Leakage rules (ADR-023):
//   - The index holds dev incidents only; held-out labels are never read.
//   - Recall excludes the incident being investigated (leave-one-out on dev).
//   - Similarity is TF-IDF cosine over fact signatures, so it is
//     deterministic, free, and explainable (the shared signals are shown).
package historian

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/rank"
	"github.com/akshajnad/lantern/internal/signals"
)

// Entry is one resolved incident in memory.
type Entry struct {
	IncidentID string           `json:"incident_id"`
	Service    string           `json:"service"`
	Class      label.FaultClass `json:"class"`
	Tokens     []string         `json:"tokens"`
}

// MinStrength drops weak facts from signatures (noise every incident has).
const MinStrength = 0.3

// Tokens is a fact list's signature: each fact contributes its signal, the
// signal at its service, and the signal along its edge, so "error burst at
// frontend" and "client errors frontend->cartservice" are both matchable.
func Tokens(fs signals.Facts) []string {
	set := map[string]bool{}
	for _, f := range fs.Facts {
		if f.Strength < MinStrength {
			continue
		}
		set[f.Signal] = true
		if f.Service != "" {
			set[f.Signal+"@"+f.Service] = true
			if f.Target != "" {
				set[f.Signal+"@"+f.Service+"->"+f.Target] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// Index is an immutable memory.
type Index struct {
	entries []Entry
	idf     map[string]float64
	norms   []float64
}

// New builds an index. Entries without a label class are rejected.
func New(entries []Entry) (*Index, error) {
	df := map[string]int{}
	for _, e := range entries {
		if e.Class == "" || e.Service == "" {
			return nil, fmt.Errorf("historian: entry %s has no label", e.IncidentID)
		}
		for _, t := range e.Tokens {
			df[t]++
		}
	}
	ix := &Index{entries: slices.Clone(entries), idf: map[string]float64{}}
	n := float64(len(entries))
	for t, d := range df {
		ix.idf[t] = math.Log(1 + n/float64(d))
	}
	for _, e := range ix.entries {
		ix.norms = append(ix.norms, ix.norm(e.Tokens))
	}
	return ix, nil
}

// Len is the number of incidents in memory.
func (ix *Index) Len() int { return len(ix.entries) }

func (ix *Index) weight(t string) float64 {
	if w, ok := ix.idf[t]; ok {
		return w
	}
	return math.Log(1 + float64(len(ix.entries))) // unseen in memory: rarest
}

func (ix *Index) norm(ts []string) float64 {
	var s float64
	for _, t := range ts {
		w := ix.weight(t)
		s += w * w
	}
	return math.Sqrt(s)
}

// MinSimilarity is the floor below which a past incident isn't shown.
const MinSimilarity = 0.25

// Recall returns up to k past incidents most similar to fs, never the one
// named exclude. Ties break by incident ID so results are deterministic.
func (ix *Index) Recall(fs signals.Facts, exclude string, k int) []rank.Precedent {
	q := Tokens(fs)
	qn := ix.norm(q)
	if qn == 0 {
		return nil
	}
	qs := map[string]bool{}
	for _, t := range q {
		qs[t] = true
	}
	type scored struct {
		i      int
		sim    float64
		shared []string
	}
	var cands []scored
	for i, e := range ix.entries {
		if e.IncidentID == exclude || ix.norms[i] == 0 {
			continue
		}
		var dot float64
		var shared []string
		for _, t := range e.Tokens {
			if qs[t] {
				w := ix.weight(t)
				dot += w * w
				shared = append(shared, t)
			}
		}
		sim := dot / (qn * ix.norms[i])
		if sim >= MinSimilarity {
			cands = append(cands, scored{i, sim, shared})
		}
	}
	sort.Slice(cands, func(a, b int) bool {
		if cands[a].sim != cands[b].sim {
			return cands[a].sim > cands[b].sim
		}
		return ix.entries[cands[a].i].IncidentID < ix.entries[cands[b].i].IncidentID
	})
	var out []rank.Precedent
	for _, c := range cands {
		if len(out) == k {
			break
		}
		e := ix.entries[c.i]
		// Show the most specific shared signals (rarest first).
		sort.SliceStable(c.shared, func(a, b int) bool { return ix.weight(c.shared[a]) > ix.weight(c.shared[b]) })
		if len(c.shared) > 4 {
			c.shared = c.shared[:4]
		}
		out = append(out, rank.Precedent{Service: e.Service, Class: e.Class, Similarity: math.Round(c.sim*100) / 100, Shared: c.shared})
	}
	return out
}
