package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/report"
)

// lantern readme [--split dev] [--check]
//
// Regenerates the README results block from eval/reports/*/results.json.
// --check exits non-zero if README.md is out of date (used in CI), so the
// table can't drift from the measured runs or be hand-edited.
func runReadme(args []string) error {
	fs := flag.NewFlagSet("readme", flag.ContinueOnError)
	split := fs.String("split", "dev", "split whose results the README shows")
	labels := fs.String("labels", "", "label file (default labels/<split>.jsonl)")
	reports := fs.String("reports", "eval/reports", "eval report root")
	path := fs.String("readme", "README.md", "README to update")
	check := fs.Bool("check", false, "fail if the README is out of date instead of writing it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *labels == "" {
		*labels = "labels/" + *split + ".jsonl"
	}
	n := 0
	if ls, err := label.ReadFile(*labels); err == nil {
		for _, l := range ls {
			if l.Impact == label.ImpactVerified {
				n++
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	sums, err := report.Latest(*reports, *split, n)
	if err != nil {
		return err
	}
	cur, err := os.ReadFile(*path)
	if err != nil {
		return err
	}
	next, err := report.Splice(string(cur), report.Render(*split, n, sums))
	if err != nil {
		return err
	}
	if strings.Contains(next, report.HeldBegin) {
		if next, err = spliceHeldOut(next, *reports); err != nil {
			return err
		}
	}
	if *check {
		if next != string(cur) {
			return fmt.Errorf("%s is out of date: run `make readme` (the results table is generated, never hand-edited)", *path)
		}
		return nil
	}
	if next == string(cur) {
		fmt.Fprintln(os.Stderr, "README up to date")
		return nil
	}
	fmt.Fprintf(os.Stderr, "README updated from %d method(s) on %s (n=%d)\n", len(sums), *split, n)
	return os.WriteFile(*path, []byte(next), 0o644)
}

// spliceHeldOut renders the held-out block: the newest complete run per
// method on labels/heldout.jsonl, and how many held-out runs were ever made.
func spliceHeldOut(readme, reports string) (string, error) {
	n := 0
	if ls, err := label.ReadFile("labels/heldout.jsonl"); err == nil {
		for _, l := range ls {
			if l.Impact == label.ImpactVerified {
				n++
			}
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	runs, methods := 0, map[string]bool{}
	if b, err := os.ReadFile("eval/heldout_runs.jsonl"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			var r struct {
				Method string `json:"method"`
			}
			if line != "" && json.Unmarshal([]byte(line), &r) == nil {
				runs++
				methods[r.Method] = true
			}
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	sums, err := report.Latest(reports, string(label.HeldOut), n)
	if err != nil {
		return "", err
	}
	return report.SpliceBlock(readme, report.HeldBegin, report.HeldEnd, report.RenderHeldOut(n, runs, len(methods), sums))
}
