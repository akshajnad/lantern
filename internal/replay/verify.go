package replay

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// fingerprints are strings that would reveal the chaos tooling or the answer
// to an investigating agent (ADR-005). None may appear anywhere in a fixture.
// Short words need boundaries: base64 span IDs contain random letters, and
// a span ID once contained "chaos" ("Xdchaos+qeU=").
var fingerprints = regexp.MustCompile(`(?i)faultgate|toxiproxy|lantern-chaos|lantern\.dev/infra|edge-tls-expired|edge-tls-valid|\bchaos\b|[a-z]+-direct\b|managedFields|fieldManager|\binject(ed|ion|or)?\b`)

// Problem is one verification failure.
type Problem struct {
	File   string `json:"file"`
	Detail string `json:"detail"`
}

func (p Problem) String() string { return p.File + ": " + p.Detail }

// Verify checks structural sanity and scans for fingerprints. It returns all
// problems found (empty means the fixture is usable for scoring).
func Verify(fx *Fixture) []Problem {
	var ps []Problem
	add := func(file, format string, a ...any) { ps = append(ps, Problem{file, fmt.Sprintf(format, a...)}) }
	m := fx.Manifest
	if !m.Window.End.After(m.Window.Start) {
		add(fManifest, "window end %s not after start %s", m.Window.End, m.Window.Start)
	}
	if !m.Window.Contains(m.AlertTime) {
		add(fManifest, "alert_time %s outside window", m.AlertTime)
	}
	if len(fx.Alerts) == 0 {
		add(fAlerts, "no alerts: every scored incident must have paged (ADR-006)")
	}
	if len(fx.Logs) == 0 {
		add(fLogs, "no log lines")
	}
	if len(fx.Metrics) == 0 {
		add(fMetrics, "no metric series")
	}
	if len(fx.Spans) == 0 {
		add(fTraces, "no spans")
	}
	if len(fx.Snapshot.Services) == 0 || len(fx.Snapshot.Deployments) == 0 {
		add(fSnapshot, "empty topology snapshot")
	}
	for _, l := range fx.Logs {
		if !m.Window.Contains(l.TS) {
			add(fLogs, "log at %s outside window", l.TS)
			break
		}
	}
	scan := func(file string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			add(file, "not encodable: %v", err)
			return
		}
		if loc := fingerprints.FindIndex(b); loc != nil {
			lo, hi := max(0, loc[0]-60), min(len(b), loc[1]+60)
			add(file, "fingerprint %q in …%s…", b[loc[0]:loc[1]], b[lo:hi])
		}
	}
	scan(fSnapshot, fx.Snapshot)
	scan(fAlerts, fx.Alerts)
	scan(fChanges, fx.Changes)
	// Scan record by record so one hit doesn't hide others in other files.
	scanEach(fLogs, fx.Logs, scan)
	scanEach(fEvents, fx.Events, scan)
	scanEach(fMetrics, fx.Metrics, scan)
	scanEach(fTraces, fx.Spans, scan)
	return ps
}

func scanEach[T any](file string, items []T, scan func(string, any)) {
	const maxHits = 3 // report a few examples per file, not thousands
	hits := 0
	for i := range items {
		b, err := json.Marshal(items[i])
		if err == nil && !fingerprints.Match(b) {
			continue
		}
		scan(file, items[i])
		if hits++; hits >= maxHits {
			return
		}
	}
}

// ErrUnusable wraps verification problems.
var ErrUnusable = errors.New("fixture failed verification")
