package chaos

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/akshajnad/lantern/internal/chaos/label"
)

func TestAllEightClassesRegistered(t *testing.T) {
	if got := Classes(); len(got) != len(label.AllClasses) {
		t.Fatalf("registered %v, want all of %v", got, label.AllClasses)
	}
}

func TestPlanVariantDeterministicAndValid(t *testing.T) {
	svcRe := regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	for _, c := range Classes() {
		seen := map[string]bool{}
		for seed := range int64(40) {
			a, err := PlanVariant(c, seed)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := PlanVariant(c, seed)
			if a.Target != b.Target || len(a.Params) != len(b.Params) {
				t.Fatalf("%s seed %d not deterministic: %+v vs %+v", c, seed, a, b)
			}
			if !svcRe.MatchString(a.Target) {
				t.Fatalf("%s: bad target %q", c, a.Target)
			}
			m := label.ExpectedMitigationFor(c, a.Target)
			if m.Action == "" {
				t.Fatalf("%s: no mitigation", c)
			}
			seen[a.Target] = true
		}
		f, _ := Get(c)
		if len(f.Targets()) > 1 && len(seen) < 2 {
			t.Errorf("%s: 40 seeds only ever picked %v", c, seen)
		}
	}
}

func TestWrongPort(t *testing.T) {
	cases := map[string]string{"currencyservice:7000": "currencyservice:7001", "redis-cart:6379": "redis-cart:6380"}
	for in, want := range cases {
		if got, err := wrongPort(in); err != nil || got != want {
			t.Errorf("wrongPort(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := wrongPort("noport"); err == nil {
		t.Error("expected error for address without port")
	}
}

func TestWithTag(t *testing.T) {
	cases := map[string]string{
		"lantern/frontend:v0.10.7":                  "lantern/frontend:v0.10.8",
		"lantern/frontend":                          "lantern/frontend:v0.10.8",
		"registry.local:5000/lantern/frontend:v1.0": "registry.local:5000/lantern/frontend:v0.10.8",
	}
	for in, want := range cases {
		if got := withTag(in, "v0.10.8"); got != want {
			t.Errorf("withTag(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInsertBadRecordAgainstKindCorefile(t *testing.T) {
	b, err := os.ReadFile("testdata/Corefile.kind-v0.33")
	if err != nil {
		t.Fatal(err)
	}
	out, err := InsertBadRecord(string(b), "currencyservice", "10.96.200.17")
	if err != nil {
		t.Fatal(err)
	}
	tmpl := strings.Index(out, "template IN A boutique.svc.cluster.local")
	k8s := strings.Index(out, "kubernetes cluster.local")
	if tmpl < 0 || k8s < 0 || tmpl > k8s {
		t.Fatalf("template must precede the kubernetes plugin:\n%s", out)
	}
	for _, want := range []string{
		`match "^currencyservice\.boutique\.svc\.cluster\.local\.$"`,
		`answer "{{ .Name }} 5 IN A 10.96.200.17"`,
		"fallthrough\n    }",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	re := regexp.MustCompile(`^currencyservice\.boutique\.svc\.cluster\.local\.$`)
	if !re.MatchString("currencyservice.boutique.svc.cluster.local.") || re.MatchString("currencyservice-direct.boutique.svc.cluster.local.") {
		t.Fatal("regex scope wrong")
	}
	if strings.Count(out, "{") != strings.Count(out, "}") {
		t.Fatal("unbalanced braces")
	}
}

func TestDecoysNeverTargetTLSEdge(t *testing.T) {
	for _, d := range DecoyTargets {
		if d == "frontend-edge" || d == "redis-cart" {
			t.Fatalf("decoy %q is not a Deployment we roll", d)
		}
	}
}

func TestPlanVariantForPlansParamsForThatTarget(t *testing.T) {
	for _, c := range []label.FaultClass{label.BadRollout, label.ConfigDrift} {
		f, err := Get(c)
		if err != nil {
			t.Fatal(err)
		}
		for _, target := range f.Targets() {
			for seed := int64(0); seed < 20; seed++ {
				v, err := PlanVariantFor(c, seed, target)
				if err != nil {
					t.Fatal(err)
				}
				env, _ := v.Params["env"].(string)
				if v.Target != target || !slices.Contains(depEnv[target], env) {
					t.Fatalf("%s/%s seed %d: env %q is not one of %s's variables %v", c, target, seed, env, target, depEnv[target])
				}
			}
		}
	}
	if _, err := PlanVariantFor(label.BadRollout, 1, "not-a-service"); err == nil {
		t.Fatal("unknown target accepted")
	}
}

func TestDecoyCandidates(t *testing.T) {
	adj := DecoyCandidates("checkoutservice", true)
	if len(adj) == 0 || slices.Contains(adj, "checkoutservice") {
		t.Fatalf("adjacent decoys for checkoutservice: %v", adj)
	}
	for _, d := range adj {
		if !slices.Contains(Neighbors("checkoutservice"), d) || !slices.Contains(decoyPool, d) {
			t.Fatalf("%s is not a rollable neighbor of checkoutservice", d)
		}
	}
	// redis-cart's only neighbor (cartservice) is rollable.
	if got := DecoyCandidates("redis-cart", true); !slices.Equal(got, []string{"cartservice"}) {
		t.Fatalf("redis-cart adjacent decoys: %v", got)
	}
	// Non-adjacent decoys never include the target or services outside DecoyTargets.
	for _, d := range DecoyCandidates("currencyservice", false) {
		if d == "currencyservice" || !slices.Contains(DecoyTargets, d) {
			t.Fatalf("plain decoy %s", d)
		}
	}
	if !slices.Equal(Neighbors("productcatalogservice"), []string{"checkoutservice", "frontend", "recommendationservice"}) {
		t.Fatalf("productcatalogservice neighbors: %v", Neighbors("productcatalogservice"))
	}
}
