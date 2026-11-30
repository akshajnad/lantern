package historian

import (
	"slices"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/rank"
	"github.com/akshajnad/lantern/internal/signals"
)

func facts(fs ...signals.Fact) signals.Facts {
	for i := range fs {
		fs[i].Strength = 0.8
		fs[i].At = time.Unix(int64(i), 0)
	}
	return signals.Facts{Facts: fs}
}

var (
	oomCart  = facts(signals.Fact{Signal: "metrics.restarts", Service: "cartservice"}, signals.Fact{Signal: "metrics.oom_killed", Service: "cartservice"}, signals.Fact{Signal: "traces.client_errors", Service: "frontend", Target: "cartservice"})
	dnsCurr  = facts(signals.Fact{Signal: "logs.dns_error", Service: "frontend", Target: "currencyservice"}, signals.Fact{Signal: "traces.client_errors", Service: "frontend", Target: "currencyservice"})
	cpuCheck = facts(signals.Fact{Signal: "metrics.cpu_throttled", Service: "checkoutservice"}, signals.Fact{Signal: "metrics.server_latency_up", Service: "checkoutservice"})
)

func index(t *testing.T) *Index {
	ix, err := New([]Entry{
		{IncidentID: "inc_oom", Service: "cartservice", Class: label.OOMKill, Tokens: Tokens(oomCart)},
		{IncidentID: "inc_dns", Service: "currencyservice", Class: label.DNSFailure, Tokens: Tokens(dnsCurr)},
		{IncidentID: "inc_cpu", Service: "checkoutservice", Class: label.CPUThrottle, Tokens: Tokens(cpuCheck)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

func TestRecallFindsTheSimilarIncidentAndExplainsWhy(t *testing.T) {
	q := facts(signals.Fact{Signal: "metrics.oom_killed", Service: "cartservice"}, signals.Fact{Signal: "metrics.restarts", Service: "cartservice"})
	got := index(t).Recall(q, "inc_new", 3)
	if len(got) == 0 || got[0].Service != "cartservice" || got[0].Class != label.OOMKill {
		t.Fatalf("want the cartservice OOM first, got %+v", got)
	}
	if !slices.Contains(got[0].Shared, "metrics.oom_killed@cartservice") {
		t.Fatalf("shared signals should name the specific match: %v", got[0].Shared)
	}
	for _, p := range got {
		if p.Similarity < MinSimilarity {
			t.Fatalf("below floor: %+v", p)
		}
	}
}

func TestRecallNeverReturnsTheIncidentItself(t *testing.T) {
	for _, p := range index(t).Recall(oomCart, "inc_oom", 3) {
		if p.Class == label.OOMKill && p.Service == "cartservice" {
			t.Fatal("leave-one-out violated: recalled the incident's own label")
		}
	}
}

func TestRecallIsDeterministicAndRejectsUnlabelled(t *testing.T) {
	ix := index(t)
	a, b := ix.Recall(dnsCurr, "", 3), ix.Recall(dnsCurr, "", 3)
	if !slices.EqualFunc(a, b, func(x, y rank.Precedent) bool { return x.Service == y.Service && x.Similarity == y.Similarity }) {
		t.Fatalf("not deterministic: %v vs %v", a, b)
	}
	if _, err := New([]Entry{{IncidentID: "x", Tokens: []string{"a"}}}); err == nil {
		t.Fatal("unlabelled entry accepted")
	}
	if got := ix.Recall(signals.Facts{}, "", 3); got != nil {
		t.Fatalf("empty facts recalled %v", got)
	}
}
