// Command lantern is the investigation CLI.
//
//	lantern fixtures verify [--labels labels] fixtures/v1
//	lantern eval --split dev --method rules|dump|lantern [--model ranker]
//	lantern investigate --incident <id> [--model ranker]
//	lantern readme [--split dev] [--check]
//	lantern historian   (leave-one-out recall on dev: how often memory alone is right)
//	lantern site [--serve 127.0.0.1:8088]   (the investigation viewer)
//	lantern serve
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) >= 3 && os.Args[1] == "fixtures" && os.Args[2] == "verify" {
		if err := fixturesVerify(os.Args[3:]); err != nil {
			fmt.Fprintln(os.Stderr, "lantern fixtures verify:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 3 && os.Args[1] == "fixtures" && os.Args[2] == "audit" {
		if err := fixturesAudit(os.Args[3:]); err != nil {
			fmt.Fprintln(os.Stderr, "lantern fixtures audit:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "investigate" {
		if err := runInvestigate(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "lantern investigate:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "eval" {
		if err := runEval(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "lantern eval:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "serve" {
		if err := runServe(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "lantern serve:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "historian" {
		if err := runHistorian(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "lantern historian:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "site" {
		if err := runSite(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "lantern site:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "readme" {
		if err := runReadme(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "lantern readme:", err)
			os.Exit(1)
		}
		return
	}
	fmt.Fprintln(os.Stderr, "usage:\n  lantern fixtures verify [--labels path] <fixtures-dir>\n  lantern eval --split dev|heldout|ci [--method rules|lantern]\n  lantern investigate --incident <id> [--mode replay] [--model none|ranker|local]\n  lantern readme [--split dev] [--check]\n  lantern historian [--fixtures fixtures/v1]\n  lantern site [--out site] [--serve 127.0.0.1:8088]\n  lantern serve   (Cloud Run: Eventarc alerts -> investigation -> BigQuery)")
	os.Exit(2)
}
