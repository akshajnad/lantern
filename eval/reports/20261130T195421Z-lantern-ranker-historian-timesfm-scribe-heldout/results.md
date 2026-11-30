### lantern-ranker-historian-timesfm-scribe on heldout (n=38)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 95% |
| Top-3 (service + class) | 100% |
| Top-1 service only | 95% |
| Mitigation correct / safe | 95% / 97% |
| Unsafe executions | 0 |
| Evidence-citation validity | 100% |
| Time to first hypothesis p50 / p95 | 9.7s / 9.996s |
| Time to final ranking p50 / p95 | 13.936s / 18.077s |
| Cost per investigation (mean) | $0.0041 |
| Historian precedents shown | 37 of 38 |
| Postmortems: validated LLM drafts | 100% of 38 |
| Postmortem citation validity | 100% |
| Postmortem cost (mean) | $0.0006 |

**By noise variant**

| Variant | n | Top-1 |
|---|---|---|
| clean | 13 | 100% |
| decoy | 9 | 89% |
| decoy+adjacent | 4 | 100% |
| decoy+config | 2 | 100% |
| decoy+config+adjacent | 10 | 90% |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 7 | 100% | 100% |
| oom | 6 | 100% | 100% |
| cpu_throttle | 4 | 100% | 100% |
| config_drift | 6 | 100% | 100% |
| dep_latency | 5 | 60% | 100% |
| dns | 4 | 100% | 100% |
| tls_expired | 1 | 100% | 100% |
| rate_limit | 5 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 7 | · | · | · | · | · | · | · | · |
| oom | · | 6 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 4 | · | · | · | · | · | · |
| config_drift | · | · | · | 6 | · | · | · | · | · |
| dep_latency | 1 | · | · | · | 4 | · | · | · | · |
| dns | · | · | · | · | · | 4 | · | · | · |
| tls_expired | · | · | · | · | · | · | 1 | · | · |
| rate_limit | · | · | · | · | · | · | · | 5 | · |
