# Lantern architecture

```
             ┌──────────────── kind cluster (colima VM) ─────────────────┐
 Locust ──TLS edge──▶ frontend ──▶ faultgate/toxiproxy ──▶ backend svcs  │
             │   OTel SDK spans/logs ──▶ OTel Collector ─┬─▶ Tempo        │
             │   cAdvisor/KSM/app metrics ──▶ Prometheus ├─▶ Loki         │
             │   k8s events (k8sobjects) ────────────────┘                │
             │   PrometheusRules ──▶ Alertmanager ──webhook──┐            │
             └───────────────────────────────────────────────┼────────────┘
   chaos CLI ── inject/verify/revert ── labels.jsonl          │
   recorder  ── snapshot window ──▶ fixtures/v1/<id>/          │
                                                              ▼
                                ┌──────────── lantern ─────────────────────┐
                                │ Intake/Grouper → Topology → ┬ LogClusters│
                                │                             ├ MetricAnom │
                                │                             ├ TraceDiff  │
                                │                             └ ChangeDiff │
                                │   → Ranker (scores + LLM adjudication,   │
                                │      cited evidence IDs) → Mitigator     │
                                │      (dry-run, autonomy gate) → Scribe   │
                                └──────────────┬───────────────────────────┘
                                               │ MCP (read-only)
                                ┌──────────────▼───────────────────────────┐
                                │ obs-mcp: query_logs query_metrics        │
                                │   get_trace list_changes get_topology    │
                                │ allow/deny · audit log · size caps       │
                                │ backends: live (Loki/Prom/Tempo/K8s)     │
                                │           replay (fixtures) · cloud (P3) │
                                └──────────────────────────────────────────┘
```

## Components

### Testbed (`deploy/`)
- `deploy/kind/cluster.yaml`: one control-plane node and one worker.
- `deploy/helm/`: values for kube-prometheus-stack (trimmed), Loki (Monolithic, filesystem storage), Tempo (monolithic), and opentelemetry-collector (a daemonset for logs and OTLP, plus a single-replica deployment for k8s events).
- `deploy/boutique/`: a kustomize overlay on Online Boutique v0.10.7 that enables tracing, inserts the permanent fault proxies, and trims resource requests.

### Chaos (`cmd/chaos`, `internal/chaos`)
`Fault` interface: `Inject(ctx, Variant) (Handle, error)`, `Verify(ctx, Handle) error`, `Revert(ctx, Handle) error`.

Every injection writes a label to `labels/<split>.jsonl`:

```json
{"incident_id":"inc_7f3a9c","fault_class":"oom","target_service":"cartservice",
 "start":"…","end":"…","params":{"memory_limit":"48Mi"},
 "expected_mitigation":{"action":"rollback","target":"deployment/cartservice"},
 "variant_seed":1234,"split":"dev","impact":"verified"}
```

### Replay fixtures (`internal/replay`, `fixtures/v1/`)
`fixtures/v1/<incident_id>/` contains:
- `manifest.json`: schema version, window, alert time, checksums
- `alerts.json`
- `logs.jsonl.zst`
- `metrics.jsonl.zst`
- `traces.jsonl.zst`
- `events.jsonl.zst`
- `changes.json`

Labels are never stored inside the fixture directory.

### obs-mcp (`cmd/obs-mcp`, `internal/mcp`, `internal/adapters`)
Built on the `modelcontextprotocol/go-sdk` v1.8.0 typed tools, with a shared `Backend` interface. Every result item carries an evidence ID (`ev:<kind>:<short-hash>`) that the Ranker must cite. Middleware chain: identify agent → allow/deny check → time clamp (replay) → call → size cap → audit record.

### Agent graph (`internal/graph`, `internal/agents/...`)
ADK Go v2 workflow. Deterministic nodes are `workflow.NewFunctionNode`. The Ranker's adjudicator is an LLM agent node. The L2 approval gate is a `workflow.NewRequestInputEvent` interrupt. The budget guard wraps every LLM call.

### Eval (`eval/`)
The harness iterates over fixtures, runs `lantern investigate --mode replay`, scores each run against its label, and writes `eval/reports/<run_id>/{results.json,results.md,confusion.md,runs.jsonl}`. `make readme` renders the README table from the newest `results.json`.
