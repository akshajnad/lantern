# Architecture Decision Records

Format: each ADR has Status, Context, Decision, Consequences. Superseded ADRs stay in the file, marked as such.

---

## ADR-001: Agent graph on ADK for Go v2 (`google.golang.org/adk/v2`)
**Status:** Accepted. Spike passed 2026-11-27 (`spikes/adkgraph`)

**Context.** Spec prefers Go. ADK Go 2.0 (June 2026) added a graph workflow engine. Current release is v2.8.0 (2026-11-16): `workflow.NewFunctionNode`, `NewEdgeBuilder` with `AddFanOut`/`AddFanIn`/`AddRoutes`, durable human-in-the-loop via `workflow.NewRequestInputEvent`, per-node retry and timeout, and OTel GenAI semconv spans. No explicit stability label on the workflow package, and v2.7/v2.8 each shipped a breaking change.

**Decision.** Use ADK Go v2.8.0, pinned. Wrap it in `internal/graph` so nodes are plain Go functions and ADK types don't leak into domain packages.

**Kill criterion.** The Week 1 spike (`spikes/adkgraph`) must show fan-out/fan-in, one HITL interrupt and resume, an Ollama-backed model, and an MCP toolset, within one working day. If it fails, move the graph to ADK Python 2.x (managed with uv). Go keeps obs-mcp, chaos, the recorder, and the eval harness.

**Spike result (2026-11-27).** All four criteria passed in `go run ./spikes/adkgraph`:
1. Three function nodes fan out and a `JoinNode` fans them back in.
2. Each node reads through an MCP server (go-sdk v1.8.0, in-memory transport).
3. An `llmagent` node on `gemma4:e4b` via `openaimodel` + Ollama `/v1/responses` answered in about 16 s and cited the evidence IDs.
4. An L2-style approval gate paused and resumed.

Findings that shape the build:
- **Resume mode must be explicit.** Gate nodes need `NodeConfig{RerunOnResume: new(true)}`. The engine default is *handoff*, which routes the human's reply to the node's successor. A gate with no successor therefore resumes silently and does nothing, and our first spike run "passed" until we asserted on the gate's output.
- **Gemma's thinking leaks.** Its thinking text comes back as ordinary text parts through Ollama's Responses API, not as thought parts. The ranker must disable thinking, or parse a structured JSON answer and ignore the preamble.
- **RAM.** `gemma4:e4b` is 8.1B parameters (nvfp4) and uses about 9 GB resident, not the 4 GB budgeted. Run it only with the cluster down, or use `gemma4:e2b`.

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

## ADR-008: The README results tables are generated from eval runs
**Status:** Accepted

**Context.** The results tables should always match the latest eval runs.

**Decision.**
- The README results tables are generated from `eval/reports/<run>/results.json` by `make readme`, and CI checks they are up to date.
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

---

## ADR-014: Build Online Boutique images natively for arm64
**Status:** Accepted (2026-11-27)

**Context.** Every published Online Boutique v0.10.7 image (both the `online-boutique-ci` and `google-samples` registries) is amd64-only. Under QEMU emulation on Apple Silicon, `cartservice` (.NET 10) can't start at all: `Failed to create CoreCLR, HRESULT: 0x8007000E`. Emulation would also inflate CPU use several times over, which distorts the `cpu_throttle` fault and eats the 6-CPU budget.

**Decision.** `scripts/build-boutique.sh` builds all 11 services from the v0.10.7 source tag with `docker buildx --platform linux/arm64`, tags them `lantern/<svc>:v0.10.7`, and `kind load`s them. The overlay rewrites image names with kustomize `images:`. The upstream Dockerfiles already honour BuildKit's `TARGETARCH`, so no source changes are needed.

**Consequences.** The first `make up` takes about 15 extra minutes; later runs use the cache. Local images also make it easy to build deliberately broken variants for `bad_rollout`.

---

## ADR-015: Fault mechanisms as built
**Status:** Accepted (2026-11-28)

| Class | Targets | Mechanism | Expected mitigation |
|---|---|---|---|
| bad_rollout | frontend, checkout, recommendation | Image bumped to `v0.10.8` **and** one `*_SERVICE_ADDR` port off by one; `change-cause: deploy X v0.10.8`. Pods pass health checks, so the bad version takes all traffic. | rollback deployment/X |
| config_drift | frontend, checkout, recommendation, cart | Same broken address via `kubectl edit`: env only, no image change, no change-cause | rollback deployment/X |
| oom | cart, currency, recommendation, ad, email, payment | Memory limit rolled out below the working set; the new pod crash-loops OOMKilled and the rollout sticks | rollback deployment/X |
| cpu_throttle | frontend, productcatalog, checkout, shipping (Go) | CPU limit rolled out at 10–20m | rollback deployment/X |
| dep_latency | redis-cart (toxiproxy), productcatalog, currency, shipping, cart (faultgate) | 400–3000 ms latency (+25% jitter) in front of the dependency | escalate service/X |
| rate_limit | productcatalog, currency, payment, shipping, cart | faultgate returns `RESOURCE_EXHAUSTED` for 30/50/80% of calls | raise_quota service/X |
| dns | the 6 gated services, redis-cart | CoreDNS `template` returns a **wrong A record** (an unallocated service IP) for X's FQDN, then X's client connections are dropped so clients re-resolve | revert_dns configmap/coredns |
| tls_expired | frontend-edge | Edge Secret swapped to an already-expired cert, then edge connections dropped | rotate_cert secret/edge-tls |

**Decoys.** A seeded 40% of incidents are preceded by a benign `v0.10.8` rollout of an unrelated service, so "the latest deploy did it" is not enough. bad_rollout differs from a decoy only by the env change, and from config_drift only by the image bump plus change-cause.

**Rejected: in-place pod resize for oom/cpu (tested 2026-11-28).** In Kubernetes 1.37 the kubelet refuses to lower a memory limit below current usage (`ResizeError: cannot decrease memory limits ... below current usage`). A limit just above usage didn't OOM within 3 minutes, because the kernel reclaims page cache first. Rollouts give consistent mitigations and a visible change.

**Smoke findings (2026-11-28).**
- **dns.** NXDOMAIN produced no impact on any client: grpc-go channels, and cart's StackExchange.Redis connection to redis-cart, all keep their last good address when re-resolution fails. NXDOMAIN only breaks brand-new clients. A *wrong* record (stale or misconfigured) is what breaks long-lived clients, so the fault now answers with an unallocated service IP.
- **tls_expired.** This also first produced no impact, because Locust's `FastHttpUser` defaults to `insecure = True`. A ConfigMap-mounted wrapper locustfile now verifies certificates against the testbed CA.

**oom evidence varies by runtime.** At a too-low limit, Python (recommendation, email) raises MemoryError and exits with reason `Error`. Go, Node, .NET and the JVM are OOMKilled by the kernel. The label is still `oom`, because the root cause (a memory limit below need) and the mitigation are the same. The ranker keys on the memory-limit change plus restarts, not only on `OOMKilled`.

**Known limitation.** oom incidents leave the old pod serving (the stuck rollout never takes traffic), so they page on OOMKilled/restarts/unavailable replicas without user-facing errors.

---

## ADR-016: The API server audit log is the change source
**Status:** Accepted (2026-11-28)

**Context.** `list_changes` must cover ConfigMap and Secret edits (the dns and tls faults), and Kubernetes keeps no object history for them. ReplicaSet history also misses rollbacks, because a rollback to an identical template reuses the old ReplicaSet.

**Decision.** The kube-apiserver audit log (write verbs only; ConfigMap request bodies; Secret metadata only) is shipped to Loki as `service.name=k8s-audit`. The recorder diffs each audited Deployment/ConfigMap write against the pre-incident snapshot or the previous audited version. This mirrors Cloud Audit Logs, which the Phase 3 cloud adapter reads.

**Consequence.** dns and tls changes are visible to the agent, as they would be to a real SRE with audit logs. Those classes are therefore "easier" than they would be without audit logs; we report per-class accuracy so this is transparent.

---

## ADR-017: Alerting tuned for low-volume RPCs
**Status:** Accepted (2026-11-28)

At 8 Locust users, `PaymentService/Charge` saw about 8 calls a minute. A 30% rate limit produced sparse errors, so `rate(...[2m])` flapped to zero and `for: 1m` never held. Two changes:

- Load raised to 20 users. CPU headroom is large: services use 0–30m.
- Error-ratio windows set to 3 minutes. 5 minutes was stable but made post-revert recovery about 3 minutes slower per incident, roughly 3 extra hours per 60-incident campaign.

Measured detection on payment rate_limit at 30%: first alert after 1m50s (8 users, 2m window) and 2m10s (20 users, 3m window).

---

## ADR-018: Replay investigations start when the page arrives
**Status:** Accepted (2026-11-28)

The replay clock starts at `alert_time + 30s`. That is Alertmanager's `group_wait` (15 s) plus webhook delivery, and it also absorbs the 15 s step at which `ALERTS` firing times are recorded. Starting exactly at `alert_time`, an investigation sometimes couldn't see its own triggering alert, because the series sample landed a few seconds later. Time-to-first-hypothesis is measured from this start: from when Lantern receives the page, not from when the fault began.


**Amendment (2026-11-28).** Scored evals freeze the clock at that instant (`replaybackend.Frozen`), instead of letting it advance in wall time during the investigation. With a moving clock, a log line near a window edge was in or out of the evidence depending on how long earlier steps took. Two runs of the same incident then built different prompts, which caused cache misses and different LLM answers: a lite-model run went 93% then 95% with no code change. Frozen, every run sees identical evidence and is reproducible from the response cache. Live and cloud modes keep the real clock.
---

## ADR-019: One filtering path for live and replay
**Status:** Accepted (2026-11-28)

The live backend fetches the requested window with the recorder's queries and delegates filtering, evidence IDs and topology to the replay backend. Live and replay therefore can't drift apart. Live change diffs compare against each object's previous audited version (6 h lookback), because there is no pre-incident snapshot live.

---

## ADR-020: Cloud path shape
**Status:** Accepted (2026-11-28). Not yet applied: each resource waits for owner approval (docs/CLOUD.md).

- **Export.** Logs and traces go over OTLP to the Telemetry API (`telemetry.googleapis.com`), which is Google's current recommended path; the `googlecloud` exporter is being retired. Metrics go through the `googlemanagedprometheus` exporter. It keeps Prometheus-style names, so the same PromQL metric catalog and alert expressions work locally and in the cloud. The one difference is GMP's reserved `namespace` label, which becomes `exported_namespace`; `cloudbackend.RewriteForGMP` handles it. Kubernetes metrics are federated from the local Prometheus with an explicit allowlist of the ~10 the catalog uses. Traces are tail-sampled: all errors, all >500 ms, and 10% of the rest.
- **Backend.** `cloudbackend` fetches each window and delegates to the replay backend, as the live backend does (ADR-019). There is no Kubernetes API from the cloud, so topology comes from traces and the service graph only.
- **Investigator.** `lantern serve` runs on Cloud Run: internal ingress, invoked only by Eventarc, max 1 instance, scale to zero. Its service account has viewer roles and read-only OAuth scopes, and the process refuses autonomy above L1. Nothing in GCP holds cluster credentials, so the cloud path cannot execute a mitigation, by construction rather than by policy.
- **Idempotence and page reduction.** Pub/Sub is at-least-once, so the handler admits each Monitoring `incident_id` once. An alert that opens within 10 minutes of an investigation is recorded as a `grouped` page of it. Pages per investigation in `lantern.runs` is the page-reduction metric.
- **Secrets.** The Gemini key is added to Secret Manager out of band, so it is never in Terraform state. The exporter's service-account key lives only in `.cache/gcp/` (gitignored) and in a cluster Secret that exists only while export is on.

**Unverified until the first demo window:** the exact OTLP log/trace field names in Cloud Logging and Cloud Trace (the mappers accept several spellings), whether the GMP `namespace` rename applies to federated series, and whether the PromQL alert conditions match the exported names. The first export session checks each one against live data before an investigation result is reported.

---

## ADR-021: LLM provider switched to OpenAI
**Status:** Accepted (owner decision, 2026-11-28)

The default model roles now use OpenAI: `ranker` and `baseline` use `gpt-6.1-terra` ($1.00 / $5.00 per 1M tokens), and `ranker-lite` and `summarizer` use `gpt-6-luna` ($0.10 / $0.50). Both IDs and prices were verified on developers.openai.com on 2026-11-28. The graph is unchanged. ADK Go's `openaimodel` (Responses API) is the same adapter already used for Ollama. Gemini stays configured as `ranker-gemini` and `ranker-gemini-lite`, so provider comparison runs are possible.

Details that differ by provider, each covered by a test:
- **Temperature.** It is sent only when a model's config sets one, because reasoning models reject it.
- **Thinking level.** `thinking_level` maps to OpenAI's reasoning effort, set to `low` for latency.
- **Token accounting.** OpenAI's output count already includes reasoning tokens, so they are not added a second time.
- **Errors.** An OpenAI 429 `insufficient_quota` fails fast, while rate limits and 5xx are retried.

**Consequence.** Results are labelled with the model that produced them. The earlier dev runs on gemini-3.1-flash-lite stay in `eval/reports/` as their own column and are not mixed with GPT runs. For a Google Cloud audience, the cloud path is still all Google (Cloud Run, Eventarc, Cloud Ops). Only the reasoning model is from another vendor, and it is a config line.

## ADR-022: Keyless export from kind via Workload Identity Federation (2026-11-29)

**Context.** The plan was a service-account key for the kind collectors (docs/CLOUD.md). The project's org policy, `iam.disableServiceAccountKeyCreation`, rejects that, and a long-lived key on a laptop would be the most sensitive file in the repo anyway.

**Decision.** A Workload Identity pool trusts the kind cluster's service-account token issuer, with its public JWKS uploaded inline (the laptop has no public endpoint). Collector pods mount a projected token for the pool's audience. A non-secret `external_account` credential config exchanges it at STS and impersonates `lantern-exporter`, which can only write telemetry. An attribute condition admits exactly the two collector service accounts.

**Live findings in the first demo window (amending ADR-020):**
- The GMP exporter rejects every write off GCP ("Unrecognized region or location") unless `cloud.region` is set. A cloud-only metrics pipeline now sets it plus `k8s.cluster.name`, so local data is unchanged.
- Exported metric names are Prometheus-style (`traces_span_metrics_calls_total`), not dotted OTLP names. The Cloud Monitoring alert policies therefore use the local PrometheusRules expressions verbatim.
- Cloud Monitoring refuses a PromQL policy whose metrics have no data yet. Policies are created after export starts.
- **The Cloud read adapter was mostly blind on real data.** Its unit tests had been written against guessed response shapes. The first live page produced no hypothesis: no topology nodes, so every answer was rejected as an unknown service. Fixed against live entries, and the unit fakes now use those shapes:
  - Logs arrive as `generic_task`, with the service in `job` and the pod in `task_id`, and no severity. The level is derived from the line, as the recorder does.
  - Audit lines are matched by `labels."log.file.name"`.
  - The GMP exporter renames `namespace` to `metric_namespace`.
  - Cloud Trace v1 has no OTel status, so span errors come from `rpc.response.status_code` / `rpc.grpc.status_code` / HTTP codes per semconv.
  - Topology nodes come from kube-state-metrics deployments.
  - Trace reads are cached per window and retried on 429.
- Pub/Sub redelivered the first page while it was still being investigated (the request ran longer than the ack deadline). Redeliveries now write no row. Before this fix, the redelivery's row reused the investigation's insertId and replaced it.
- `TestLive` in `internal/obs/cloudbackend` runs every read against a real project (`LANTERN_LIVE_PROJECT`), so drift in these shapes shows up as a test failure, not a silent empty answer.

**Consequence.** No secret exists for export. Recreating the cluster rotates its signing key, so `make cloud-wif` has to be re-run.

## ADR-023: Historian, a dev-only incident memory (2026-11-29)

**Decision.** The Historian recalls up to 3 resolved incidents whose symptoms resemble the current one and shows them to the LLM ranker as precedents:
- **Similarity:** TF-IDF cosine over fact signatures (signal, signal@service, signal@service->target). It is deterministic, free, and explainable, since the shared signals are shown.
- **Prompt:** precedents are appended after the facts, with an instruction to weigh them against the facts and never cite them as evidence.
- **No historian:** the prompt is byte-identical to before, so cached answers stay valid.

**Leakage rules:**
- The index is built only from `labels/dev.jsonl` and dev fixtures.
- Recall excludes the incident being scored (leave-one-out).
- Held-out incidents are never in memory.
- The rules ranker never sees precedents.

**Baseline for the memory itself** (`lantern historian`, dev n=42, leave-one-out): the nearest precedent alone is right 62% of the time on service and class, 74% on service. That is useful signal, well below the rules (98%), so precedents are advice to the LLM, not a ranker. The ablation (Lantern with vs without the Historian) is the number that decides whether it stays.

## ADR-024: TimesFM 2.5 forecast-residual signal (2026-11-29)

**Context.** The plan named "TimesFM 2.5 via `timesfm[mlx]`". Checked 2026-11-29: the package is at 3.0.2 (Apache-2.0 code), but its MLX backend runs only TimesFM 3.0, whose weights are under a non-commercial license. The 2.5 weights (`google/timesfm-2.5-200m-pytorch`) are Apache-2.0.

**Decision:**
- **Sidecar:** a local Python process (`tools/tsfm`, uv-pinned, bound to 127.0.0.1) serves 2.5 on the PyTorch backend.
- **Signal:** each catalog series (traffic, latency, CPU, memory) is forecast over the recent window from its own pre-incident history. A `metrics.forecast_break` fact is emitted when the actual leaves the 10–90% band by z >= 4 for 2+ consecutive points.
- **Reproducibility:** responses are cached by request hash, so reruns don't need the model and give identical facts.
- **Scope:** off by default (`--forecast`), never in CI.

**Consequences:**
- The rules ranker doesn't use the new signal; only the LLM sees it, so its value is measured as an ablation.
- Latency for the TimesFM variant is quoted from cold runs. A cached forecast costs nothing on rerun, unlike the LLM cache, which replays measured latency.
- Thresholds are only ever adjusted on dev.

## ADR-025: Harder incidents for Phase 4; Scribe outside the ranking path (2026-11-29)

**Harder incidents.** Campaign 1 is too easy: rules reach 98% top-1, and the injector and the rules share an author. Campaign 2 (seeds 20000–20059) keeps the fault classes and makes the noise adversarial. These are recorded in each label's `noise` field and assigned to splits by seed hash, like campaign 1:
- **Decoy rate:** 80%, up from 40%.
- **Config decoys:** half of the decoys also change config (`LOG_LEVEL=debug`). That is the same "new version + config change" shape the rules use to recognise a bad rollout.
- **Adjacent decoys:** half of the decoys roll a direct caller or callee of the faulty service, where symptoms show up anyway.
- **Safeguard:** the runner waits out any alert a decoy's rollout causes before injecting, so the decoy can't be counted as impact.

Concurrent faults stay on the roadmap: they need multi-answer labels and scoring.

**Scribe.** The postmortem writer runs after the investigation, not as a graph node, so "time to final ranking" and ranking cost exclude it. It is scored on its own:
- the share of validated LLM drafts versus template fallbacks
- citation validity
- cost

A draft must name the ranked #1 as root cause and cite only existing evidence, otherwise it is retried once and then replaced by a deterministic template.

## ADR-026: Host-contention audit for fixtures (2026-11-29)

**Context.** The testbed shares a laptop. Three times now the host starved the kind VM during recording:
- TimesFM tests on every core (seed 20000)
- low-battery throttling, followed by a forced hibernate (seed 20009)
- a game running alongside (seeds 20007–20008)

Its fingerprint is probe timeouts on services the fault didn't touch.

**Decision.** `lantern fixtures audit` flags an incident when, during its fault window, any probe *timeout* is recorded on a pod belonging to neither the target nor its decoy:
- Crashes and refusals are not counted.
- Components the fault class legitimately disturbs are not counted: CoreDNS for dns, faultgate for tls_expired and rate_limit, toxiproxy for dep_latency.

Flagged incidents are re-recorded (same seed, so the same variant) before scoring. The rule was committed before it was run, and applies to every incident in both campaigns, including held-out ones.

## ADR-027: Final configuration and the held-out pass, fixed before it runs (2026-11-30)

**Context.** The dev split is final: 73 scorable incidents from both campaigns, and the ADR-026 audit flags none of them. Everything below was decided from dev results alone. The held-out split (38 scorable incidents) hasn't been run.

**Final configuration: Lantern core (gpt-6.1-terra ranker) + Historian + Scribe. TimesFM stays off.** The dev evidence (top-1, n=73):

| Method | Top-1 on dev |
|---|---|
| core | 70/73 |
| core + Historian | 71/73 |
| core + TimesFM | 71/73 |

- **Historian and TimesFM:** both fix the same incident, one where the LLM followed a decoy rollout, so the gains don't stack. TimesFM adds about 8.7 s to time to first hypothesis and needs a Python sidecar; Historian adds nothing measurable to latency. So Historian goes in and TimesFM doesn't.
- **Scribe:** it doesn't touch the ranking and is in the final configuration for the postmortems.
- **Ranker model:** the lite ranker (gpt-6-luna) ties core exactly on dev (same misses, about 1/8 the cost). We keep the ranker model declared at the start rather than switch on a tie, and the lite ranker is reported alongside.

**None of these dev differences is statistically significant** (exact McNemar test on paired outcomes):
- core vs rules: 4 vs 1 discordant incidents, p≈0.38.
- Historian vs core: 1 vs 0, p=1.
- Only the gap to the single-prompt baseline is clearly significant: 17 vs 1, p<0.001.

**The held-out pass.** One pass over these methods, each run exactly once, in this order:
1. rules
2. dump (single prompt)
3. core
4. core, lite ranker
5. core, no topology
6. core, no citations
7. core + Historian
8. core + TimesFM
9. core + Historian + TimesFM + Scribe
10. final

Its rules:
- **Historian memory** is all 73 dev incidents. Held-out labels are read only by the scorer.
- **Logging:** every run is logged in `eval/heldout_runs.jsonl`, and the generated README says how many runs were made per method, so a rerun can't go unreported.
- **Spend:** about $2 estimated (dump ≈ $1.10, the rest ≈ $0.03–0.15 each).
- **Results** are published whatever they show. No change made after seeing them may be scored on this split again.
- **Reading the numbers:** with n=38, differences of a few incidents are within noise, and the write-up reports paired tests, not just percentages.

**Dev-eval fixes made before this ADR.** Both affected latency only, and the affected rows were re-run:
- The TimesFM cache didn't replay the sidecar's latency, so cached reruns looked about 9 s faster.
- Scribe's `Took` was never recorded, so the Scribe rows overstated time to final ranking by about 7 s.
