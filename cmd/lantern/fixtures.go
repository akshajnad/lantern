package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/akshajnad/lantern/internal/chaos/label"
	"github.com/akshajnad/lantern/internal/replay"
)

func fixturesVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	labelsDir := fs.String("labels", "labels", "label file, or directory holding dev.jsonl and heldout.jsonl")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("want exactly one fixtures directory")
	}
	root := fs.Arg(0)

	labels := map[string]label.Label{}
	files := []string{filepath.Join(*labelsDir, "dev.jsonl"), filepath.Join(*labelsDir, "heldout.jsonl")}
	if fi, err := os.Stat(*labelsDir); err == nil && !fi.IsDir() {
		files = []string{*labelsDir} // a single label file, e.g. labels/ci.jsonl
	}
	for _, f := range files {
		ls, err := label.ReadFile(f)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, l := range ls {
			labels[l.IncidentID] = l
		}
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	type row struct{ n, bytes int64 }
	byClass := map[label.FaultClass]*row{}
	bySplit := map[label.Split]int{}
	var problems []string
	seen := map[string]bool{}
	var maxBytes int64
	for _, e := range entries {
		if !e.IsDir() || strings.HasSuffix(e.Name(), ".tmp") {
			continue
		}
		id := e.Name()
		seen[id] = true
		fx, err := replay.Load(filepath.Join(root, id))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", id, err))
			continue
		}
		for _, p := range replay.Verify(fx) {
			problems = append(problems, fmt.Sprintf("%s: %s", id, p))
		}
		l, ok := labels[id]
		if !ok {
			problems = append(problems, id+": fixture has no label")
			continue
		}
		if l.Impact != label.ImpactVerified {
			problems = append(problems, fmt.Sprintf("%s: fixture exists but label impact is %s", id, l.Impact))
		}
		if !fx.Manifest.Window.Contains(l.Start) || !fx.Manifest.Window.Contains(l.End) {
			problems = append(problems, id+": fault interval not inside the recorded window")
		}
		fired := false
		for _, a := range fx.Alerts {
			if !a.FiringAt.Before(l.Start.Add(-30*time.Second)) && a.FiringAt.Before(l.End.Add(time.Minute)) {
				fired = true
			}
		}
		if !fired {
			problems = append(problems, id+": no alert fired during the fault")
		}
		var size int64
		for _, f := range fx.Manifest.Files {
			size += f.Bytes
		}
		maxBytes = max(maxBytes, size)
		if byClass[l.FaultClass] == nil {
			byClass[l.FaultClass] = &row{}
		}
		byClass[l.FaultClass].n++
		byClass[l.FaultClass].bytes += size
		bySplit[l.Split]++
	}
	missing := 0
	for id, l := range labels {
		if l.Impact == label.ImpactVerified && !seen[id] {
			problems = append(problems, id+": verified label has no fixture")
			missing++
		}
	}

	fmt.Printf("%-14s %5s %10s\n", "CLASS", "N", "AVG_MB")
	total := int64(0)
	for _, c := range label.AllClasses {
		r := byClass[c]
		if r == nil {
			fmt.Printf("%-14s %5d %10s\n", c, 0, "-")
			continue
		}
		total += r.n
		fmt.Printf("%-14s %5d %10.2f\n", c, r.n, float64(r.bytes)/float64(r.n)/1e6)
	}
	fmt.Printf("%-14s %5d   (dev %d, heldout %d; largest %.2f MB)\n", "TOTAL", total, bySplit[label.Dev], bySplit[label.HeldOut], float64(maxBytes)/1e6)
	noImpact := 0
	for _, l := range labels {
		if l.Impact == label.ImpactNone {
			noImpact++
		}
	}
	fmt.Printf("labels: %d total, %d no_impact (excluded from scoring)\n", len(labels), noImpact)
	if len(problems) > 0 {
		sort.Strings(problems)
		fmt.Println("\nPROBLEMS:")
		for _, p := range problems {
			fmt.Println("  " + p)
		}
		return fmt.Errorf("%d problems", len(problems))
	}
	fmt.Println("OK: every fixture verified, labelled, and leak-free")
	return nil
}
