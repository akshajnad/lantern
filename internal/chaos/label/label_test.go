package label

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func valid(t *testing.T) Label {
	t.Helper()
	start := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	alert := start.Add(90 * time.Second)
	seed := int64(42)
	return Label{
		SchemaVersion:      SchemaVersion,
		IncidentID:         "inc_0123456789ab",
		FaultClass:         OOMKill,
		TargetService:      "cartservice",
		Start:              start,
		End:                start.Add(5 * time.Minute),
		FirstAlert:         &alert,
		Params:             map[string]any{"memory_limit": "48Mi"},
		ExpectedMitigation: ExpectedMitigationFor(OOMKill, "cartservice"),
		VariantSeed:        seed,
		Split:              SplitFor(seed),
		Impact:             ImpactVerified,
	}
}

func TestValidateAcceptsGoodLabel(t *testing.T) {
	l := valid(t)
	if err := l.Validate(); err != nil {
		t.Fatalf("valid label rejected: %v", err)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]func(*Label){
		"bad id":                func(l *Label) { l.IncidentID = "oom-cartservice-1" },
		"unknown class":         func(l *Label) { l.FaultClass = "meteor" },
		"bad service":           func(l *Label) { l.TargetService = "Cart Service" },
		"end before start":      func(l *Label) { l.End = l.Start.Add(-time.Second) },
		"alert before start":    func(l *Label) { a := l.Start.Add(-time.Second); l.FirstAlert = &a },
		"split mismatch":        func(l *Label) { l.Split = map[Split]Split{Dev: HeldOut, HeldOut: Dev}[l.Split] },
		"verified w/o alert":    func(l *Label) { l.FirstAlert = nil },
		"done but not reverted": func(l *Label) { l.End = time.Time{} },
		"bad mitigation target": func(l *Label) { l.ExpectedMitigation.Target = "cartservice" },
		"noise on root cause": func(l *Label) {
			l.Noise = []Noise{{Kind: "decoy_rollout", Target: "deployment/cartservice", At: l.Start}}
		},
		"wrong schema": func(l *Label) { l.SchemaVersion = 0 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			l := valid(t)
			mutate(&l)
			if err := l.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestPendingMayLackEnd(t *testing.T) {
	l := valid(t)
	l.Impact, l.End, l.FirstAlert = ImpactPending, time.Time{}, nil
	if err := l.Validate(); err != nil {
		t.Fatalf("pending label rejected: %v", err)
	}
}

func TestRoundTrip(t *testing.T) {
	a, b := valid(t), valid(t)
	b.IncidentID = "inc_ba9876543210"
	b.FaultClass = DNSFailure
	b.ExpectedMitigation = ExpectedMitigationFor(DNSFailure, b.TargetService)
	var buf bytes.Buffer
	if err := Write(&buf, a, b); err != nil {
		t.Fatal(err)
	}
	got, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].FaultClass != DNSFailure || !got[0].Start.Equal(a.Start) {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestWriteIsAllOrNothing(t *testing.T) {
	good, bad := valid(t), valid(t)
	bad.FaultClass = "nope"
	var buf bytes.Buffer
	if err := Write(&buf, good, bad); err == nil || buf.Len() != 0 {
		t.Fatalf("partial write: err=%v len=%d", err, buf.Len())
	}
}

func TestReadRejectsDuplicatesAndUnknownFields(t *testing.T) {
	var buf bytes.Buffer
	l := valid(t)
	if err := Write(&buf, l); err != nil {
		t.Fatal(err)
	}
	dup := buf.String() + buf.String()
	if _, err := Read(strings.NewReader(dup)); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate not rejected: %v", err)
	}
	extra := strings.Replace(buf.String(), `{"schema_version"`, `{"root_cause_hint":"x","schema_version"`, 1)
	if _, err := Read(strings.NewReader(extra)); err == nil {
		t.Fatal("unknown field not rejected")
	}
}

func TestIncidentIDsAreOpaqueAndUnique(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := NewIncidentID()
		if !idRe.MatchString(id) || seen[id] {
			t.Fatalf("bad or duplicate id %q", id)
		}
		seen[id] = true
	}
}

func TestSplitRatioAndDeterminism(t *testing.T) {
	held := 0
	const n = 3000
	for s := range int64(n) {
		if a, b := SplitFor(s), SplitFor(s); a != b {
			t.Fatal("SplitFor not deterministic")
		}
		if SplitFor(s) == HeldOut {
			held++
		}
	}
	if frac := float64(held) / n; frac < 0.30 || frac > 0.37 {
		t.Fatalf("held-out fraction %.3f, want ~1/3", frac)
	}
}

func TestEveryClassHasAMitigation(t *testing.T) {
	for _, c := range AllClasses {
		m := ExpectedMitigationFor(c, "currencyservice")
		if m.Action == "" || !targetRe.MatchString(m.Target) {
			t.Errorf("%s: bad mitigation %+v", c, m)
		}
	}
}
