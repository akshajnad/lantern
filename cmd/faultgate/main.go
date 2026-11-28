// Command faultgate is Lantern's fault-injecting proxy (ADR-011). It runs
// permanently in passthrough in front of selected services; the chaos
// injector drives it through the admin API.
//
//	faultgate -config /etc/faultgate/config.json
//
// The admin token is read from $FAULTGATE_ADMIN_TOKEN, overriding the config.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/akshajnad/lantern/internal/faultgate"
)

func main() {
	path := flag.String("config", "/etc/faultgate/config.json", "config file")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	b, err := os.ReadFile(*path)
	if err != nil {
		log.Error("read config", "err", err)
		os.Exit(1)
	}
	var cfg faultgate.Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		log.Error("parse config", "err", err)
		os.Exit(1)
	}
	if t := os.Getenv("FAULTGATE_ADMIN_TOKEN"); t != "" {
		cfg.AdminToken = t
	}
	if cfg.AdminToken == "" {
		log.Error("refusing to start without an admin token")
		os.Exit(1)
	}
	g, err := faultgate.New(cfg)
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	if err := g.Start(); err != nil {
		log.Error("start", "err", err)
		os.Exit(1)
	}
	log.Info("faultgate up", "listeners", len(cfg.Listeners), "admin", g.AdminAddr())

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
	case err := <-g.Errors():
		log.Error("serve", "err", err)
	}
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	g.Close(sctx)
}
