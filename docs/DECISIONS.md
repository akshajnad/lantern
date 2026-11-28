# Architecture Decision Records

Format: each ADR has Status, Context, Decision, Consequences. Superseded ADRs stay in the file, marked as such.

---

## ADR-001: Agent graph on ADK for Go v2 (`google.golang.org/adk/v2`)
**Status:** Accepted, provisional until the Week 1 spike passes (2026-11-27)

**Context.** Spec prefers Go. ADK Go 2.0 (June 2026) added a graph workflow engine. Current release is v2.8.0 (2026-11-16): `workflow.NewFunctionNode`, `NewEdgeBuilder` with `AddFanOut`/`AddFanIn`/`AddRoutes`, durable human-in-the-loop via `workflow.NewRequestInputEvent`, per-node retry and timeout, and OTel GenAI semconv spans. No explicit stability label on the workflow package, and v2.7/v2.8 each shipped a breaking change.

**Decision.** Use ADK Go v2.8.0, pinned. Wrap it in `internal/graph` so nodes are plain Go functions and ADK types don't leak into domain packages.

**Kill criterion.** The Week 1 spike (`spikes/adkgraph`) must show fan-out/fan-in, one HITL interrupt and resume, an Ollama-backed model, and an MCP toolset, within one working day. If it fails, move the graph to ADK Python 2.x (managed with uv). Go keeps obs-mcp, chaos, the recorder, and the eval harness.

**Consequences.** Single-language core. Requires Go ≥ 1.26.10 (we use 1.27.x). We absorb some API churn on upgrades.

---

## ADR-002: Signal steps are deterministic code, not LLM agents
**Status:** Accepted

**Context.** Log-template clustering, metric anomaly detection, trace critical-path diff and change diff are algorithms. Running them through an LLM adds cost, latency and nondeterminism, and makes evals hard to reproduce.

**Decision.** Signals are deterministic Go function nodes that emit *facts* (evidence items with stable IDs). LLM calls happen in two places only: an optional cheap summary of the evidence pack, and the Ranker's adjudication step. All nodes, deterministic or not, read telemetry only through obs-mcp, so the audit log covers every data access.

**Consequences.** Cost per investigation is dominated by one ranker call. The rules-only baseline (b) falls out for free: it is the deterministic ranker with the LLM step removed.

---

## ADR-003: Record/replay is the evaluation substrate
**Status:** Accepted

**Decision.** obs-mcp serves the same tool contract from live backends or from versioned replay fixtures. All scored evals run in replay. In replay, every query is clamped to `t ≤ alert_time + elapsed_investigation_time`, so the agent can't see the future.

**Consequences.** Evals are deterministic, free of cluster cost, and runnable in CI. Fixture schema changes require a version bump (`fixtures/v<N>/`).

---

## ADR-004: Phase 3 exports a filtered slice of telemetry to Cloud Ops
**Status:** Accepted (owner decision, 2026-11-27)

**Context.** Lantern on Cloud Run can't reach Loki/Prometheus/Tempo running inside kind on a laptop.

**Decision.** During demo windows, the OTel Collector in kind also exports a filtered subset (about 300 metric series, warn+ logs, error and sampled traces, K8s events) to Cloud Logging, Cloud Monitoring and Cloud Trace. A minimal Cloud adapter for obs-mcp moves from phase 4 into phase 3. Alert path: Cloud Monitoring alert policy → Pub/Sub → Eventarc → Cloud Run.

**Consequences.** A live, real cloud investigation, not a replay. Expected spend < $5 of credits. Each resource gets a cost estimate and owner approval before it's created.

---

## ADR-005: Leakage controls for ground truth
**Status:** Accepted

**Decision.**
- Fault proxies (toxiproxy, faultgate, TLS edge) are deployed permanently in passthrough, so injection never shows up as a topology or deploy change.
- The recorder strips chaos fingerprints: managedFields manager names, `lantern.chaos/*` annotations, and the injector's own logs and spans.
- Incident IDs are opaque (random), not derived from the fault class.
- Labels live outside the fixture directory, and held-out labels live in a separate file the agent process never opens.
- Variants include decoy changes (benign rollouts of unrelated services) and load spikes, so "blame the newest deploy" doesn't win by default.

**Consequences.** Accuracy numbers can be defended under questioning. Leakage tests run in CI: grep fixtures for chaos fingerprints.

---

## ADR-006: Every injection must prove impact
**Status:** Accepted

**Decision.** `chaos verify` requires at least one alert to fire within the variant's verify window. Incidents with no alert are labelled `no_impact`, excluded from scoring, and counted in the report.

---

## ADR-007: Dataset split and held-out discipline
**Status:** Accepted

**Decision.** Assign splits at generation time by seeded hash: 2/3 dev, 1/3 held-out. Phase 1 yields 40/20 and phase 4 brings it to 80/40. `make eval` defaults to `dev`. Held-out runs need an explicit `--split heldout`, and every held-out run is appended to `eval/heldout_runs.jsonl` and its count is reported alongside the results.

---

## ADR-008: Reported numbers are measured, never invented
**Status:** Accepted

**Context.** The project's audience is engineers who will ask to see the run behind any number.

**Decision.**
- The README results table is generated from `eval/reports/<run>/results.json` by `make readme` and never hand-edited.
- Metrics with no measurement show `—`.
- Targets appear only in a column labelled *Target*.
- Unbuilt ideas appear only in a **Roadmap** section marked as planned.
- Synthetic *inputs* (chaos incidents, Locust load) are part of the method and are labelled as such.

---

## ADR-009: Models are configuration, with a dated price table
**Status:** Accepted

**Decision.** `config/models.yaml` maps roles to model IDs: `summarizer` → `gemini-3.1-flash-lite`, `ranker` → `gemini-3.8-flash`, `local` → Ollama `gemma4:e4b`. The `local` backend goes through ADK `openaimodel` against Ollama's `/v1/responses`, with a hand-written `model.LLM` adapter as the fallback. `config/prices.yaml` carries effective-dated prices (gemini-3.8-flash doubles on 2027-01-01). Cost per investigation = measured `usageMetadata` tokens × the price in effect on the run date.

Spend controls:
- LLM responses are cached by prompt hash, so unchanged reruns are free.
- `LANTERN_MAX_SPEND_USD` is a hard stop checked against the ledger.
- Baseline (a) is capped at 100k input tokens and runs on the Batch API. Its latency is not reported.

---

## ADR-010: Fixtures ship as GitHub Release assets, not git-lfs
**Status:** Accepted

**Context.** The git-lfs free tier allows 1 GB of bandwidth per month, and CI would exhaust it.

**Decision.** Each incident is a zstd-compressed directory (target ≤ 2 MB). The full set ships as a `fixtures-v<N>` release asset, with a SHA-256 manifest committed to the repo. An 8-incident CI subset (one per fault class, dev split only) is committed directly.

---

## ADR-011: Custom Go fault proxy (`faultgate`) for TLS and rate-limit faults
**Status:** Accepted (owner decision, 2026-11-27)

**Context.** Online Boutique uses plaintext gRPC and has no quotas, so `tls_expired` and `rate_limit` have no natural injection point. toxiproxy works at L4 and can't emit gRPC status codes.

**Decision.** `cmd/faultgate` is one small Go binary with two modes:
- an h2c reverse proxy in front of selected gRPC services that returns `RESOURCE_EXHAUSTED` (or HTTP 429) for a configurable share of calls;
- a TLS edge in front of `frontend`, used by the load generator, whose certificate comes from a Secret that the injector can rotate to an expired cert.

Both modes run in passthrough at rest (see ADR-005) and are controlled through an admin API that the recorder never captures.

---

## ADR-012: TimesFM 2.5, not 3.0
**Status:** Accepted (phase 4)

**Decision.** Use TimesFM 2.5 (Apache-2.0) through `timesfm[mlx]` in a uv-managed Python sidecar. TimesFM 3.0 weights carry a non-commercial licence, which is avoidable risk for a public repo. Static thresholds plus robust z-score (MAD) remain the phase 2 detector and the ablation baseline.

---

## ADR-013: Scope cuts
**Status:** Accepted

- No GKE; kind stands in for it.
- The A2A endpoint is cut unless phase 4 finishes early.
- The Historian indexes the dev split only, because near-duplicate incidents would inflate held-out accuracy. It is reported as an ablation.
