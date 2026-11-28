// Package rank turns signal facts into ranked root-cause hypotheses.
//
// Rules is the deterministic ranker. It is both the first stage of Lantern's
// ranker (the LLM adjudicates its top candidates) and the rules-only
// baseline (b). It scores every (service, fault class) candidate from the
// class's characteristic evidence, weights changes by temporal precedence
// relative to the first symptom, and explains what it ruled out.
package rank

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/signals"
)

// Hypothesis is one candidate root cause.
type Hypothesis struct {
	Service    string           `json:"service"`
	Class      label.FaultClass `json:"class"`
	Score      float64          `json:"score"`
	Confidence float64          `json:"confidence"`
	Evidence   []string         `json:"evidence"`
	Reasons    []string         `json:"reasons"`
}

// RuledOut explains why a plausible-looking candidate was rejected.
type RuledOut struct {
	Service string `json:"service"`
	What    string `json:"what"`
	Reason  string `json:"reason"`
}

// Result is the ranker output.
type Result struct {
	FirstSymptom time.Time    `json:"first_symptom"`
	Hypotheses   []Hypothesis `json:"hypotheses"`
	RuledOut     []RuledOut   `json:"ruled_out"`
}

var rateLimitMsg = regexp.MustCompile(`(?i)rate limit|quota|resource ?exhausted|ResourceExhausted|too many requests|\b429\b`)

type index struct {
	facts []signals.Fact
	first time.Time
}

func newIndex(fs signals.Facts) *index {
	ix := &index{facts: fs.Facts}
	// Anchor on alerts still firing now: a resolved alert belongs to an
	// earlier, already-mitigated problem.
	for _, f := range fs.Facts {
		if f.Signal == signals.SigAlert && f.Values["firing"] == 1 && (ix.first.IsZero() || f.At.Before(ix.first)) {
			ix.first = f.At
		}
	}
	if ix.first.IsZero() {
		ix.first = fs.Now
	}
	// Metric facts don't all carry a precise onset, so only the page itself
	// anchors time; precedence() allows for the fault starting minutes earlier.
	return ix
}

// best returns the strongest fact matching pred, or nil.
func (ix *index) best(pred func(signals.Fact) bool) *signals.Fact {
	var b *signals.Fact
	for i := range ix.facts {
		f := &ix.facts[i]
		if pred(*f) && (b == nil || f.Strength > b.Strength) {
			b = f
		}
	}
	return b
}

// precedence weights a change by how closely it precedes the first symptom:
// 1.0 within 6 minutes before, decaying with a 4-minute half-life beyond that,
// and 0.3 if it came after the first symptom (it may be a reaction to it).
func (ix *index) precedence(t time.Time) float64 {
	lead := ix.first.Sub(t)
	switch {
	case lead < -30*time.Second:
		return 0.3
	case lead <= 6*time.Minute:
		return 1
	default:
		return math.Pow(0.5, (lead-6*time.Minute).Minutes()/4)
	}
}

// change finds the most relevant change of a signal on a service.
func (ix *index) change(sig, svc string) (float64, *signals.Fact) {
	var bestW float64
	var bf *signals.Fact
	for i := range ix.facts {
		f := &ix.facts[i]
		if f.Signal == sig && f.Service == svc {
			if w := ix.precedence(f.At); w > bestW {
				bestW, bf = w, f
			}
		}
	}
	return bestW, bf
}

// sameChange reports whether two change facts came from one change event.
func sameChange(a, b *signals.Fact) bool {
	return a != nil && b != nil && a.Evidence[0] == b.Evidence[0]
}

// impactOn: how strongly callers see X failing or slow (X as a callee).
func (ix *index) impactOn(x string) (float64, []string) {
	s, ids := 0.0, []string{}
	for _, f := range ix.facts {
		hit := false
		switch f.Signal {
		case signals.SigClientErrors, signals.SigClientLatency, signals.SigSpanErrors:
			hit = f.Target == x
		case signals.SigServerErrors, signals.SigServerLatency, signals.SigRestarts, signals.SigUnavailable, signals.SigOOMKilled, signals.SigThrottled:
			hit = f.Service == x
		}
		if hit {
			s = math.Max(s, f.Strength)
			ids = append(ids, f.Evidence...)
		}
	}
	return s, ids
}

// outbound: X itself failing to reach its dependencies (X as a caller).
func (ix *index) outbound(x string) (float64, []string) {
	s, ids := 0.0, []string{}
	for _, f := range ix.facts {
		if (f.Signal == signals.SigClientErrors || f.Signal == signals.SigSpanErrors || f.Signal == signals.SigNewErrorLogs) && f.Service == x {
			s = math.Max(s, f.Strength)
			ids = append(ids, f.Evidence...)
		}
		// Callers of X failing on X also counts: X is the broken hop.
		if (f.Signal == signals.SigClientErrors || f.Signal == signals.SigSpanErrors) && f.Target == x {
			s = math.Max(s, 0.8*f.Strength)
			ids = append(ids, f.Evidence...)
		}
	}
	return s, ids
}

type cand struct {
	h   Hypothesis
	ids map[string]bool
}

func (c *cand) add(w float64, reason string, ids ...string) {
	if w <= 0 {
		return
	}
	c.h.Score += w
	c.h.Reasons = append(c.h.Reasons, fmt.Sprintf("+%.2f %s", w, reason))
	for _, id := range ids {
		if id != "" && !c.ids[id] {
			c.ids[id] = true
			c.h.Evidence = append(c.h.Evidence, id)
		}
	}
}

func ids(f *signals.Fact) []string {
	if f == nil {
		return nil
	}
	return f.Evidence
}

// Rules ranks candidates. services is the set of known service names.
func Rules(fs signals.Facts, services []string) Result {
	ix := newIndex(fs)
	res := Result{FirstSymptom: ix.first}
	var cands []*cand
	newCand := func(svc string, c label.FaultClass) *cand {
		x := &cand{h: Hypothesis{Service: svc, Class: c}, ids: map[string]bool{}}
		cands = append(cands, x)
		return x
	}
	for _, x := range services {
		// bad_rollout: a version bump that also changed config, with X's
		// outbound calls now failing.
		if wi, img := ix.change(signals.SigChangeImage, x); img != nil {
			we, env := ix.change(signals.SigChangeEnv, x)
			c := newCand(x, label.BadRollout)
			if sameChange(img, env) {
				c.add(0.45*math.Min(wi, we), "new version of "+x+" shipped with a config change", ids(img)...)
			} else {
				c.add(0.15*wi, "new version of "+x+" (image only)", ids(img)...)
			}
			o, oid := ix.outbound(x)
			c.add(0.4*o*wi, x+"'s calls fail after the rollout", oid...)
		}
		// config_drift: env edited without a new version.
		if we, env := ix.change(signals.SigChangeEnv, x); env != nil {
			_, img := ix.change(signals.SigChangeImage, x)
			if !sameChange(img, env) {
				c := newCand(x, label.ConfigDrift)
				c.add(0.45*we, "configuration of "+x+" edited without a new version", ids(env)...)
				o, oid := ix.outbound(x)
				c.add(0.4*o*we, x+"'s calls fail after the edit", oid...)
			}
		}
		// oom
		{
			c := newCand(x, label.OOMKill)
			oom := ix.best(func(f signals.Fact) bool { return f.Signal == signals.SigOOMKilled && f.Service == x })
			c.add(0.4*str(oom), x+" containers OOMKilled", ids(oom)...)
			rs := ix.best(func(f signals.Fact) bool { return f.Signal == signals.SigRestarts && f.Service == x })
			c.add(0.15*str(rs), x+" restarting", ids(rs)...)
			if wm, mem := ix.change(signals.SigChangeMemoryLimit, x); mem != nil && (oom != nil || rs != nil) {
				c.add(0.3*wm, "memory limit of "+x+" changed", ids(mem)...)
			}
			nl := ix.best(func(f signals.Fact) bool { return f.Signal == signals.SigMemoryNearLimit && f.Service == x })
			c.add(0.15*str(nl), x+" memory at its limit", ids(nl)...)
		}
		// cpu_throttle
		{
			c := newCand(x, label.CPUThrottle)
			th := ix.best(func(f signals.Fact) bool { return f.Signal == signals.SigThrottled && f.Service == x })
			c.add(0.25+0.15*str(th), x+" CPU-throttled", ids(th)...)
			if th == nil {
				c.h.Score, c.h.Reasons, c.h.Evidence = 0, nil, nil
			}
			if wc, cpu := ix.change(signals.SigChangeCPULimit, x); cpu != nil {
				c.add(0.35*wc, "CPU limit of "+x+" changed", ids(cpu)...)
			}
			lat := ix.best(func(f signals.Fact) bool {
				return (f.Signal == signals.SigServerLatency && f.Service == x) || (f.Signal == signals.SigClientLatency && f.Target == x)
			})
			c.add(0.2*str(lat), x+" slower", ids(lat)...)
		}
		// dep_latency: callers see X slow; no change on X explains it.
		{
			c := newCand(x, label.DepLatency)
			// A throttled caller inflates its own client-side latency to every
			// callee, so latency seen only by throttled callers doesn't count.
			cl := ix.best(func(f signals.Fact) bool {
				if f.Signal != signals.SigClientLatency || f.Target != x {
					return false
				}
				return ix.best(func(g signals.Fact) bool { return g.Signal == signals.SigThrottled && g.Service == f.Service }) == nil
			})
			c.add(0.55*str(cl), "callers see "+x+" slow", ids(cl)...)
			if cl != nil {
				th := ix.best(func(f signals.Fact) bool { return f.Signal == signals.SigThrottled && f.Service == x })
				wc, cpu := ix.change(signals.SigChangeCPULimit, x)
				if th == nil && (cpu == nil || wc < 0.3) {
					c.add(0.2, "no throttling or resource change on "+x)
				}
			}
		}
		// rate_limit: callers get quota errors from X.
		{
			c := newCand(x, label.RateLimit)
			// Attribute quota errors to the callee: the span's target, or for
			// untargeted log lines the service the error message names.
			rl := ix.best(func(f signals.Fact) bool {
				if !rateLimitMsg.MatchString(f.Detail) {
					return false
				}
				switch f.Signal {
				case signals.SigSpanErrors:
					return f.Target == x
				case signals.SigNewErrorLogs:
					return strings.Contains(strings.ToLower(f.Detail), "exceeded: "+x)
				}
				return false
			})
			c.add(0.6*str(rl)+0.1*b2f(rl != nil), "calls to "+x+" rejected with quota errors", ids(rl)...)
			if rl != nil {
				ce := ix.best(func(f signals.Fact) bool { return f.Signal == signals.SigClientErrors && f.Target == x })
				c.add(0.2*str(ce), "client error ratio to "+x+" up", ids(ce)...)
			}
		}
		// dns: CoreDNS edited for X's name, and callers can't reach X.
		{
			c := newCand(x, label.DNSFailure)
			var dnsW float64
			var dnsF *signals.Fact
			for i := range ix.facts {
				f := &ix.facts[i]
				if f.Signal == signals.SigChangeConfigMap && f.Service == "kube-system/coredns" && f.Target == x && strings.Contains(f.Detail, ": +") {
					if w := ix.precedence(f.At); w > dnsW {
						dnsW, dnsF = w, f
					}
				}
			}
			c.add(0.5*dnsW, "CoreDNS config changed for "+x, ids(dnsF)...)
			if dnsF != nil {
				o, oid := ix.impactOn(x)
				c.add(0.35*o, "callers can't reach "+x, oid...)
			}
		}
	}
	// tls_expired: the edge certificate Secret changed and users stopped arriving.
	{
		c := newCand("frontend-edge", label.TLSExpired)
		var sw float64
		var sf *signals.Fact
		for i := range ix.facts {
			f := &ix.facts[i]
			if f.Signal == signals.SigChangeSecret && strings.HasSuffix(f.Service, "/edge-tls") {
				if w := ix.precedence(f.At); w > sw {
					sw, sf = w, f
				}
			}
		}
		c.add(0.45*sw, "edge TLS Secret changed", ids(sf)...)
		drop := ix.best(func(f signals.Fact) bool {
			return f.Signal == signals.SigTrafficDrop || (f.Signal == signals.SigAlert && strings.Contains(f.Detail, "FrontendTrafficDrop"))
		})
		c.add(0.3*str(drop), "traffic to the frontend dropped", ids(drop)...)
		ce := ix.best(func(f signals.Fact) bool { return f.Signal == signals.SigCertErrorLogs })
		c.add(0.25*str(ce), "certificate errors in client logs", ids(ce)...)
	}

	for _, c := range cands {
		if c.h.Score > 0.05 {
			res.Hypotheses = append(res.Hypotheses, c.h)
		}
	}
	sort.SliceStable(res.Hypotheses, func(i, j int) bool { return res.Hypotheses[i].Score > res.Hypotheses[j].Score })
	calibrate(res.Hypotheses)
	res.RuledOut = ruledOut(ix, res.Hypotheses)
	if len(res.Hypotheses) > 10 {
		res.Hypotheses = res.Hypotheses[:10]
	}
	return res
}

// calibrate turns scores into confidences that sum to at most 1, with an
// explicit share left for "something else".
func calibrate(hs []Hypothesis) {
	total := 0.15 // mass reserved for causes outside the candidate set
	for _, h := range hs {
		total += h.Score * h.Score
	}
	for i := range hs {
		hs[i].Confidence = math.Round(1000*hs[i].Score*hs[i].Score/total) / 1000
	}
}

// ruledOut explains changes that look suspicious but don't fit.
func ruledOut(ix *index, hs []Hypothesis) []RuledOut {
	top := map[string]bool{}
	for i, h := range hs {
		if i < 3 {
			top[h.Service] = true
		}
	}
	var out []RuledOut
	seen := map[string]bool{}
	for _, f := range ix.facts {
		if !strings.HasPrefix(f.Signal, "changes.") || top[f.Service] || seen[f.Service+f.Signal] {
			continue
		}
		seen[f.Service+f.Signal] = true
		w := ix.precedence(f.At)
		var reason string
		switch {
		case w < 0.3:
			reason = fmt.Sprintf("changed %s before the first symptom; too early to explain it", ix.first.Sub(f.At).Round(time.Second))
		default:
			o, _ := ix.outbound(f.Service)
			im, _ := ix.impactOn(f.Service)
			if o < 0.1 && im < 0.1 {
				reason = "recent change, but " + f.Service + " shows no symptoms and its calls succeed"
			} else {
				reason = "recent change, but the evidence fits a stronger candidate better"
			}
		}
		out = append(out, RuledOut{Service: f.Service, What: f.Detail, Reason: reason})
	}
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

func str(f *signals.Fact) float64 {
	if f == nil {
		return 0
	}
	return f.Strength
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
