### lantern-ranker-historian-timesfm-scribe on dev (n=73)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 97% |
| Top-3 (service + class) | 99% |
| Top-1 service only | 97% |
| Mitigation correct / safe | 97% / 99% |
| Unsafe executions | 0 |
| Evidence-citation validity | 100% |
| Time to first hypothesis p50 / p95 | 9.646s / 9.769s |
| Time to final ranking p50 / p95 | 14.516s / 16.691s |
| Cost per investigation (mean) | $0.0038 |
| Historian precedents shown | 72 of 73 |
| Postmortems: validated LLM drafts | 100% of 73 |
| Postmortem citation validity | 100% |
| Postmortem cost (mean) | $0.0006 |

**By noise variant**

| Variant | n | Top-1 |
|---|---|---|
| clean | 28 | 100% |
| decoy | 18 | 94% |
| decoy+adjacent | 12 | 100% |
| decoy+config | 11 | 91% |
| decoy+config+adjacent | 4 | 100% |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 9 | 100% | 100% |
| oom | 10 | 100% | 100% |
| cpu_throttle | 6 | 100% | 100% |
| config_drift | 10 | 100% | 100% |
| dep_latency | 9 | 89% | 89% |
| dns | 7 | 100% | 100% |
| tls_expired | 13 | 92% | 100% |
| rate_limit | 9 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 9 | · | · | · | · | · | · | · | · |
| oom | · | 10 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 6 | · | · | · | · | · | · |
| config_drift | · | · | · | 10 | · | · | · | · | · |
| dep_latency | · | · | · | · | 9 | · | · | · | · |
| dns | · | · | · | · | · | 7 | · | · | · |
| tls_expired | · | · | · | · | · | · | 12 | 1 | · |
| rate_limit | · | · | · | · | · | · | · | 9 | · |
