package mcpclient

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/akshajnad/lantern/internal/mcpserver"
	"github.com/akshajnad/lantern/internal/obs/replaybackend"
	"github.com/akshajnad/lantern/internal/replay"
	"github.com/akshajnad/lantern/internal/signals"
)

// Signals computed through MCP must equal signals computed directly.
func TestSignalsOverMCPMatchDirect(t *testing.T) {
	entries, err := os.ReadDir("../../../fixtures/ci")
	if err != nil {
		t.Skip("no CI fixtures")
	}
	ctx := context.Background()
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		fx, err := replay.Load(filepath.Join("../../../fixtures/ci", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		clock := replaybackend.WithClock(func() time.Time { return replaybackend.InvestigationStart(fx) })
		direct, err := signals.All(ctx, replaybackend.New(fx, clock))
		if err != nil {
			t.Fatal(err)
		}
		audit := mcpserver.NewAuditor(nil)
		srv := mcpserver.New(replaybackend.New(fx, clock), mcpserver.Options{Audit: audit, AgentMaxResultBytes: map[string]int{"signals": 64 << 20}})
		st, ct := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, st, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "signals"}, nil).Connect(ctx, ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		b := New(cs)
		viaMCP, err := signals.All(ctx, b)
		cs.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(direct.Facts) != len(viaMCP.Facts) {
			t.Fatalf("%s: %d facts direct vs %d via MCP", e.Name(), len(direct.Facts), len(viaMCP.Facts))
		}
		for i := range direct.Facts {
			if direct.Facts[i].Signal != viaMCP.Facts[i].Signal || direct.Facts[i].Detail != viaMCP.Facts[i].Detail {
				t.Fatalf("%s: fact %d differs:\n%+v\n%+v", e.Name(), i, direct.Facts[i], viaMCP.Facts[i])
			}
		}
		seen := b.SeenIDs()
		for _, f := range viaMCP.Facts {
			for _, id := range f.Evidence {
				if !seen[id] {
					t.Fatalf("%s: fact cites %s, which no tool returned", e.Name(), id)
				}
			}
		}
		if len(audit.Records()) < 6 {
			t.Fatalf("expected every read audited, got %d records", len(audit.Records()))
		}
		return // one fixture is enough for an equivalence check
	}
}
