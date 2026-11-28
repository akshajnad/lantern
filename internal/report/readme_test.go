package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/eval"
)

func write(t *testing.T, root, dir string, s eval.Summary) {
	t.Helper()
	p := filepath.Join(root, dir)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(s)
	if err := os.WriteFile(filepath.Join(p, "results.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLatestPicksNewestCompleteRun(t *testing.T) {
	root := t.TempDir()
	t0 := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	write(t, root, "a", eval.Summary{Method: "rules", Split: label.Dev, N: 40, Top1: 0.5, GeneratedAt: t0})
	write(t, root, "b", eval.Summary{Method: "rules", Split: label.Dev, N: 40, Top1: 0.7, GeneratedAt: t0.Add(time.Hour)})
	write(t, root, "c", eval.Summary{Method: "rules", Split: label.Dev, N: 12, Top1: 1, GeneratedAt: t0.Add(2 * time.Hour)})     // partial
	write(t, root, "d", eval.Summary{Method: "rules", Split: label.HeldOut, N: 40, Top1: 1, GeneratedAt: t0.Add(3 * time.Hour)}) // other split
	got, err := Latest(root, "dev", 40)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["rules"].Top1 != 0.7 {
		t.Fatalf("got %+v", got)
	}
}

func TestRenderAndSpliceAreStable(t *testing.T) {
	cit := 1.0
	sums := map[string]eval.Summary{
		"rules":          {Method: "rules", Split: label.Dev, N: 2, Top1: 0.5, PerClass: map[label.FaultClass][3]int{label.OOMKill: {2, 1, 2}}},
		"lantern-ranker": {Method: "lantern-ranker", Split: label.Dev, N: 2, Top1: 1, CitationOK: &cit, Fallbacks: 1},
	}
	block := Render("dev", 2, sums)
	if !strings.Contains(block, "| Lantern | (b) rules only | Target |") {
		t.Fatalf("columns out of order:\n%s", block)
	}
	if !strings.Contains(block, "| oom | 2 | — | 1/2 |") || !strings.Contains(block, "1 of 2") || !strings.Contains(block, "| n/a |") {
		t.Fatalf("missing per-class / fallback cells:\n%s", block)
	}
	readme := "# x\n\n" + Begin + "\nstale\n" + End + "\n\n## Docs\n"
	once, err := Splice(readme, block)
	if err != nil {
		t.Fatal(err)
	}
	twice, _ := Splice(once, block)
	if once != twice || strings.Contains(once, "stale") || !strings.HasSuffix(once, "\n\n## Docs\n") {
		t.Fatalf("splice not idempotent:\n%s", once)
	}
	if _, err := Splice("# no markers\n", block); err == nil {
		t.Fatal("missing markers accepted")
	}
}

func TestEmptyRenderShowsNoNumbers(t *testing.T) {
	block := Render("dev", 23, nil)
	for _, l := range strings.Split(block, "\n") {
		if strings.HasPrefix(l, "| ") && !strings.HasPrefix(l, "| Metric") && !strings.Contains(l, "| — |") {
			t.Fatalf("unmeasured table shows a value: %q", l)
		}
	}
}
