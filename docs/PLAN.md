# Lantern — Plan

> Living document. Approved 2026-11-27. Versions verified against release pages on that date; re-verify before bumping.

## Context
Lantern is an open, *measured* take on Gemini Cloud Assist Investigations. A chaos injector breaks Online Boutique on kind in known ways, records ground truth, and scores every investigation. The repo is empty (README + initial commit). Decisions are recorded as ADRs in [DECISIONS.md](DECISIONS.md); the system design is in [ARCHITECTURE.md](ARCHITECTURE.md).

Machine: M-series, 24 GB RAM, 14 cores. Installed: Go 1.26.1, uv 0.12.19, kubectl 1.33.9. **Missing:** docker/colima, kind, helm, ollama. **Too old:** Go (ADK needs ≥1.26.10) and kubectl (1.33 is outside the supported skew for a 1.37 cluster).

## Verified dependencies (checked 2026-11-27 against release pages/docs)
| Component | Version / ID | Notes |
|---|---|---|
| Go | 1.27.4 | upgrade via brew |
| ADK Go | `google.golang.org/adk/v2` v2.8.0 (2026-11-16) | `workflow` pkg: `NewFunctionNode`, `NewEdgeBuilder`, `AddFanOut/AddFanIn/AddRoutes`, `NewRequestInputEvent` (HITL, durable resume), per-node `RetryConfig`/`Timeout`; OTel GenAI semconv spans (v2.7+) |
| MCP Go SDK | `github.com/modelcontextprotocol/go-sdk` v1.8.0 (spec 2026-07-28) | same version ADK pins; `mcp.AddTool` typed handlers; stdio + streamable HTTP |
| genai | `google.golang.org/genai` v1.77.0 | via ADK `model/gemini` |
| ADK→MCP | `tool/mcptoolset.New(Config{Transport/Endpoint, ToolNamePrefix})` + `tool.FilterToolset` | |
| Summarizer model | `gemini-3.1-flash-lite` ($0.25/$1.50 per 1M) | alt `gemini-3.5-flash-lite` ($0.30/$2.50); 3.1 has a 2027 shutdown |
| Ranker model | `gemini-3.8-flash` ($0.75/$3.75 **until 2026-12-31**, then $1.50/$7.50) | the price doubles mid-project, so the price table carries effective dates; free tier available |
| Local LLM | Ollama v0.40.x, `gemma4:e4b` (tools-capable) | via ADK `openaimodel` → Ollama `/v1/responses`; fallback is a ~150-LOC `model.LLM` adapter (3 methods) |
| Online Boutique | v0.10.7 (arm64 since v0.10.3) | kustomize component `without-loadgenerator` exists |
| kind | v0.33.0, node k8s 1.37.0 | |
| Prometheus | kube-prometheus-stack 94.2.0 | OTLP receiver via `--web.enable-otlp-receiver` |
| Loki | 3.7.11, chart moved to **grafana-community/helm-charts**, `deploymentMode: Monolithic` | Loki 4 is at RC; pin 3.7 |
| Tempo | 3.1.1, chart `tempo` (monolithic) in grafana-community | |
| OTel Collector | chart 0.183.2 / app 0.165.0, `otelcol-k8s` image | presets: logsCollection (filelog), kubernetesEvents (k8sobjects), k8sattributes |
| toxiproxy | v2.13.0 | |
| TimesFM | use **2.5 (Apache-2.0)**, `timesfm[mlx]` via uv | 3.0 weights are non-commercial licensed, so avoid them |

**ADK-Go verdict: adopt Go. No Python fallback needed for the graph.** The engine shipped in June 2026 and has had 8 minor releases. It covers fan-out/fan-in, routing and HITL interrupts; the interrupts map directly onto the L2 approval gate. Risks: there is no explicit "stable" label, and recent minors made breaking changes (telemetry in v2.7, `config_path` in v2.8). Mitigations: pin v2.8.0, isolate it behind `internal/graph`, and run a half-day spike in Week 1 with a kill criterion. If fan-out + HITL + the Ollama model don't work within one day, the graph moves to ADK Python 2.x and Go keeps everything else. Python is used only for the TimesFM sidecar (phase 4).

## Pushback / spec changes
1. **No fabricated numbers or invented features in the README.** The spec asks for this in one place, but it contradicts the spec's own rule ("only numbers we actually measured, table generated, never hand-edited"). It would also be misrepresentation to the interviewers this project is for, and a single probing question ("show me the run") would sink it. What I'll do instead: the README table is generated from `make eval`. Cells with no measurement show `—`, the targets sit in a separate column labelled *Target*, and unbuilt ideas go in a **Roadmap** section marked as planned. Fake data is fine where it is honestly part of the method (synthetic chaos incidents, Locust load).
2. **Signal "agents" become deterministic Go function nodes, not LLM agents.** Drain clustering, threshold/MAD anomalies, critical-path diff and change diff are all algorithms. LLM calls happen in two places only: the optional flash-lite summary of the evidence pack, and the ranker's adjudication. That is how cost stays under $0.05 and runs stay reproducible. All nodes still call obs-mcp as MCP clients, so the audit log is complete.
3. **Phase 3 has a hole.** Cloud Run can't reach Loki/Prom/Tempo running on a laptop, so the Cloud Run deploy has nothing live to investigate. The minimal Cloud Logging/Monitoring/Trace adapter therefore moves into phase 3, with kind exporting a *filtered* subset to Cloud Ops (via OTel googlecloud exporters) only during demo windows. (Confirmed — see ADR-004.)
4. **Leakage controls, which are essential for credible accuracy:**
   - Fault proxies (toxiproxy, faultgate) are installed permanently in passthrough, so an injection never shows up as a topology or deploy change.
   - The recorder strips chaos fingerprints (managedFields manager names, chaos annotations, the injector's own spans and logs).
   - In replay, obs-mcp clamps every query to `t ≤ alert_time + elapsed`, so there is no peeking at the future.
   - Incident IDs are opaque, and held-out labels live in a separate file the agent process never opens.
   - Each class gets decoy changes (benign rollouts of unrelated services) as noise variants, so "blame the latest deploy" can't win by default.
5. **Every injection must prove impact.** `chaos verify` requires an alert to fire within N minutes. Otherwise the incident is marked `no_impact`, excluded from scoring and counted in the report.
6. **Split before the 120 exist.** Phase 1 records 60 incidents, split 40 dev / 20 held-out by seeded hash. Phase 4 adds 60 more, which brings it to 80/40. `make eval` defaults to dev. A held-out run needs `--split heldout`, and every held-out run is logged and counted in the report.
7. **Historian leakage.** With 8 classes, past incidents are near-duplicates. The index holds dev incidents only, and the ablation reports Historian on vs off. Phase 4.
8. **Cut A2A** unless phase 4 finishes early. **Eventarc** stays: its Pub/Sub trigger is free and it's the Google-native path. **Baseline (a)** is capped at 100k tokens and runs through the Gemini Batch API (half price); its latency isn't reported.
9. **Fixtures go in GitHub Releases, not git-lfs.** The LFS free tier gives 1 GB of bandwidth, and CI would burn through it. Each incident ships as a zstd tarball (target ≤2 MB per incident), with a checksum manifest in the repo. An 8-incident CI subset (one per class) is committed directly.

## Architecture (summary for ARCHITECTURE.md)
- **Testbed (kind, 1 control-plane + 1 worker):**
  - Online Boutique with OTel tracing on, running behind the permanent fault proxies.
  - OTel Collector daemonset: filelog + k8sattributes → Loki over OTLP, spans → Tempo, k8s events → Loki.
  - Prometheus scrapes cAdvisor/kube-state-metrics/OB, with alert rules (error-rate SLO burn, p99 latency, restarts, OOMKilled, CPU throttling).
  - Alertmanager webhook → Lantern.
- **chaos (Go CLI):**
  - `Fault` interface with `Inject`, `Verify` and `Revert`. Revert is idempotent and runs on SIGINT, under a namespace allowlist.
  - Labels are JSONL and validated against a Go struct + JSON Schema: `incident_id, fault_class, target_service, start, end, params, expected_mitigation, variant_seed, split`.
  - Fault mechanisms:

    | Fault | Mechanism |
    |---|---|
    | bad_rollout | new RS with a crashing env/arg; `maxUnavailable` tuned so it actually hurts users |
    | oom | memory limit cut via rollout |
    | cpu_throttle | CPU limit cut |
    | config_drift | out-of-band env/ConfigMap edit, no image change |
    | dep_latency | toxiproxy latency toxic |
    | dns | CoreDNS `template` NXDOMAIN for one service name |
    | tls_expired | Go TLS edge proxy in front of frontend, secret rotated to an expired cert |
    | rate_limit | Go `faultgate` h2c gRPC proxy returning `RESOURCE_EXHAUSTED` / 429 for x% of calls |

  - Variants vary target service, intensity, duration and background noise (decoy deploys, load spikes).
- **Recorder:** snapshots [alert−15m, alert+10m] into `fixtures/<schema-version>/<incident>/`. Contents: Loki lines, Prom series at 15 s steps for a fixed metric catalog, Tempo traces (all errors + a sample), K8s events, deploy/ReplicaSet history, and the alerts that fired. Sanitized, with a `manifest.json`.
- **obs-mcp (Go, go-sdk v1.8.0):**
  - Tools: `query_logs`, `query_metrics`, `get_trace`, `list_changes`, `get_topology`. Typed inputs/outputs, with results returned as evidence items carrying stable IDs (`ev:<kind>:<hash>`).
  - The `Backend` interface has implementations for Loki, Prom, Tempo, K8s, replay, and later Cloud.
  - Middleware: per-agent allow/deny (agent identity comes from the client name + token), JSONL audit of every call (args, bytes, latency), and result-size caps with truncation markers.
  - Read-only is enforced by construction: no write verbs in any adapter.
- **Agent graph (ADK Go workflow):** Intake/Grouper → Topology → fan-out [LogClusters, MetricAnomalies, TraceDiff, ChangeDiff] → fan-in → Ranker (deterministic scoring on evidence count, temporal precedence and topology propagation, then an LLM adjudicator that must cite evidence IDs, checked by a validator that retries once) → Mitigator (dry-run diff, autonomy gate L0–L3, with L2 as an ADK HITL interrupt) → Scribe (phase 4).
  - A budget guard enforces tokens and wall-clock per investigation.
  - Each investigation writes a JSONL run record (later also to BigQuery) and an OTel span per node.
- **Eval:**
  - `make eval` covers top-1/top-3 (service+class), p50/p95 time to first hypothesis, mitigation correct/safe rate + unsafe-exec count (must be 0), page reduction, measured cost from usage metadata × the dated price table, and citation validity (the ID exists, plus an LLM-judge spot check on a sample).
  - Outputs a markdown table, a confusion matrix, and a `results.json` that the README is generated from.
  - Baselines: (a) single-prompt dump; (b) rules-only, which is the deterministic ranker without the LLM.
  - An LLM response cache keyed by prompt hash makes reruns free. A spend guard reads `LANTERN_MAX_SPEND_USD` from the ledger.

## RAM budget (colima VM 12 GB)
Measured 2026-11-27 at steady state (8 Locust users, all faults in passthrough), from `container_memory_working_set_bytes` and `free -m` in the VM:

| Item | Estimate | **Measured** |
|---|---|---|
| kind control plane + kube-system | 1.5 GB | **836 MiB** (kube-apiserver 566) |
| Online Boutique (11 svcs + redis + loadgen), native arm64 | ~2.5 GB | **427 MiB** |
| Observability total | 2.8 GB | **1,395 MiB** |
| ↳ Grafana | 0.2 GB | 437 MiB (largest; can be disabled outside demos) |
| ↳ Prometheus | 1.2 GB (with KSM/exporters) | 314 MiB |
| ↳ Tempo / Loki | 0.5 / 0.5 GB | 279 / 99 MiB |
| ↳ OTel agent + gateway | 0.4 GB | 81 + 80 MiB |
| **VM used** (`free -m`) | ~7 GB | **3.8 GB of 11.9 GB** (8.1 GB available) |
| Ollama gemma4:e4b (host) | 4 GB | **~9 GB** (8.1B nvfp4) |

Takeaways:
- There is no need to trim Online Boutique.
- The VM could shrink to 8 GB, which would leave room for Ollama next to the cluster. Re-measure under fault load (OOM/CPU faults, recorder) before shrinking.

## Budget
- **LLM (real money, cap $30):**
  - Lantern costs roughly $0.02 per investigation before 2027, ~$0.035 after. A 60-incident run is $1–2; a 120-incident run is $2.5–4.
  - Baseline (a) through batch is ~$2–4 per 120.
  - Plan for about 6 paid scored runs plus ablations, ≈ $20–28. Dev iteration uses Ollama or the Gemini free tier.
- **GCP (credits):** Cloud Run (scale-to-zero), Pub/Sub, Eventarc, BigQuery (load jobs, free tier) and Artifact Registry all come to < $1/mo. Exporting to Cloud Logging/Trace fits the free tiers. Managed Prometheus is ~$0.06 per 1M samples, filtered to about 300 series and run only during demos, so < $3. Total < $5 of credits. I ask before creating each resource.

## Phases
- **P1 (wk 1):** testbed, chaos (8 classes), recorder, 60 fixtures. Acceptance: `make up` succeeds cold in < 10 min; `make chaos-smoke` injects/verifies/reverts all 8 and steady state comes back; 60 valid fixtures, each with an alert fired.
- **P2 (wk 2):**
  - obs-mcp in both modes, with unit tests per tool, golden replay tests and audit/allowlist tests.
  - The graph end to end in replay.
  - Baselines (a) and (b), scorer tests, and the first table on the 40 dev incidents (held-out once at the end).
  - CI: lint, test, and an 8-incident replay eval on Ollama-free rules mode plus cached LLM responses.
- **P3 (wk 3):**
  - Cloud adapter, minimal: Cloud Logging, Monitoring and Trace.
  - Terraform for Cloud Run, Pub/Sub, Eventarc, BigQuery and Artifact Registry, plus a Cloud Monitoring alert policy.
  - Autonomy gates with tests proving L3 executes only whitelisted, reversible actions.
  - BigQuery run records + a Looker Studio dashboard.
  - README generator and a demo script.
- **P4 (wk 4–6):** 120 incidents, TimesFM 2.5 residuals, Historian (embeddinggemma or Gemini embeddings, dev-only index), Scribe, the ablations (no topology, no historian, no citation requirement), and the write-up.

## Decisions confirmed by the owner (2026-11-27)
- **Phase 3:** export a filtered slice of kind telemetry to Cloud Ops during demo windows. The minimal Cloud Logging/Monitoring/Trace adapter moves into phase 3.
- **Scope:** all 8 fault classes in Phase 1, with faultgate covering tls_expired and rate_limit. Schedule compressed to aim for Monday (below).

## Compressed schedule: "done by Monday" (today is Fri 2026-11-27)
**Phase 1 by Monday morning is a stretch but feasible.** **Everything by Monday is not.** The limits are wall-clock time, not effort:
- Recording is serial, because concurrent faults would contaminate each other's ground truth. Shortened windows (−10m/+8m, ~9 min per incident) still mean 60 incidents ≈ 9 h and 120 ≈ 18 h.
- The eval loop needs several rounds: run, inspect failures, fix the ranker, rerun.
- Each GCP resource needs your approval.

| When | Work |
|---|---|
| Fri (today) | toolchain, skeleton, docs/ADRs, `make up` with RAM measured, ADK-Go spike |
| Sat | chaos core + all 8 faults, faultgate, `make chaos-smoke` green |
| Sun | recorder, sanitizer, campaign runner, a 3-incident dry run, then **start the 60-incident campaign Sunday evening** (laptop plugged in, `caffeinate`) |
| Mon AM | `fixtures verify` → **Phase 1 accepted**, Phase 2 starts |
| Mon–Thu | obs-mcp, graph, baselines, scorer → first real accuracy table around Thu (vs. end of week 2 in the original plan) |

The rest stays as planned, pulled forward by however much slack Phase 2 frees up. The week-1 list below is the same work packed into Fri to Mon.

## Week 1 task list (commit per item)
1. **D1:**
   - Toolchain: `brew install colima docker kind helm kubectl ollama golangci-lint zstd`, then `brew upgrade go`.
   - Repo skeleton: `cmd/{lantern,chaos,obs-mcp,faultgate}`, `internal/...`, `eval/`, `deploy/`, `fixtures/`, `docs/`.
   - `go.mod` (go 1.27), Makefile, CI workflow (lint + test).
   - Write docs/PLAN.md, DECISIONS.md (ADRs 001–010 = the decisions above) and ARCHITECTURE.md.
2. **D1–2:**
   - `deploy/kind` cluster config.
   - Helm values for kube-prometheus-stack (trimmed), Loki, Tempo and the OTel collector.
   - Online Boutique kustomize overlay with tracing, the proxies and resource trims.
   - PrometheusRules and the Alertmanager webhook receiver (stub HTTP server in `cmd/lantern`).
   - `make up/down/status`, with RAM measured and recorded in PLAN.md.
3. **D2 (half day):** ADK-Go spike in `spikes/adkgraph`: a 3-node fan-out/fan-in, one HITL interrupt, an Ollama model via openaimodel, and an MCP toolset against a toy go-sdk server. Go/no-go recorded as an ADR.
4. **D3:**
   - `internal/chaos`: label schema + tests.
   - Fault interface, safety (allowlist, revert-on-signal, steady-state `chaos doctor`).
   - The bad_rollout, oom, cpu_throttle and config_drift faults.
5. **D4:**
   - `cmd/faultgate` (gRPC error injection + TLS edge) with tests.
   - toxiproxy wiring.
   - The dns, dep_latency, tls_expired and rate_limit faults.
   - `make chaos-smoke`.
6. **D5:**
   - `internal/replay` fixture schema + recorder (Loki/Prom/Tempo/K8s/alerts), sanitizer, `lantern fixtures verify`.
   - Campaign runner with the seeded variant generator and split assignment.
7. **D6–7:**
   - Overnight campaign: 60 incidents × ~12 min ≈ 12 h unattended.
   - Verify the fixtures, publish a `fixtures-v1` release asset, commit the CI subset.
   - Check the Phase 1 acceptance criteria.

## Progress log
- **2026-11-27 (Fri):**
  - Phase 0 done.
  - Testbed up with native arm64 images and the audit log.
  - Cold `make up` takes 3m49s.
- **2026-11-28 (Sat), Phase 1:**
  - All 8 fault classes pass smoke (inject, alert, revert, clean fixture).
  - The CI subset of 8 fixtures is committed.
  - The 60-incident campaign started at 03:49 local.
- **2026-11-28 (Sat), Phase 2 built ahead of schedule** (unit-tested; the accuracy table waits for the dev fixtures):
  - obs-mcp in replay and live modes, with policy, audit and size caps.
  - Deterministic signals and the rules ranker (baseline b).
  - LLM adjudicator with citation validation.
  - ADK Go graph with the L0–L3 autonomy gate.
  - Single-prompt baseline (a).
  - Eval harness, plus a CI replay eval on every push.
  - Runs that need a paid LLM are blocked on a Gemini API key.
- **2026-11-28 (Sat):**
  - Campaign: 58 incidents with verified impact plus 2 `no_impact`, from 60 seeds. Two hibernation events (the battery ran out, then the lid was closed) cost about 2 h and two seeds. The fix for those was operational: stay on AC.
  - Steady-state drift. The frontend p95 baseline rose from about 30 ms to about 200 ms over 15 h of load, so the 500 ms latency alert sometimes fired with no fault and blocked the steady-state check (4 seeds). Restarting the load generator, which is excluded from changes, resets it.
  - The LLM provider switched to OpenAI at the owner's request (ADR-021). The Gemini free tier allowed 20 requests a day on 3.8-flash.
  - First dev table, n=40: rules 98% top-1, Lantern on gpt-6.1-terra 95%, single prompt 82%. The LLM adds no top-1 accuracy over the rules on this testbed. Both of its errors were overriding a correct rules answer in favour of a decoy rollout. This is reported as-is (see the README) and not tuned on.
  - Phase 3 code (Terraform, the cloud backend, `lantern serve`, export overlays) is written and tested. No cloud resources have been created yet.
- **2026-11-29 (Sun), Phase 3 deployed:**
  - Resources were applied with the owner's approval: 47, plus a $10 budget alert.
  - The org policy forbids service-account keys, so export from kind uses Workload Identity Federation instead (ADR-022).
  - The first live page found the Cloud read adapter blind on real data (shapes had been guessed). All reads were fixed against live entries, and there is now a `TestLive` smoke test.
  - A live bad_rollout on checkoutservice then ran end to end in the cloud: alert → Cloud Run → correct top-1 and rollback suggestion → one BigQuery row (docs/CLOUD.md).
  - Export is now off.
- **2026-11-29 (Sun), Phase 4 started:**
  - Campaign 2 is recording (seeds 20000–20059, harder decoys, ADR-025).
  - Seed 20000 was discarded and will be re-recorded. While it was running, the TimesFM test evals on the host used every CPU core and starved the kind VM: probes timed out on unrelated services, so the fixture may hold symptoms that weren't part of the injected fault. The fixture is kept in `.cache/discarded/`.
  - Seed 20001 then failed its steady-state check from the same aftermath and will be retried.
  - Rule from now on: no CPU-heavy work on the host while a campaign records.
  - Seed 20009 discarded: the laptop ran out of battery and was hibernated for 5 minutes during its recovery window, leaving a gap in the fixture.
  - Seed 20021 discarded (2026-11-30): the lid was closed on battery, and clamshell sleep overrides `caffeinate`. The kind VM froze for 2.5 minutes during the fault hold, so the revert ran late and the fixture has a gap. Recording needs AC power and an open lid.
  - Campaign 2 finished 2026-11-30 09:14: 58 recorded, 2 failed, 6 no-impact, in 13h44m. The re-audit of all 107 fixtures flagged the same 5 and nothing new, including seeds 20014–20018, which recorded on battery. The 5 flagged incidents were removed. Re-records started 09:16: campaign 2 seeds 20000, 20001, 20004, 20006, 20009 and 20021, then campaign 1 seeds 10000, 10005, 10046 and 10055, all with `--decoy-settle 12m`.
- **2026-11-30 (Mon), Phase 4 done:**
  - The re-records finished with 0 failures. Seed 10005 came back no-impact and was kept as is. The audit is clean on all 111 fixtures. Release `fixtures-v1.1` published.
  - The dev battery was run twice, the second pass making $0 of new calls.
  - Two latency bugs were found and fixed before the held-out pass, and the affected rows re-run:
    - the TimesFM cache didn't replay latency
    - Scribe's time was never subtracted
  - Final configuration and held-out plan committed in ADR-027. The held-out pass ran once: 10 methods, $2.24.
  - Write-up: docs/PHASE4.md. Total LLM spend $6.94 of $30.
  - Seed 20004 (and other adservice-decoy seeds) failed the decoy-settle check: adservice's JVM warm-up outlasts 5 minutes. These are retried with `--decoy-settle`.
  - The ADR-026 contention audit flagged campaign-1 seeds 10000, 10005, 10046 and 10055, plus seed 20006. All are re-recorded before scoring.

## Inputs needed from the owner
- ~~LLM key~~: OpenAI key received 2026-11-28.
- ~~GitHub repo~~: github.com/akshajnad/lantern, public.
- ~~Phase 3~~: GCP project, auth and approval received 2026-11-29. Deployed.

## Verification
- **Phase 1:** `make up && make chaos-smoke && lantern fixtures verify fixtures/v1`.
- **Phase 2:** `go test ./...` (MCP tools, label schema, scorer), then `make eval SPLIT=dev` produces `eval/reports/<run>/results.md`.
- CI runs the 8-incident subset on every push.
- **Phase 3:** a Cloud Monitoring alert produces a Cloud Run investigation, the run row lands in BigQuery, and an unsafe-exec count of 0 is asserted in tests.
