package chaos

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/akshajnad/lantern/internal/chaos/kube"
	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/faultgate"
)

// Services that sit behind faultgate (deploy/boutique/faultinfra.yaml).
var gated = []string{"productcatalogservice", "currencyservice", "paymentservice", "shippingservice", "cartservice", "recommendationservice"}

// ---- dep_latency ---------------------------------------------------------

type depLatency struct{}

func (depLatency) Class() label.FaultClass { return label.DepLatency }
func (depLatency) Targets() []string {
	return []string{"redis-cart", "productcatalogservice", "currencyservice", "shippingservice", "cartservice"}
}
func (depLatency) Plan(_ string, rng *rand.Rand) map[string]any {
	l := pick(rng, []int{400, 800, 1500, 3000})
	return map[string]any{"latency_ms": l, "jitter_ms": l / 4}
}

func (depLatency) Inject(ctx context.Context, env *Env, v Variant) (Handle, error) {
	h := Handle{Class: v.Class, Target: v.Target, Params: v.Params, Start: time.Now()}
	lat, err := param[int](v.Params, "latency_ms")
	if err != nil {
		return h, err
	}
	jit, _ := param[int](v.Params, "jitter_ms")
	if v.Target == "redis-cart" {
		return h, env.Tox.AddLatency(ctx, "redis-cart", lat, jit)
	}
	return h, env.Gate.SetRule(ctx, v.Target, faultgate.Rule{LatencyMs: lat, JitterMs: jit})
}

func (depLatency) Revert(ctx context.Context, env *Env, h Handle) error {
	if h.Target == "redis-cart" {
		return env.Tox.RemoveLatency(ctx, "redis-cart")
	}
	return env.Gate.ClearRule(ctx, h.Target)
}

// ---- rate_limit ------------------------------------------------------------

type rateLimit struct{}

func (rateLimit) Class() label.FaultClass { return label.RateLimit }
func (rateLimit) Targets() []string {
	return []string{"productcatalogservice", "currencyservice", "paymentservice", "shippingservice", "cartservice"}
}
func (rateLimit) Plan(_ string, rng *rand.Rand) map[string]any {
	return map[string]any{"error_rate": pick(rng, []float64{0.3, 0.5, 0.8})}
}

func (rateLimit) Inject(ctx context.Context, env *Env, v Variant) (Handle, error) {
	h := Handle{Class: v.Class, Target: v.Target, Params: v.Params, Start: time.Now()}
	rate, err := param[float64](v.Params, "error_rate")
	if err != nil {
		return h, err
	}
	return h, env.Gate.SetRule(ctx, v.Target, faultgate.Rule{
		ErrorRate: rate, GRPCCode: 8,
		Message: fmt.Sprintf("rate limit exceeded: %s request quota exhausted", v.Target),
	})
}

func (rateLimit) Revert(ctx context.Context, env *Env, h Handle) error {
	return env.Gate.ClearRule(ctx, h.Target)
}

// ---- dns: CoreDNS returns a wrong A record for one service ------------------

type dnsFailure struct{}

type dnsUndo struct {
	Corefile string `json:"corefile"`
}

// badRecordIPs are unallocated addresses in kind's service CIDR
// (10.96.0.0/16): nothing answers there, so connections time out.
var badRecordIPs = []string{"10.96.200.17", "10.96.201.42", "10.96.250.9"}

func (dnsFailure) Class() label.FaultClass { return label.DNSFailure }

// Targets: the gated gRPC services and redis-cart. NXDOMAIN was tried first
// and had no impact: grpc-go, grpc-js and StackExchange.Redis all keep their
// last good addresses when re-resolution fails. A *wrong* answer (a bad or
// stale record) is what breaks long-lived clients, as in real incidents
// (tested 2026-11-28, ADR-015).
func (dnsFailure) Targets() []string { return append(slices.Clone(gated), "redis-cart") }
func (dnsFailure) Plan(_ string, rng *rand.Rand) map[string]any {
	return map[string]any{"answer_ip": pick(rng, badRecordIPs)}
}

func fqdn(svc string) string { return svc + "." + kube.AppNamespace + ".svc.cluster.local" }

// badRecordBlock is the CoreDNS template stanza for one name. It sits before
// the kubernetes plugin; `fallthrough` keeps every other name working.
func badRecordBlock(svc, ip string) string {
	return fmt.Sprintf(`    template IN A %s.svc.cluster.local {
        match "^%s\.$"
        answer "{{ .Name }} 5 IN A %s"
        fallthrough
    }
`, kube.AppNamespace, regexp.QuoteMeta(fqdn(svc)), ip)
}

// InsertBadRecord returns the Corefile with a wrong A record for svc inserted
// just before the kubernetes plugin.
func InsertBadRecord(corefile, svc, ip string) (string, error) {
	i := strings.Index(corefile, "    kubernetes cluster.local")
	if i < 0 {
		return "", fmt.Errorf("corefile has no 'kubernetes cluster.local' stanza")
	}
	return corefile[:i] + badRecordBlock(svc, ip) + corefile[i:], nil
}

func (dnsFailure) Inject(ctx context.Context, env *Env, v Variant) (Handle, error) {
	h := Handle{Class: v.Class, Target: v.Target, Params: v.Params, Start: time.Now()}
	ip, err := param[string](v.Params, "answer_ip")
	if err != nil {
		return h, err
	}
	cms := env.Kube.K8s.CoreV1().ConfigMaps("kube-system")
	cm, err := cms.Get(ctx, "coredns", metav1.GetOptions{})
	if err != nil {
		return h, err
	}
	orig := cm.Data["Corefile"]
	if strings.Contains(orig, "template IN") {
		return h, fmt.Errorf("coredns already has a template block (leftover fault?)")
	}
	h.Undo = marshalUndo(dnsUndo{Corefile: orig})
	broken, err := InsertBadRecord(orig, v.Target, ip)
	if err != nil {
		return h, err
	}
	cm.Data["Corefile"] = broken
	if _, err := cms.Update(ctx, cm, metav1.UpdateOptions{FieldManager: "kubectl-edit"}); err != nil {
		return h, err
	}
	// CoreDNS's reload plugin picks the change up within ~30-90s.
	if err := waitResolve(ctx, env, fqdn(v.Target), func(addrs []string) bool { return slices.Contains(addrs, ip) }, 4*time.Minute); err != nil {
		return h, err
	}
	// Make clients reconnect, which is when they re-resolve and get the bad record.
	return h, dropClients(ctx, env, v.Target)
}

func dropClients(ctx context.Context, env *Env, target string) error {
	if target == "redis-cart" {
		return env.Tox.Bounce(ctx, "redis-cart")
	}
	_, err := env.Gate.Drop(ctx, target)
	return err
}

func (dnsFailure) Revert(ctx context.Context, env *Env, h Handle) error {
	var u dnsUndo
	if err := json.Unmarshal(h.Undo, &u); err != nil || u.Corefile == "" {
		return fmt.Errorf("no undo data for dns fault: %v", err)
	}
	cms := env.Kube.K8s.CoreV1().ConfigMaps("kube-system")
	err := retryConflict(ctx, func() error {
		cm, err := cms.Get(ctx, "coredns", metav1.GetOptions{})
		if err != nil {
			return err
		}
		cm.Data["Corefile"] = u.Corefile
		_, err = cms.Update(ctx, cm, metav1.UpdateOptions{FieldManager: "kubectl-edit"})
		return err
	})
	if err != nil {
		return err
	}
	bad, _ := param[string](h.Params, "answer_ip")
	if err := waitResolve(ctx, env, fqdn(h.Target), func(addrs []string) bool { return len(addrs) > 0 && !slices.Contains(addrs, bad) }, 4*time.Minute); err != nil {
		return err
	}
	return dropClients(ctx, env, h.Target) // reconnect promptly instead of after backoff
}

func waitResolve(ctx context.Context, env *Env, host string, ok func([]string) bool, timeout time.Duration) error {
	var last ResolveResult
	err := wait.PollUntilContextTimeout(ctx, 5*time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		r, err := env.Gate.Resolve(ctx, host)
		if err != nil {
			return false, nil
		}
		last = r
		return ok(r.Addrs), nil
	})
	if err != nil {
		return fmt.Errorf("waiting for %s resolution to change (last %v %s): %w", host, last.Addrs, last.Error, err)
	}
	return nil
}

// ---- tls_expired: the edge certificate is rotated to an expired one -------

type tlsExpired struct{}

func (tlsExpired) Class() label.FaultClass { return label.TLSExpired }
func (tlsExpired) Targets() []string       { return []string{"frontend-edge"} }
func (tlsExpired) Plan(string, *rand.Rand) map[string]any {
	return map[string]any{"secret": "edge-tls"}
}

func copySecret(ctx context.Context, env *Env, fromNS, from, toNS, to string) error {
	src, err := env.Kube.K8s.CoreV1().Secrets(fromNS).Get(ctx, from, metav1.GetOptions{})
	if err != nil {
		return err
	}
	return retryConflict(ctx, func() error {
		dst, err := env.Kube.K8s.CoreV1().Secrets(toNS).Get(ctx, to, metav1.GetOptions{})
		if err != nil {
			return err
		}
		dst.Data = src.Data
		_, err = env.Kube.K8s.CoreV1().Secrets(toNS).Update(ctx, dst, metav1.UpdateOptions{FieldManager: "kubectl-edit"})
		return err
	})
}

// waitEdgeCert waits until the edge serves a certificate with the wanted
// expiry state (the kubelet syncs mounted Secrets within ~1-2 min).
func waitEdgeCert(ctx context.Context, env *Env, wantExpired bool, timeout time.Duration) error {
	err := wait.PollUntilContextTimeout(ctx, 5*time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		st, err := env.Gate.State(ctx)
		if err != nil {
			return false, nil
		}
		for _, l := range st {
			if l.Name == "frontend-edge" && l.Cert != nil {
				return l.Cert.Expired == wantExpired, nil
			}
		}
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("waiting for edge cert expired=%v: %w", wantExpired, err)
	}
	return nil
}

func (tlsExpired) Inject(ctx context.Context, env *Env, v Variant) (Handle, error) {
	h := Handle{Class: v.Class, Target: v.Target, Params: v.Params, Start: time.Now()}
	if err := copySecret(ctx, env, kube.ChaosNamespace, "edge-tls-expired", kube.AppNamespace, "edge-tls"); err != nil {
		return h, err
	}
	if err := waitEdgeCert(ctx, env, true, 4*time.Minute); err != nil {
		return h, err
	}
	_, err := env.Gate.Drop(ctx, "frontend-edge") // force new handshakes
	return h, err
}

func (tlsExpired) Revert(ctx context.Context, env *Env, h Handle) error {
	if err := copySecret(ctx, env, kube.ChaosNamespace, "edge-tls-valid", kube.AppNamespace, "edge-tls"); err != nil {
		return err
	}
	if err := waitEdgeCert(ctx, env, false, 4*time.Minute); err != nil {
		return err
	}
	_, err := env.Gate.Drop(ctx, "frontend-edge")
	return err
}

func init() {
	register(depLatency{})
	register(rateLimit{})
	register(dnsFailure{})
	register(tlsExpired{})
}
