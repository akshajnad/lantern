package main

import (
	"flag"
	"fmt"
	"os"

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
