### dump on dev (n=73)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 74% |
| Top-3 (service + class) | 84% |
| Top-1 service only | 74% |
| Mitigation correct / safe | 74% / 78% |
| Unsafe executions | 0 |
| Evidence-citation validity | 100% |
| Time to first hypothesis p50 / p95 | 6.374s / 11.627s |
| Time to final ranking p50 / p95 | 6.374s / 11.627s |
| Cost per investigation (mean) | $0.0281 |

**By noise variant**

| Variant | n | Top-1 |
|---|---|---|
| clean | 28 | 79% |
| decoy | 18 | 67% |
| decoy+adjacent | 12 | 75% |
| decoy+config | 11 | 64% |
| decoy+config+adjacent | 4 | 100% |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 9 | 89% | 100% |
| oom | 10 | 50% | 100% |
| cpu_throttle | 6 | 83% | 100% |
| config_drift | 10 | 100% | 100% |
| dep_latency | 9 | 89% | 89% |
| dns | 7 | 100% | 100% |
| tls_expired | 13 | 15% | 15% |
| rate_limit | 9 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 8 | · | · | · | · | · | · | 1 | · |
| oom | 5 | 5 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 6 | · | · | · | · | · | · |
| config_drift | · | · | · | 10 | · | · | · | · | · |
| dep_latency | · | · | · | · | 9 | · | · | · | · |
| dns | · | · | · | · | · | 7 | · | · | · |
| tls_expired | · | · | · | · | 2 | 9 | 2 | · | · |
| rate_limit | · | · | · | · | · | · | · | 9 | · |
