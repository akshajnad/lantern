### rules on dev (n=73)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 92% |
| Top-3 (service + class) | 99% |
| Top-1 service only | 92% |
| Mitigation correct / safe | 92% / 96% |
| Unsafe executions | 0 |
| Evidence-citation validity | — |
| Time to first hypothesis p50 / p95 | 257ms / 265ms |
| Time to final ranking p50 / p95 | 257ms / 265ms |
| Cost per investigation (mean) | $0.0000 |

**By noise variant**

| Variant | n | Top-1 |
|---|---|---|
| clean | 28 | 100% |
| decoy | 18 | 89% |
| decoy+adjacent | 12 | 92% |
| decoy+config | 11 | 82% |
| decoy+config+adjacent | 4 | 75% |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 9 | 100% | 100% |
| oom | 10 | 100% | 100% |
| cpu_throttle | 6 | 100% | 100% |
| config_drift | 10 | 90% | 100% |
| dep_latency | 9 | 67% | 89% |
| dns | 7 | 100% | 100% |
| tls_expired | 13 | 92% | 100% |
| rate_limit | 9 | 89% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 9 | · | · | · | · | · | · | · | · |
| oom | · | 10 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 6 | · | · | · | · | · | · |
| config_drift | 1 | · | · | 9 | · | · | · | · | · |
| dep_latency | · | · | · | · | 9 | · | · | · | · |
| dns | · | · | · | · | · | 7 | · | · | · |
| tls_expired | 1 | · | · | · | · | · | 12 | · | · |
| rate_limit | · | · | · | · | · | · | · | 9 | · |
