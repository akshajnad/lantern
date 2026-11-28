// Command chaos is Lantern's fault injector. It breaks the Online Boutique
// testbed in known ways and records ground-truth labels.
//
//	chaos setup              create edge PKI + proxy secrets (idempotent)
//	chaos doctor             check steady state (all pods ready, no alerts)
//	chaos inject <class> ... inject one fault, wait for impact, revert
//	chaos revert --all       revert every fault recorded in the active state
//	chaos smoke              inject/verify/revert each class once
//	chaos campaign --count N run N labelled incidents and record fixtures
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

type command struct {
	name    string
	summary string
	run     func(ctx context.Context, args []string) error
}

var commands = []command{
	{"setup", "create edge PKI and proxy secrets (idempotent)", runSetup},
	{"doctor", "check steady state (deployments available, no app alerts)", runDoctor},
	{"inject", "inject one fault, verify impact, revert, write label", runInject},
	{"revert", "revert everything in the active state (--all)", runRevert},
	{"smoke", "inject/verify/revert every class once", runSmoke},
	{"campaign", "record N labelled incidents with fixtures (resumable)", runCampaign},
	{"gate", "show faultgate listener state", runGate},
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: chaos <command> [flags]\n\ncommands:")
	for _, c := range commands {
		fmt.Fprintf(os.Stderr, "  %-10s %s\n", c.name, c.summary)
	}
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for _, c := range commands {
		if c.name == os.Args[1] {
			if err := c.run(ctx, os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "chaos %s: %v\n", c.name, err)
				os.Exit(1)
			}
			return
		}
	}
	usage()
	os.Exit(2)
}
