package signals

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/akshajnad/lantern/internal/obs"
)

// Template masking, Drain-style: variable tokens become placeholders so that
// "failed to get product #42" and "#43" cluster together.
var masks = []struct {
	re  *regexp.Regexp
	rep string
}{
	{regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`), "<uuid>"},
	{regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?\b`), "<ip>"},
	{regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}[T ][0-9:.]+(?:Z|[+-]\d{2}:?\d{2})?`), "<ts>"},
	{regexp.MustCompile(`\b[0-9a-f]{16,}\b`), "<hex>"},
	{regexp.MustCompile(`"(?:[^"\\]|\\.){24,}"`), `"<str>"`},
	{regexp.MustCompile(`\b\d+(?:\.\d+)?(?:ms|s|µs|ns)?\b`), "<n>"},
}

// errorish marks lines worth clustering even when unlabelled.
var errorish = regexp.MustCompile(`(?i)\b(error|fail(ed|ure)?|exception|refused|unavailable|timeout|timed out|deadline|exhausted|denied|cannot|can't|unable|panic|x509|certificate|reset by peer|no such host)\b`)

var certErr = regexp.MustCompile(`(?i)x509|certificate (has )?expired|CERTIFICATE_VERIFY_FAILED|tls: .*(expired|bad certificate)`)

// Template returns the masked form of a log body (first 240 chars).
func Template(body string) string {
	s := body
	if len(s) > 240 {
		s = s[:240]
	}
	for _, m := range masks {
		s = m.re.ReplaceAllString(s, m.rep)
	}
	return strings.Join(strings.Fields(s), " ")
}

type tmplStat struct {
	service, tmpl     string
	base, recent      int
	first             time.Time
	sampleID, example string
}

// Logs finds error-like templates that are new (or surged) in the recent
// window, per service.
func Logs(ctx context.Context, b obs.Backend, now time.Time) ([]Fact, error) {
	bStart, _, rStart := windows(now)
	r, err := b.Logs(ctx, obs.LogQuery{TimeRange: obs.TimeRange{Start: bStart, End: now}, Limit: 20000})
	if err != nil {
		return nil, err
	}
	stats := map[string]*tmplStat{}
	for _, l := range r.Lines {
		if !(l.Severity == "error" || l.Severity == "warn" || l.Severity == "fatal") && !errorish.MatchString(l.Body) {
			continue
		}
		t := Template(l.Body)
		k := l.Service + "\x00" + t
		st := stats[k]
		if st == nil {
			st = &tmplStat{service: l.Service, tmpl: t}
			stats[k] = st
		}
		if l.TS.Before(rStart) {
			st.base++
			continue
		}
		st.recent++
		if st.first.IsZero() || l.TS.Before(st.first) {
			st.first, st.sampleID, st.example = l.TS, l.ID, l.Body
		}
	}
	baseMins := rStart.Sub(bStart).Minutes()
	recentMins := RecentWindow.Minutes()
	var out []Fact
	for _, st := range stats {
		if st.recent < 3 {
			continue
		}
		baseRate := float64(st.base) / baseMins
		recentRate := float64(st.recent) / recentMins
		if baseRate > 0 && recentRate < 3*baseRate {
			continue // a steady background error, not part of this incident
		}
		sig := SigNewErrorLogs
		if certErr.MatchString(st.example) {
			sig = SigCertErrorLogs
		}
		ex := st.example
		if len(ex) > 300 {
			ex = ex[:300]
		}
		out = append(out, Fact{
			Signal: sig, Service: st.service, At: st.first,
			Strength: clamp01(recentRate / (recentRate + 3*baseRate + 1)),
			Detail:   fmt.Sprintf("%d new lines/4m (baseline %.1f/min): %s", st.recent, baseRate, ex),
			Evidence: []string{st.sampleID},
			Values:   map[string]float64{"recent": float64(st.recent), "baseline_per_min": baseRate},
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Values["recent"] > out[j].Values["recent"] })
	if len(out) > 25 {
		out = out[:25]
	}
	return out, nil
}
