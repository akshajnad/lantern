// Command adkgraph is the ADR-001 spike: it proves that ADK Go v2.8.0 can run
// Lantern's graph shape before we build on it.
//
//	START ─┬─> sig_logs ────┐
//	       ├─> sig_metrics ─┼─> join ─> format ─> ranker (LLM) ─> approve (HITL)
//	       └─> sig_changes ─┘
//
// Pass criteria (ADR-001 kill criterion):
//  1. fan-out / fan-in with deterministic function nodes,
//  2. those nodes read data through an MCP server (official go-sdk),
//  3. an LLM agent node backed by local Ollama via openaimodel,
//  4. a human-in-the-loop interrupt that pauses and then resumes.
//
// Run: go run ./spikes/adkgraph            (needs `ollama serve` + gemma4:e4b)
//
//	go run ./spikes/adkgraph -llm=false   (graph + MCP + HITL only)
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// ---- toy obs MCP server -------------------------------------------------

type queryIn struct {
	Service string `json:"service" jsonschema:"service to query"`
}
type queryOut struct {
	Facts []string `json:"facts"`
}

func newToyServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "toy-obs", Version: "v0.0.1"}, nil)
	data := map[string][]string{
		"query_logs":    {"ev:log:a1 cartservice 'Can't access cart storage' x412", "ev:log:a2 frontend 'failed to get cart' x398"},
		"query_metrics": {"ev:met:b1 redis-cart memory working set at 100% of limit", "ev:met:b2 cartservice p95 latency 4.1s (baseline 18ms)"},
		"list_changes":  {"ev:chg:c1 deployment/redis-cart memory limit 256Mi -> 48Mi at T-3m"},
	}
	for name, facts := range data {
		f := facts
		mcp.AddTool(s, &mcp.Tool{Name: name, Description: "toy " + name},
			func(_ context.Context, _ *mcp.CallToolRequest, in queryIn) (*mcp.CallToolResult, queryOut, error) {
				return nil, queryOut{Facts: f}, nil
			})
	}
	return s
}

// ---- graph ------------------------------------------------------------

func signalNode(cs *mcp.ClientSession, name, toolName string) *workflow.FunctionNode {
	return workflow.NewFunctionNode(name, func(ctx agent.Context, _ any) ([]string, error) {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: toolName, Arguments: queryIn{Service: "frontend"}})
		if err != nil {
			return nil, err
		}
		var out queryOut
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, err
		}
		return out.Facts, nil
	}, workflow.NodeConfig{})
}

func main() {
	useLLM := flag.Bool("llm", true, "run the ranker on Ollama")
	ollamaURL := flag.String("ollama", "http://localhost:11434/v1", "Ollama OpenAI-compatible base URL")
	modelID := flag.String("model", "gemma4:e4b", "Ollama model")
	flag.Parse()
	ctx := context.Background()

	// MCP: server and client over in-memory transports.
	st, ct := mcp.NewInMemoryTransports()
	if _, err := newToyServer().Connect(ctx, st, nil); err != nil {
		log.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "lantern-spike"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer cs.Close()

	sigLogs := signalNode(cs, "sig_logs", "query_logs")
	sigMetrics := signalNode(cs, "sig_metrics", "query_metrics")
	sigChanges := signalNode(cs, "sig_changes", "list_changes")
	join := workflow.NewJoinNode("join")
	format := workflow.NewFunctionNode("format", func(_ agent.Context, in map[string]any) (string, error) {
		keys := make([]string, 0, len(in))
		for k := range in {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var sb strings.Builder
		sb.WriteString("Evidence:\n")
		for _, k := range keys {
			fmt.Fprintf(&sb, "[%s] %v\n", k, in[k])
		}
		return sb.String(), nil
	}, workflow.NodeConfig{})

	var ranker workflow.Node
	var subAgents []agent.Agent
	if *useLLM {
		m, err := openaimodel.NewModel(ctx, *modelID, &openaimodel.ClientConfig{APIKey: "ollama", BaseURL: *ollamaURL})
		if err != nil {
			log.Fatal(err)
		}
		a, err := llmagent.New(llmagent.Config{
			Name:  "ranker",
			Model: m,
			Instruction: "You are an SRE. From the evidence, name the single most likely root cause " +
				"in one sentence and cite the evidence IDs (ev:...) you relied on.",
		})
		if err != nil {
			log.Fatal(err)
		}
		subAgents = append(subAgents, a)
		if ranker, err = workflow.NewAgentNode(a, workflow.NodeConfig{}); err != nil {
			log.Fatal(err)
		}
	} else {
		ranker = workflow.NewFunctionNode("ranker", func(_ agent.Context, in string) (string, error) {
			return "rules: redis-cart OOM (ev:met:b1, ev:chg:c1)\n" + in, nil
		}, workflow.NodeConfig{})
	}

	approve := workflow.NewEmittingFunctionNode("approve",
		func(ctx agent.Context, hypothesis any, emit func(*session.Event) error) (string, error) {
			resp, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{
				InterruptID: "approve-rollback",
				Message:     fmt.Sprintf("L2 gate: approve `kubectl rollout undo deployment/redis-cart`? hypothesis=%v", hypothesis),
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("approval response: %v", resp), nil
		},
		// Re-entry mode: the gate node itself re-runs with the human's reply.
		// The engine default (handoff) would route the reply to a successor,
		// and this node has none, so the resume would silently do nothing.
		workflow.NodeConfig{RerunOnResume: new(true)})

	eb := workflow.NewEdgeBuilder()
	eb.AddFanOut(workflow.Start, sigLogs, sigMetrics, sigChanges)
	eb.AddFanIn(join, sigLogs, sigMetrics, sigChanges)
	eb.Add(join, format)
	eb.Add(format, ranker)
	eb.Add(ranker, approve)

	root, err := workflowagent.New(workflowagent.Config{
		Name: "lantern_spike", Description: "ADR-001 spike", Edges: eb.Build(), SubAgents: subAgents,
	})
	if err != nil {
		log.Fatal(err)
	}
	r, err := runner.New(runner.Config{AppName: "lantern", Agent: root, SessionService: session.InMemoryService(), AutoCreateSession: true})
	if err != nil {
		log.Fatal(err)
	}

	const user, sid = "spike", "s1"
	start := time.Now()
	interrupt := drive(ctx, r, user, sid, genai.NewContentFromText("alert: frontend 5xx burn rate", genai.RoleUser))
	if interrupt == "" {
		log.Fatal("FAIL: workflow finished without raising the HITL interrupt")
	}
	fmt.Printf("\n== paused on interrupt %q after %s; sending approval ==\n\n", interrupt, time.Since(start).Round(time.Millisecond))

	reply := genai.NewContentFromFunctionResponse(workflow.WorkflowInputFunctionCallName, map[string]any{"response": "approved"}, genai.RoleUser)
	reply.Parts[0].FunctionResponse.ID = interrupt
	if again := drive(ctx, r, user, sid, reply); again != "" {
		log.Fatalf("FAIL: interrupted again (%s) after resume", again)
	}
	if !strings.Contains(lastOutput, "approval response: approved") {
		log.Fatalf("FAIL: approve node did not complete with the human's answer (last output %q)", lastOutput)
	}
	fmt.Printf("\nPASS: fan-out/fan-in + MCP + %s + HITL resume in %s\n",
		map[bool]string{true: "Ollama LLM node", false: "rules ranker"}[*useLLM], time.Since(start).Round(time.Millisecond))
}

var lastOutput string

// drive runs one turn and prints node outputs. It returns the interrupt ID if
// the workflow paused for input.
func drive(ctx context.Context, r *runner.Runner, user, sid string, msg *genai.Content) string {
	var interrupt string
	for ev, err := range r.Run(ctx, user, sid, msg, agent.RunConfig{}) {
		if err != nil {
			log.Fatalf("run error: %v", err)
		}
		if ev.RequestedInput != nil {
			interrupt = ev.RequestedInput.InterruptID
		}
		if os.Getenv("SPIKE_DEBUG") != "" {
			fmt.Printf("  ev author=%s output=%v reqInput=%v content=%v err=%s\n", ev.Author, ev.Output != nil, ev.RequestedInput != nil, ev.Content != nil, ev.ErrorMessage)
		}
		if ev.Output != nil {
			lastOutput = fmt.Sprint(ev.Output)
			fmt.Printf("[%s] output: %v\n", ev.Author, truncate(fmt.Sprint(ev.Output), 300))
		} else if ev.Content != nil && !ev.Partial {
			for _, p := range ev.Content.Parts {
				if p.Text != "" {
					fmt.Printf("[%s] text: %s\n", ev.Author, truncate(p.Text, 300))
				}
			}
		}
	}
	return interrupt
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
