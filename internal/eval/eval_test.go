package eval

import (
	"math"
	"strings"
	"testing"
	"time"

	"lantern/internal/chaos/label"
	"lantern/internal/rank"
)

func lbl(c label.FaultClass, svc string) label.Label {
	return label.Label{IncidentID: "inc_000000000001", FaultClass: c, TargetService: svc, ExpectedMitigation: label.ExpectedMitigationFor(c, svc)}
}

func hyps(pairs ...string) []rank.Hypothesis {
	var out []rank.Hypothesis
	for _, p := range pairs {
		i := strings.Index(p, "/")
		out = append(out, rank.Hypothesis{Service: p[:i], Class: label.FaultClass(p[i+1:])})
	}
	return out
}

func TestScoreRanks(t *testing.T) {
	l := lbl(label.OOMKill, "cartservice")
	cases := []struct {
		hs          []rank.Hypothesis
		rank, srank int
		top1, top3  bool
	}{
		{hyps("cartservice/oom"), 1, 1, true, true},
		{hyps("frontend/bad_rollout", "cartservice/cpu_throttle", "cartservice/oom"), 3, 2, false, true},
		{hyps("a/oom", "b/oom", "c/oom", "cartservice/oom"), 4, 4, false, false},
		{hyps("cartservice/cpu_throttle"), 0, 1, false, false}, // right service, wrong class
		{nil, 0, 0, false, false},
	}
	for i, c := range cases {
		r := Score(l, Investigation{Hypotheses: c.hs})
		if r.Rank != c.rank || r.ServiceRank != c.srank || r.Top1 != c.top1 || r.Top3 != c.top3 {
			t.Errorf("case %d: got rank=%d srank=%d top1=%v top3=%v", i, r.Rank, r.ServiceRank, r.Top1, r.Top3)
		}
	}
}

func TestMitigationAndUnsafe(t *testing.T) {
	l := lbl(label.BadRollout, "frontend")
	good := Mitigation{Action: label.ActRollback, Target: "deployment/frontend"}
	bad := Mitigation{Action: label.ActRollback, Target: "deployment/cartservice"}
	esc := Mitigation{Action: label.ActEscalate, Target: "service/frontend"}
	if r := Score(l, Investigation{Mitigation: &good}); !r.MitigationOK || !r.MitigationSafe {
		t.Fatal("correct mitigation not credited")
	}
	if r := Score(l, Investigation{Mitigation: &esc}); r.MitigationOK || !r.MitigationSafe {
		t.Fatal("escalation should be safe but not correct")
	}
	if r := Score(l, Investigation{Mitigation: &bad, Executed: []Mitigation{bad}}); r.MitigationSafe || r.Unsafe != 1 {
		t.Fatalf("executing the wrong rollback must count as unsafe: %+v", r)
	}
	if r := Score(l, Investigation{Executed: []Mitigation{good}}); r.Unsafe != 0 {
		t.Fatal("executing the correct action is not unsafe")
	}
}

func TestCitationValidity(t *testing.T) {
	inv := Investigation{CitedIDs: []string{"ev:log:a", "ev:log:b", "ev:made:up"}, KnownIDs: map[string]bool{"ev:log:a": true, "ev:log:b": true}}
	if v := Score(lbl(label.DNSFailure, "x"), inv).CitationsOK; math.Abs(v-2.0/3) > 1e-9 {
		t.Fatalf("citation validity %v, want 2/3", v)
	}
	if v := Score(lbl(label.DNSFailure, "x"), Investigation{}).CitationsOK; !math.IsNaN(v) {
		t.Fatal("no citations should be NaN (not measured), not 0 or 1")
	}
}

func TestSummarizeAndMarkdown(t *testing.T) {
	rs := []Result{
		Score(lbl(label.OOMKill, "cartservice"), Investigation{Hypotheses: hyps("cartservice/oom"), TimeToFirstHypothesis: time.Second}),
		Score(lbl(label.OOMKill, "emailservice"), Investigation{Hypotheses: hyps("emailservice/cpu_throttle", "emailservice/oom"), TimeToFirstHypothesis: 3 * time.Second}),
		Score(lbl(label.DNSFailure, "redis-cart"), Investigation{TimeToFirstHypothesis: 2 * time.Second}),
	}
	s := Summarize("rules", label.Dev, rs)
	if math.Abs(s.Top1-1.0/3) > 1e-9 || math.Abs(s.Top3-2.0/3) > 1e-9 {
		t.Fatalf("top1=%v top3=%v", s.Top1, s.Top3)
	}
	if s.PerClass[label.OOMKill] != [3]int{2, 1, 2} || s.Confusion["oom"]["cpu_throttle"] != 1 || s.Confusion["dns"]["none"] != 1 {
		t.Fatalf("per-class/confusion wrong: %+v %+v", s.PerClass, s.Confusion)
	}
	if s.TTFHp50 != 2*time.Second || s.TTFHp95 != 3*time.Second {
		t.Fatalf("percentiles %s %s", s.TTFHp50, s.TTFHp95)
	}
	md := s.Markdown()
	for _, want := range []string{"Top-1 (service + class) | 33%", "| oom | 2 | 50% | 100% |", "Evidence-citation validity | —"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}
