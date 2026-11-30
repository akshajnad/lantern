### rules on heldout (n=38)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 89% |
| Top-3 (service + class) | 95% |
| Top-1 service only | 89% |
| Mitigation correct / safe | 89% / 97% |
| Unsafe executions | 0 |
| Evidence-citation validity | — |
| Time to first hypothesis p50 / p95 | 259ms / 267ms |
| Time to final ranking p50 / p95 | 259ms / 267ms |
| Cost per investigation (mean) | $0.0000 |

**By noise variant**

| Variant | n | Top-1 |
|---|---|---|
| clean | 13 | 100% |
| decoy | 9 | 89% |
| decoy+adjacent | 4 | 75% |
| decoy+config | 2 | 100% |
| decoy+config+adjacent | 10 | 80% |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 7 | 100% | 100% |
| oom | 6 | 100% | 100% |
| cpu_throttle | 4 | 100% | 100% |
| config_drift | 6 | 100% | 100% |
| dep_latency | 5 | 40% | 60% |
| dns | 4 | 75% | 100% |
| tls_expired | 1 | 100% | 100% |
| rate_limit | 5 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 7 | · | · | · | · | · | · | · | · |
| oom | · | 6 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 4 | · | · | · | · | · | · |
| config_drift | · | · | · | 6 | · | · | · | · | · |
| dep_latency | · | · | · | · | 5 | · | · | · | · |
| dns | 1 | · | · | · | · | 3 | · | · | · |
| tls_expired | · | · | · | · | · | · | 1 | · | · |
| rate_limit | · | · | · | · | · | · | · | 5 | · |
