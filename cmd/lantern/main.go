// Command lantern is the investigation CLI. Phase 1 ships only the fixture
// tooling; `investigate` and `eval` arrive in Phase 2.
//
//	lantern fixtures verify [--labels labels] fixtures/v1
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
	fmt.Fprintln(os.Stderr, "usage:\n  lantern fixtures verify [--labels path] <fixtures-dir>\n  lantern eval --split dev|heldout|ci [--method rules|lantern]\n  lantern investigate --incident <id> [--mode replay] [--model none|ranker|local]")
	os.Exit(2)
}
