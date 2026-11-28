package replay

import (
	"strings"
	"testing"
)

func TestDiffDeployment(t *testing.T) {
	a := DeploymentInfo{Name: "frontend", Image: "lantern/frontend:v0.10.7", Replicas: 1,
		Env: map[string]string{"CURRENCY_SERVICE_ADDR": "currencyservice:7000", "PORT": "8080"}, Resources: map[string]string{"limits.cpu": "200m"}}
	b := a
	b.Image = "lantern/frontend:v0.10.8"
	b.Env = map[string]string{"CURRENCY_SERVICE_ADDR": "currencyservice:7001", "PORT": "8080"}
	b.Resources = map[string]string{"limits.cpu": "10m"}
	got := strings.Join(diffDeployment(a, b), "\n")
	for _, want := range []string{"image lantern/frontend:v0.10.7 -> lantern/frontend:v0.10.8", `env.CURRENCY_SERVICE_ADDR "currencyservice:7000" -> "currencyservice:7001"`, `resources.limits.cpu "200m" -> "10m"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "PORT") {
		t.Errorf("unchanged env reported:\n%s", got)
	}
	if d := diffDeployment(a, a); len(d) != 0 {
		t.Errorf("identical deployments diff: %v", d)
	}
}

func TestDiffConfigMap(t *testing.T) {
	a := map[string]string{"Corefile": ".:53 {\n    errors\n    kubernetes cluster.local\n}"}
	b := map[string]string{"Corefile": ".:53 {\n    errors\n    template IN ANY boutique.svc.cluster.local {\n    kubernetes cluster.local\n}"}
	d := diffConfigMap(a, b)
	if len(d) != 1 || !strings.Contains(d[0], "+     template IN ANY") {
		t.Fatalf("unexpected diff %v", d)
	}
	if r := diffConfigMap(b, a); len(r) != 1 || !strings.Contains(r[0], "- ") {
		t.Fatalf("unexpected reverse diff %v", r)
	}
}

func TestSeverity(t *testing.T) {
	cases := map[string]string{
		`{"severity":"error","message":"boom"}`: "error",
		`level=warn msg="slow"`:                 "warn",
		`2026-11-28 WARNING retrying`:           "warn",
		`plain text`:                            "",
	}
	for line, want := range cases {
		if got := severity(map[string]string{}, line); got != want {
			t.Errorf("severity(%q) = %q, want %q", line, got, want)
		}
	}
	if got := severity(map[string]string{"detected_level": "ERROR"}, "x"); got != "error" {
		t.Errorf("detected_level ignored: %q", got)
	}
}

func TestInfraFilter(t *testing.T) {
	for _, n := range []string{"faultgate", "faultgate-7d9c4-x", "toxiproxy-api", "currencyservice-direct", "kube-root-ca.crt"} {
		if !isInfra(n, nil) {
			t.Errorf("%q should be infra", n)
		}
	}
	for _, n := range []string{"frontend", "frontend-edge", "redis-cart", "currencyservice"} {
		if isInfra(n, nil) {
			t.Errorf("%q should not be infra", n)
		}
	}
}

func TestAlertService(t *testing.T) {
	cases := []struct {
		l    map[string]string
		want string
	}{
		{map[string]string{"service": "frontend"}, "frontend"},
		{map[string]string{"service": "kps-kube-state-metrics", "pod": "cartservice-86c46b6466-csvmg"}, "cartservice"},
		{map[string]string{"service": "kps-kube-state-metrics", "deployment": "checkoutservice"}, "checkoutservice"},
	}
	for _, c := range cases {
		if got := AlertService(c.l); got != c.want {
			t.Errorf("AlertService(%v) = %q, want %q", c.l, got, c.want)
		}
	}
	if appAlertLabels(map[string]string{"alertname": "KubePodCrashLooping", "namespace": "boutique", "pod": "loadgenerator-5748774f85-tkp5c"}) {
		t.Error("loadgenerator alerts must be excluded")
	}
}
