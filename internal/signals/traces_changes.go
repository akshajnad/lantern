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

// Traces groups recent error spans by (service, callee, message template).
func Traces(ctx context.Context, b obs.Backend, now time.Time) ([]Fact, error) {
	_, _, rStart := windows(now)
	r, err := b.Traces(ctx, obs.TraceQuery{TimeRange: obs.TimeRange{Start: rStart, End: now}, ErrorsOnly: true, Limit: 200})
	if err != nil {
		return nil, err
	}
	type grp struct {
		svc, target, msg string
		n                int
		first            time.Time
		ids              []string
	}
	groups := map[string]*grp{}
	for _, t := range r.Traces {
		for _, s := range t.Spans {
			if s.Status != "error" {
				continue
			}
			target := ""
			if s.Kind == "client" {
				target = rpcService(s.Name)
			}
			msg := Template(s.Message)
			if msg == "" {
				msg = s.Name
			}
			k := s.Service + "\x00" + target + "\x00" + msg
			g := groups[k]
			if g == nil {
				g = &grp{svc: s.Service, target: target, msg: msg}
				groups[k] = g
			}
			g.n++
			if g.first.IsZero() || s.Start.Before(g.first) {
				g.first = s.Start
			}
			if len(g.ids) < 3 && (len(g.ids) == 0 || g.ids[len(g.ids)-1] != t.ID) {
				g.ids = append(g.ids, t.ID)
			}
		}
	}
	var out []Fact
	for _, g := range groups {
		if g.n < 2 {
			continue
		}
		d := fmt.Sprintf("%d error spans in %s", g.n, g.svc)
		if g.target != "" {
			d += " calling " + g.target
		}
		out = append(out, Fact{Signal: SigSpanErrors, Service: g.svc, Target: g.target, At: g.first,
			Strength: clamp01(float64(g.n) / 20), Detail: d + ": " + g.msg, Evidence: g.ids,
			Values: map[string]float64{"count": float64(g.n)}})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Values["count"] != out[j].Values["count"] {
			return out[i].Values["count"] > out[j].Values["count"]
		}
		return tiebreak(out[i], out[j])
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out, nil
}

var fqdnRe = regexp.MustCompile(`\^?([a-z0-9-]+)\\?\.[a-z0-9-]+\\?\.svc`)

// Changes classifies recent changes by what they touched. Facts only: a
// change is not a conclusion (decoy rollouts are deliberately present).
func Changes(ctx context.Context, b obs.Backend, now time.Time) ([]Fact, error) {
	r, err := b.Changes(ctx, obs.ChangeQuery{TimeRange: obs.TimeRange{Start: now.Add(-30 * time.Minute), End: now}})
	if err != nil {
		return nil, err
	}
	var out []Fact
	for _, c := range r.Changes {
		// Recent changes matter most: full strength within 10 minutes.
		age := now.Sub(c.TS)
		strength := clamp01(1 - (age.Minutes()-10)/20)
		base := Fact{Service: c.Name, At: c.TS, Strength: strength, Evidence: []string{c.ID}}
		switch c.Kind {
		case "deployment":
			seen := map[string]bool{}
			for _, d := range c.Diff {
				var sig string
				switch {
				case strings.HasPrefix(d, "image "):
					sig = SigChangeImage
				case strings.HasPrefix(d, "env."):
					sig = SigChangeEnv
				case strings.HasPrefix(d, "resources.limits.memory"), strings.HasPrefix(d, "resources.requests.memory"):
					sig = SigChangeMemoryLimit
				case strings.HasPrefix(d, "resources.limits.cpu"), strings.HasPrefix(d, "resources.requests.cpu"):
					sig = SigChangeCPULimit
				default:
					continue
				}
				if seen[sig] {
					continue
				}
				seen[sig] = true
				f := base
				f.Signal, f.Detail = sig, fmt.Sprintf("%s %s: %s", c.Name, ago(age), d)
				if c.Cause != "" {
					f.Detail += " (cause: " + c.Cause + ")"
				}
				out = append(out, f)
			}
		case "configmap":
			f := base
			f.Signal, f.Service = SigChangeConfigMap, c.Namespace+"/"+c.Name
			for _, d := range c.Diff {
				if m := fqdnRe.FindStringSubmatch(d); m != nil {
					f.Target = m[1]
				}
			}
			f.Detail = fmt.Sprintf("configmap %s/%s changed %s: %s", c.Namespace, c.Name, ago(age), strings.Join(firstN(c.Diff, 4), " | "))
			out = append(out, f)
		case "secret":
			f := base
			f.Signal, f.Service = SigChangeSecret, c.Namespace+"/"+c.Name
			f.Detail = fmt.Sprintf("secret %s/%s %s %s", c.Namespace, c.Name, c.Verb, ago(age))
			out = append(out, f)
		}
	}
	return out, nil
}

func ago(d time.Duration) string { return fmt.Sprintf("%s ago", d.Round(time.Second)) }

func firstN(xs []string, n int) []string {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}
