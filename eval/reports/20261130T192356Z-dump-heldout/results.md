### dump on heldout (n=38)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 79% |
| Top-3 (service + class) | 92% |
| Top-1 service only | 79% |
| Mitigation correct / safe | 79% / 79% |
| Unsafe executions | 0 |
| Evidence-citation validity | 100% |
| Time to first hypothesis p50 / p95 | 6.741s / 10.234s |
| Time to final ranking p50 / p95 | 6.741s / 10.234s |
| Cost per investigation (mean) | $0.0363 |

**By noise variant**

| Variant | n | Top-1 |
|---|---|---|
| clean | 13 | 92% |
| decoy | 9 | 89% |
| decoy+adjacent | 4 | 50% |
| decoy+config | 2 | 50% |
| decoy+config+adjacent | 10 | 70% |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 7 | 86% | 100% |
| oom | 6 | 67% | 100% |
| cpu_throttle | 4 | 75% | 100% |
| config_drift | 6 | 100% | 100% |
| dep_latency | 5 | 20% | 40% |
| dns | 4 | 100% | 100% |
| tls_expired | 1 | 100% | 100% |
| rate_limit | 5 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 6 | · | · | · | · | · | · | 1 | · |
| oom | 2 | 4 | · | · | · | · | · | · | · |
| cpu_throttle | 1 | · | 3 | · | · | · | · | · | · |
| config_drift | · | · | · | 6 | · | · | · | · | · |
| dep_latency | · | · | · | 4 | 1 | · | · | · | · |
| dns | · | · | · | · | · | 4 | · | · | · |
| tls_expired | · | · | · | · | · | · | 1 | · | · |
| rate_limit | · | · | · | · | · | · | · | 5 | · |
