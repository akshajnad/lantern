package chaos

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/akshajnad/lantern/internal/chaos/kube"
	"github.com/akshajnad/lantern/internal/chaos/label"
)

const (
	changeCause = "kubernetes.io/change-cause"
	goodTag     = "v0.10.7"
	decoyTag    = "v0.10.8" // same binary, new version (scripts/build-boutique.sh)
)

// deployUndo restores a Deployment's first container and change-cause.
type deployUndo struct {
	Deployment     string           `json:"deployment"`
	Container      corev1.Container `json:"container"`
	ChangeCause    string           `json:"change_cause"`
	HadChangeCause bool             `json:"had_change_cause"`
}

// mutateDeployment edits container[0] of a Deployment the way an operator
// with kubectl would, and returns what's needed to restore it.
func mutateDeployment(ctx context.Context, env *Env, name, manager, cause string, mut func(*corev1.Container) error) (deployUndo, error) {
	api := env.Kube.K8s.AppsV1().Deployments(kube.AppNamespace)
	d, err := api.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return deployUndo{}, err
	}
	u := deployUndo{Deployment: name, Container: *d.Spec.Template.Spec.Containers[0].DeepCopy()}
	u.ChangeCause, u.HadChangeCause = d.Annotations[changeCause]
	if err := mut(&d.Spec.Template.Spec.Containers[0]); err != nil {
		return u, err
	}
	setChangeCause(d, cause)
	_, err = api.Update(ctx, d, metav1.UpdateOptions{FieldManager: manager})
	return u, err
}

func setChangeCause(d *appsv1.Deployment, cause string) {
	if cause == "" {
		return
	}
	if d.Annotations == nil {
		d.Annotations = map[string]string{}
	}
	d.Annotations[changeCause] = cause
}

// restoreDeployment puts container[0] back. Idempotent.
func restoreDeployment(ctx context.Context, env *Env, u deployUndo) error {
	api := env.Kube.K8s.AppsV1().Deployments(kube.AppNamespace)
	return retryConflict(ctx, func() error {
		d, err := api.Get(ctx, u.Deployment, metav1.GetOptions{})
		if err != nil {
			return err
		}
		d.Spec.Template.Spec.Containers[0] = u.Container
		if u.HadChangeCause {
			d.Annotations[changeCause] = u.ChangeCause
		} else {
			delete(d.Annotations, changeCause)
		}
		_, err = api.Update(ctx, d, metav1.UpdateOptions{FieldManager: "kubectl-rollout"})
		return err
	})
}

func retryConflict(ctx context.Context, fn func() error) error {
	var err error
	for range 5 {
		if err = fn(); err == nil || !strings.Contains(err.Error(), "the object has been modified") {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return err
}

// WaitRollout waits until a Deployment's latest generation is fully available.
func WaitRollout(ctx context.Context, env *Env, name string, timeout time.Duration) error {
	api := env.Kube.K8s.AppsV1().Deployments(kube.AppNamespace)
	return wait.PollUntilContextTimeout(ctx, 3*time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		d, err := api.Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return false, nil
		}
		want := int32(1)
		if d.Spec.Replicas != nil {
			want = *d.Spec.Replicas
		}
		return d.Status.ObservedGeneration >= d.Generation && d.Status.UpdatedReplicas == want &&
			d.Status.AvailableReplicas == want && d.Status.Replicas == want, nil
	})
}

func setEnv(c *corev1.Container, key, val string) error {
	for i := range c.Env {
		if c.Env[i].Name == key {
			c.Env[i].Value = val
			return nil
		}
	}
	return fmt.Errorf("container %s has no env %s", c.Name, key)
}

func getEnv(c *corev1.Container, key string) string {
	for _, e := range c.Env {
		if e.Name == key {
			return e.Value
		}
	}
	return ""
}

// wrongPort turns "host:7000" into "host:7001": the classic typo that still
// resolves but refuses connections.
func wrongPort(addr string) (string, error) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return "", fmt.Errorf("address %q has no port", addr)
	}
	p, err := strconv.Atoi(addr[i+1:])
	if err != nil {
		return "", err
	}
	return addr[:i+1] + strconv.Itoa(p+1), nil
}

func withTag(image, tag string) string {
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		image = image[:i]
	}
	return image + ":" + tag
}

func marshalUndo(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

// Dependency address env vars by caller (from the upstream manifests).
var depEnv = map[string][]string{
	"frontend":              {"PRODUCT_CATALOG_SERVICE_ADDR", "CURRENCY_SERVICE_ADDR", "CART_SERVICE_ADDR", "CHECKOUT_SERVICE_ADDR", "SHIPPING_SERVICE_ADDR", "RECOMMENDATION_SERVICE_ADDR"},
	"checkoutservice":       {"PRODUCT_CATALOG_SERVICE_ADDR", "SHIPPING_SERVICE_ADDR", "PAYMENT_SERVICE_ADDR", "EMAIL_SERVICE_ADDR", "CURRENCY_SERVICE_ADDR", "CART_SERVICE_ADDR"},
	"recommendationservice": {"PRODUCT_CATALOG_SERVICE_ADDR"},
	"cartservice":           {"REDIS_ADDR"},
}

// ---- bad_rollout: new version ships with a broken dependency address ------

type badRollout struct{}

func (badRollout) Class() label.FaultClass { return label.BadRollout }
func (badRollout) Targets() []string {
	return []string{"frontend", "checkoutservice", "recommendationservice"}
}
func (badRollout) Plan(t string, rng *rand.Rand) map[string]any {
	return map[string]any{"env": pick(rng, depEnv[t]), "image_tag": decoyTag}
}

func (badRollout) Inject(ctx context.Context, env *Env, v Variant) (Handle, error) {
	h := Handle{Class: v.Class, Target: v.Target, Params: v.Params, Start: time.Now()}
	key, err := param[string](v.Params, "env")
	if err != nil {
		return h, err
	}
	tag, _ := param[string](v.Params, "image_tag")
	u, err := mutateDeployment(ctx, env, v.Target, "kubectl-client-side-apply", fmt.Sprintf("deploy %s %s", v.Target, tag),
		func(c *corev1.Container) error {
			bad, err := wrongPort(getEnv(c, key))
			if err != nil {
				return err
			}
			c.Image = withTag(c.Image, tag)
			v.Params["bad_value"] = bad
			return setEnv(c, key, bad)
		})
	h.Undo = marshalUndo(u)
	if err != nil {
		return h, err
	}
	return h, WaitRollout(ctx, env, v.Target, 3*time.Minute)
}

func (badRollout) Revert(ctx context.Context, env *Env, h Handle) error {
	return revertDeploy(ctx, env, h, true)
}

func revertDeploy(ctx context.Context, env *Env, h Handle, wait bool) error {
	var u deployUndo
	if err := json.Unmarshal(h.Undo, &u); err != nil || u.Deployment == "" {
		return fmt.Errorf("no undo data for %s: %v", h.Class, err)
	}
	if err := restoreDeployment(ctx, env, u); err != nil {
		return err
	}
	if !wait {
		return nil
	}
	return WaitRollout(ctx, env, u.Deployment, 4*time.Minute)
}

// ---- config_drift: out-of-band env edit, no new version -----------------

type configDrift struct{}

func (configDrift) Class() label.FaultClass { return label.ConfigDrift }
func (configDrift) Targets() []string {
	return []string{"frontend", "checkoutservice", "recommendationservice", "cartservice"}
}
func (configDrift) Plan(t string, rng *rand.Rand) map[string]any {
	return map[string]any{"env": pick(rng, depEnv[t])}
}

func (configDrift) Inject(ctx context.Context, env *Env, v Variant) (Handle, error) {
	h := Handle{Class: v.Class, Target: v.Target, Params: v.Params, Start: time.Now()}
	key, err := param[string](v.Params, "env")
	if err != nil {
		return h, err
	}
	// kubectl edit: no change-cause, no image change.
	u, err := mutateDeployment(ctx, env, v.Target, "kubectl-edit", "", func(c *corev1.Container) error {
		bad, err := wrongPort(getEnv(c, key))
		if err != nil {
			return err
		}
		v.Params["bad_value"] = bad
		return setEnv(c, key, bad)
	})
	h.Undo = marshalUndo(u)
	if err != nil {
		return h, err
	}
	return h, WaitRollout(ctx, env, v.Target, 3*time.Minute)
}

func (configDrift) Revert(ctx context.Context, env *Env, h Handle) error {
	return revertDeploy(ctx, env, h, true)
}

// ---- oom: memory limit rolled out below the working set ------------------

type oomKill struct{}

// Observed steady-state working sets (2026-11-27): cart 36-46Mi, currency
// 48Mi, recommendation 76-80Mi, ad 93Mi, email 36Mi, payment 45Mi.
var oomLimits = map[string][]string{
	"cartservice":           {"24Mi", "28Mi", "32Mi"},
	"currencyservice":       {"24Mi", "32Mi", "40Mi"},
	"recommendationservice": {"40Mi", "48Mi", "56Mi"},
	"adservice":             {"48Mi", "64Mi", "72Mi"},
	"emailservice":          {"20Mi", "24Mi", "28Mi"},
	"paymentservice":        {"24Mi", "32Mi", "36Mi"},
}

func (oomKill) Class() label.FaultClass { return label.OOMKill }
func (oomKill) Targets() []string {
	return keys(oomLimits)
}
func (oomKill) Plan(t string, rng *rand.Rand) map[string]any {
	return map[string]any{"memory_limit": pick(rng, oomLimits[t])}
}

func (oomKill) Inject(ctx context.Context, env *Env, v Variant) (Handle, error) {
	h := Handle{Class: v.Class, Target: v.Target, Params: v.Params, Start: time.Now()}
	lim, err := param[string](v.Params, "memory_limit")
	if err != nil {
		return h, err
	}
	q, err := resource.ParseQuantity(lim)
	if err != nil {
		return h, err
	}
	u, err := mutateDeployment(ctx, env, v.Target, "kubectl-set", "", func(c *corev1.Container) error {
		if c.Resources.Limits == nil {
			c.Resources.Limits = corev1.ResourceList{}
		}
		c.Resources.Limits[corev1.ResourceMemory] = q
		if r, ok := c.Resources.Requests[corev1.ResourceMemory]; ok && r.Cmp(q) > 0 {
			c.Resources.Requests[corev1.ResourceMemory] = q
		}
		return nil
	})
	h.Undo = marshalUndo(u)
	return h, err // the rollout is expected to get stuck: don't wait for it
}

func (oomKill) Revert(ctx context.Context, env *Env, h Handle) error {
	return revertDeploy(ctx, env, h, true)
}

// ---- cpu_throttle: CPU limit rolled out far below need (Go services) -----

type cpuThrottle struct{}

func (cpuThrottle) Class() label.FaultClass { return label.CPUThrottle }
func (cpuThrottle) Targets() []string {
	// Go services start fine under a tight CPU limit, so the throttled
	// version actually takes traffic. JVM/.NET/Python/Node would instead
	// fail startup probes and leave the rollout stuck.
	return []string{"frontend", "productcatalogservice", "checkoutservice", "shippingservice"}
}
func (cpuThrottle) Plan(_ string, rng *rand.Rand) map[string]any {
	return map[string]any{"cpu_limit": pick(rng, []string{"10m", "15m", "20m"})}
}

func (cpuThrottle) Inject(ctx context.Context, env *Env, v Variant) (Handle, error) {
	h := Handle{Class: v.Class, Target: v.Target, Params: v.Params, Start: time.Now()}
	lim, err := param[string](v.Params, "cpu_limit")
	if err != nil {
		return h, err
	}
	q, err := resource.ParseQuantity(lim)
	if err != nil {
		return h, err
	}
	u, err := mutateDeployment(ctx, env, v.Target, "kubectl-set", "", func(c *corev1.Container) error {
		c.Resources.Limits[corev1.ResourceCPU] = q
		if r, ok := c.Resources.Requests[corev1.ResourceCPU]; ok && r.Cmp(q) > 0 {
			c.Resources.Requests[corev1.ResourceCPU] = q
		}
		return nil
	})
	h.Undo = marshalUndo(u)
	if err != nil {
		return h, err
	}
	return h, WaitRollout(ctx, env, v.Target, 4*time.Minute)
}

func (cpuThrottle) Revert(ctx context.Context, env *Env, h Handle) error {
	return revertDeploy(ctx, env, h, true)
}

// ---- decoy: benign version bump of an unrelated service (noise) ----------

// DecoyTargets are services whose v0.10.8 rollout is harmless.
var DecoyTargets = []string{"adservice", "emailservice", "shippingservice", "paymentservice", "currencyservice", "productcatalogservice"}

// decoyPool is every service a decoy may roll (each has a same-binary
// v0.10.8 image). Adjacent decoys draw from it; plain decoys keep using
// DecoyTargets so campaign 1 replays identically.
var decoyPool = append(slices.Clone(DecoyTargets), "frontend", "checkoutservice", "recommendationservice", "cartservice")

// calls is Online Boutique's static call graph (caller -> callees).
var calls = map[string][]string{
	"frontend":              {"productcatalogservice", "currencyservice", "cartservice", "checkoutservice", "shippingservice", "recommendationservice", "adservice"},
	"checkoutservice":       {"productcatalogservice", "shippingservice", "paymentservice", "emailservice", "currencyservice", "cartservice"},
	"recommendationservice": {"productcatalogservice"},
	"cartservice":           {"redis-cart"},
}

// Neighbors returns svc's direct callers and callees, sorted.
func Neighbors(svc string) []string {
	set := map[string]bool{}
	for _, c := range calls[svc] {
		set[c] = true
	}
	for caller, cs := range calls {
		if slices.Contains(cs, svc) {
			set[caller] = true
		}
	}
	out := keys(set)
	sort.Strings(out)
	return out
}

// DecoyCandidates lists the services a decoy for target may roll: target's
// neighbors when adjacent (symptoms show there anyway, so a deploy on them is
// the strongest confounder), else the unrelated DecoyTargets.
func DecoyCandidates(target string, adjacent bool) []string {
	if adjacent {
		var out []string
		for _, n := range Neighbors(target) {
			if slices.Contains(decoyPool, n) {
				out = append(out, n)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return slices.DeleteFunc(slices.Clone(DecoyTargets), func(s string) bool { return s == target })
}

// DecoyLogLevel is the benign config edit a config decoy ships with: a new
// version plus a config change, the same shape as a bad rollout.
const DecoyLogLevel = "debug"

// DecoyRollout bumps a service to the identical v0.10.8 image; withConfig
// also sets LOG_LEVEL=debug.
func DecoyRollout(ctx context.Context, env *Env, svc string, withConfig bool) (deployUndo, error) {
	u, err := mutateDeployment(ctx, env, svc, "kubectl-client-side-apply", fmt.Sprintf("deploy %s %s", svc, decoyTag),
		func(c *corev1.Container) error {
			c.Image = withTag(c.Image, decoyTag)
			if withConfig {
				upsertEnv(c, "LOG_LEVEL", DecoyLogLevel)
			}
			return nil
		})
	if err != nil {
		return u, err
	}
	return u, WaitRollout(ctx, env, svc, 4*time.Minute)
}

// upsertEnv sets name=value, adding the variable if the container lacks it.
func upsertEnv(c *corev1.Container, name, value string) {
	for i := range c.Env {
		if c.Env[i].Name == name {
			c.Env[i].Value, c.Env[i].ValueFrom = value, nil
			return
		}
	}
	c.Env = append(c.Env, corev1.EnvVar{Name: name, Value: value})
}

// UndoDecoy rolls a decoy back to the original image.
func UndoDecoy(ctx context.Context, env *Env, u deployUndo) error {
	if err := restoreDeployment(ctx, env, u); err != nil {
		return err
	}
	return WaitRollout(ctx, env, u.Deployment, 4*time.Minute)
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func init() {
	register(badRollout{})
	register(configDrift{})
	register(oomKill{})
	register(cpuThrottle{})
}
