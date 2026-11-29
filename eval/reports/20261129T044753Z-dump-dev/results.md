### dump on dev (n=42)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 81% |
| Top-3 (service + class) | 90% |
| Top-1 service only | 81% |
| Mitigation correct / safe | 81% / 83% |
| Unsafe executions | 0 |
| Evidence-citation validity | 100% |
| Time to first hypothesis p50 / p95 | 5.083s / 6.769s |
| Time to final ranking p50 / p95 | 5.083s / 6.769s |
| Cost per investigation (mean) | $0.0272 |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 6 | 83% | 100% |
| oom | 5 | 60% | 100% |
| cpu_throttle | 5 | 80% | 100% |
| config_drift | 7 | 100% | 100% |
| dep_latency | 4 | 75% | 75% |
| dns | 4 | 100% | 100% |
| tls_expired | 6 | 50% | 50% |
| rate_limit | 5 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 5 | · | · | · | · | · | · | 1 | · |
| oom | 2 | 3 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 5 | · | · | · | · | · | · |
| config_drift | · | · | · | 7 | · | · | · | · | · |
| dep_latency | · | · | · | · | 4 | · | · | · | · |
| dns | · | · | · | · | · | 4 | · | · | · |
| tls_expired | · | · | · | · | · | 3 | 3 | · | · |
| rate_limit | · | · | · | · | · | · | · | 5 | · |
