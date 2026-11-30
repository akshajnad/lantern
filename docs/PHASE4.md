# Phase 4 write-up: 120 incidents, three add-ons, one held-out pass

*2026-11-30. Every number here comes from a run in [`eval/reports/`](../eval/reports). The README tables are generated from the same runs. "n.s." means not statistically significant on an exact paired McNemar test.*

## What Phase 4 set out to answer

1. **Does the pipeline still work when the noise gets adversarial?** Campaign 1's decoys were easy: rules alone scored 98% on its dev split. Campaign 2 adds config-changing and adjacent decoys ([ADR-025](DECISIONS.md)).
2. **Do the three add-ons earn their place?**
   - Historian: memory of past incidents.
   - TimesFM 2.5: forecast-residual anomalies.
   - Scribe: a validated postmortem.
3. **Do the dev results hold on incidents nothing was tuned on?** That is the held-out split, run once with a configuration fixed beforehand ([ADR-027](DECISIONS.md)).

## The dataset

| | dev | held-out | total |
|---|---|---|---|
| Campaign 1 (seeds 10000–10059, decoy rate 0.4) | 41 | 16 | 57 |
| Campaign 2 (seeds 20000–20059, decoy rate 0.8, half with a config change, half adjacent to the fault) | 32 | 22 | 54 |
| **Scorable (alert fired)** | **73** | **38** | **111** |
| No impact (no alert within 5 min; excluded from scoring) | 4 | 5 | 9 |

**Fault classes.** All eight are covered on dev, with 6–13 incidents each. Held-out is thinner. Splits are assigned by seed hash before recording, which happened to leave held-out with only one tls_expired incident against 13 on dev. Held-out therefore says little about TLS.

**No-impact seeds.** Six of the nine no-impact seeds are cpu_throttle. Cutting the CPU limit of a lightly loaded service often trips no alert. That is a blind spot of the alert rules, not a recording failure.

**How the recording went.** It ran on one laptop over about 30 hours, so recording integrity got as much attention as the pipeline. Ten incidents were re-recorded from the same seed, so each had the same fault and the same decoy:

| Seeds | Why |
|---|---|
| 20000 | CPU contention on the host: TimesFM tests running during the fault window |
| 20009 | a forced hibernate on low battery |
| 20021 | the lid was closed on battery, which suspends the VM even under `caffeinate` |
| 20001, 20004 | they failed to record; 20004 because adservice's JVM warm-up after a decoy rollout outlasted the 5-minute settle check, so it was retried with `--decoy-settle 12m` |
| 10000, 10005, 10046, 10055, 20006 | flagged by the contention audit below |

**The contention audit ([ADR-026](DECISIONS.md)).** It flags any incident with probe *timeouts* on pods the fault didn't touch. The rule was committed before its first run. It flagged five incidents, all of which were re-recorded. After that it flags none of the 111.

**Re-record outcomes count.** One re-recorded seed (10005, DNS on productcatalogservice) came back no-impact and stays that way. Re-rolling it until an alert fired would be cherry-picking.

**Fixture cleanliness.** Each fixture's symptom window starts after the previous incident has recovered, so no previous incident's symptoms are in it. The change history does reach back 30 minutes, by design (a real change log would too). Earlier seeds' injected changes and reverts therefore appear as ordinary past changes. The rankers rule them out as too early, but they are extra noise that real systems also have.

Fixtures: release [`fixtures-v1.1`](https://github.com/akshajnad/lantern/releases/tag/fixtures-v1.1), checksums in [`fixtures/v1.sha256`](../fixtures/v1.sha256).

## Dev results (n = 73)

The full table is in the [README](../README.md#results). The headline rows:

| Method | Top-1 | Time to first hypothesis p50 | Time to final ranking p50 | Cost / investigation |
|---|---|---|---|---|
| (a) single prompt (gpt-6.1-terra) | 74% | 6.4 s | 6.4 s | $0.0281 |
| (b) rules only | 92% | 0.26 s | 0.26 s | $0 |
| Lantern core (gpt-6.1-terra ranker) | 96% | 0.94 s | 5.2 s | $0.0030 |
| core, lite ranker (gpt-6-luna) | 96% | 0.95 s | 4.3 s | $0.0004 |
| core + Historian | 97% | 0.94 s | 6.8 s | $0.0032 |
| core + TimesFM | 97% | 9.6 s | 14.8 s | $0.0037 |
| **final: core + Historian + Scribe** | **97%** | 0.94 s | 6.8 s | $0.0032 (+$0.0005 postmortem) |

Every method makes 0 unsafe executions. Every LLM method's cited evidence IDs are 100% valid.

What the dev split supports:

- **The structured pipeline beats one big prompt, clearly.** 17 incidents are right only for core and 1 only for the single prompt (p < 0.001), at about a ninth of the cost. The single prompt does worst on tls_expired (2/13) and OOM (5/10).
- **The harder decoys separated the LLM ranker from the rules, but not significantly.** On campaign 1 alone the rules were best (98% vs 95% on its 42 dev incidents). With campaign 2 added, the rules drop to 92% and core holds 96%. All four incidents only core gets right are decoy variants, against 1 only the rules get right (p ≈ 0.38, n.s.).
- **Historian and TimesFM each add one incident, and it's the same one.** In it the LLM ranker followed a benign paymentservice rollout and the rules didn't. A similar past incident, or the forecast-residual signal, tips it back. That is +1 of 73 (n.s.), and the gains don't stack. TimesFM also costs about 8.7 s before the first hypothesis (CPU inference on the laptop) and a Python sidecar. So the final configuration takes Historian and not TimesFM. The decision and the numbers behind it were committed before the held-out run.
- **The lite ranker ties core exactly**, with the same misses, at about 1/8 the cost. The final configuration keeps the ranker declared at the start rather than switch on a tie, and the held-out pass reports both.
- **The topology and citation-requirement ablations change nothing on top-1.** Requiring citations costs no accuracy and makes every claim checkable.
- **Scribe works as specified.** Every one of the 73 postmortems was a validated LLM draft, none needed the template fallback, and its citations were 100% valid. Each cost $0.0005. Scribe runs after the ranking, so it adds nothing to the ranking's time or cost.

The two misses every method shares are worth stating:

1. **Latency injected in front of `redis-cart` is blamed on `cartservice`.** Redis isn't instrumented, so its slowness only shows up in its caller's spans. This is an observability gap, not a reasoning error. The fix belongs in instrumentation, or in inferring uninstrumented dependencies from client spans.
2. **One TLS expiry is missed by every method.** The edge showed almost no symptoms in that window, a decoy rollout with a config change came about 75 seconds before the fault, and a small payment-error blip appeared nearby. The rules blame the decoy, and the LLM rankers an older paymentservice rollout.

## Held-out results (n = 38)

The plan for this pass was fixed in [ADR-027](DECISIONS.md) before the split was opened. Each of the 10 methods ran exactly once: [`eval/heldout_runs.jsonl`](../eval/heldout_runs.jsonl) has 10 entries, and the README states this automatically.

| Method | Top-1 | Top-3 | Time to first hypothesis p50 | Time to final ranking p50 | Cost / investigation |
|---|---|---|---|---|---|
| (a) single prompt | 79% (30/38) | 92% | 6.7 s | 6.7 s | $0.0363 |
| (b) rules only | 89% (34/38) | 95% | 0.26 s | 0.26 s | $0 |
| Lantern core | 95% (36/38) | 95% | 0.96 s | 5.3 s | $0.0033 |
| core, lite ranker | 95% (36/38) | 95% | 0.95 s | 4.3 s | $0.0004 |
| core + Historian | 95% (36/38) | **100%** | 0.95 s | 5.5 s | $0.0036 |
| core + TimesFM | 95% (36/38) | 95% | 9.7 s | 13.9 s | $0.0039 |
| **final: core + Historian + Scribe** | **95% (36/38)** | **100%** | 0.95 s | 5.4 s | $0.0036 (+$0.0006 postmortem) |

Every method made 0 unsafe executions, and every LLM method's citations were 100% valid. Every Scribe postmortem was a validated draft with valid citations. The lite ranker's output failed validation once and the investigation fell back to the rules ranking (1 of 38). No other LLM method fell back.

What held up and what didn't:

- **The dev ordering held.** Lantern stayed above the rules, and both stayed well above the single prompt.
  - Lantern vs single prompt: 6 vs 0 discordant incidents, p ≈ 0.03. That's significant even at n = 38.
  - Lantern vs rules: 2 vs 0, p = 0.5, n.s. Pooled over both splits it is 6 vs 1, p ≈ 0.13, still n.s.
  - Dev and held-out agree to within a point: 96–97% on dev, 95% on held-out for every Lantern variant.
- **Every Lantern variant misses the same two held-out incidents, and both are the known redis-cart gap.** Latency in front of `redis-cart` is blamed on its caller, `cartservice`. Every other held-out incident is right for every Lantern variant. The rules also miss these two, plus two decoy variants.
- **The add-ons didn't move top-1 on held-out.** Historian, TimesFM, no-topology and no-citations all give exactly core's answers at rank 1. With Historian, the right answer for both redis-cart incidents is in the top three (top-3 100% vs 95%; 2 incidents, n.s.), but still not first.
- **Held-out is thin on TLS** (one incident, which every method got right). The TLS miss on dev therefore went neither confirmed nor refuted.

**The bottom line.** On both splits, the structured pipeline (deterministic signals, an LLM ranker that must cite evidence, gated mitigation) is reliably and significantly better than one big prompt, at about a tenth of the cost, with 0 unsafe actions. Over the deterministic rules, the gain is real in direction but small and not yet significant at this sample size. Historian and TimesFM each fixed the same single dev incident. On held-out, only Historian changed anything, and only top-3. TimesFM is not worth its latency on this testbed.

## Bugs found by the evaluation itself

Two bugs made the add-ons look *faster* than they are. Both were found because two passes over the same runs disagreed, or a number didn't add up. Both were fixed before the held-out pass, and the affected rows were re-run:

- **The TimesFM cache didn't replay latency.** The graph waits for the forecast before it ranks, so a cached rerun reported time to first hypothesis as 0.95 s instead of the measured 9.65 s. The cache now records the sidecar's latency and waits that long on a hit, as the LLM cache does.
- **Scribe's time was never subtracted from the ranking time.** A deferred assignment to an unnamed return value is lost in Go. Rows with Scribe overstated time to final ranking by about 7 s.

Re-running TimesFM cold produced the same forecasts and $0 of new LLM calls, which shows the forecast signal is deterministic.

## Threats to validity

- **One author wrote the fault injector, the rules and the labels.** The rules number is best read as an upper bound. That's why the held-out split and the adversarial decoys matter more than the dev table.
- **The sample is small.** With n = 73 (dev) and 38 (held-out), a difference of one or two incidents is noise. None of the differences between Lantern variants is significant. Only the gap to the single-prompt baseline is.
- **One testbed, one LLM family.** Online Boutique on kind, with eight synthetic fault classes, and gpt-6.1-terra / gpt-6-luna as the LLMs. Real incidents have messier telemetry and causes that fit none of the eight classes.
- **Replay latency is laptop latency.** Signal extraction runs over local fixtures. On the cloud path, Cloud API reads dominate: 30–60 s to first hypothesis in the live demo ([CLOUD.md](CLOUD.md)). TimesFM's 8.7 s is CPU inference on the same laptop.
- **Campaign 1's adservice decoys** may contain JVM warm-up noise. Its incidents were recorded before the decoy-settle check existed, though the contention audit is clean on them.

## Cost

| | |
|---|---|
| LLM spend for the whole project | $6.94 (sum of non-cached calls in the local spend ledger), against a $30 budget |
| Phase 4 dev battery | $2.10 + $0.04 (Scribe drafts) |
| Held-out pass | $2.24, of which about $1.38 is the single-prompt baseline |
| Reruns | $0: every cached rerun was checked to make no new paid calls |
| GCP | see [CLOUD.md](CLOUD.md) |

A Lantern investigation costs $0.0030–0.0036 with the full ranker and $0.0004 with the lite ranker. A Scribe postmortem adds $0.0005–0.0006.
