// Command obs-mcp is Lantern's read-only observability MCP server.
//
//	obs-mcp --mode replay --fixture fixtures/ci/inc_... [--http :8090] [--audit audit.jsonl] [--policy policy.json]
//
// Default transport is stdio (an agent spawns it); --http serves streamable
// HTTP. Live mode (Loki/Prometheus/Tempo/K8s) is the next backend.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/akshajnad/lantern/internal/mcpserver"
	"github.com/akshajnad/lantern/internal/obs"
	"github.com/akshajnad/lantern/internal/obs/livebackend"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
)

func main() {
	mode := flag.String("mode", "replay", "backend: replay | live (kind-lantern testbed)")
	fixture := flag.String("fixture", "", "fixture directory (replay mode)")
	httpAddr := flag.String("http", "", "serve streamable HTTP on this address instead of stdio")
	auditPath := flag.String("audit", "", "append audit records (JSONL) to this file")
	policyPath := flag.String("policy", "", "JSON policy {allow:{agent:[tools]}, deny:{...}}")
	maxBytes := flag.Int("max-result-bytes", 64<<10, "cap on a single tool result")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil)) // stdout is the MCP channel

	var backend obs.Backend
	switch *mode {
	case "replay":
		if *fixture == "" {
			fail(log, "replay mode needs --fixture")
		}
		fx, err := replay.Load(*fixture)
		if err != nil {
			fail(log, err.Error())
		}
		backend = replaybackend.New(fx)
	case "live":
		lb, err := livebackend.New()
		if err != nil {
			fail(log, err.Error())
		}
		backend = lb
	default:
		fail(log, fmt.Sprintf("unsupported mode %q", *mode))
	}

	opt := mcpserver.Options{MaxResultBytes: *maxBytes}
	if *auditPath != "" {
		f, err := os.OpenFile(*auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			fail(log, err.Error())
		}
		defer f.Close()
		opt.Audit = mcpserver.NewAuditor(f)
	}
	if *policyPath != "" {
		b, err := os.ReadFile(*policyPath)
		if err != nil {
			fail(log, err.Error())
		}
		if err := json.Unmarshal(b, &opt.Policy); err != nil {
			fail(log, "policy: "+err.Error())
		}
	}
	srv := mcpserver.New(backend, opt)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *httpAddr != "" {
		h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil)
		hs := &http.Server{Addr: *httpAddr, Handler: h}
		go func() { <-ctx.Done(); _ = hs.Close() }()
		log.Info("obs-mcp serving", "mode", *mode, "http", *httpAddr)
		if err := hs.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fail(log, err.Error())
		}
		return
	}
	if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		fail(log, err.Error())
	}
}

func fail(log *slog.Logger, msg string) {
	log.Error(msg)
	os.Exit(1)
}
