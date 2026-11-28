### rules on dev (n=24)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 96% |
| Top-3 (service + class) | 96% |
| Top-1 service only | 96% |
| Mitigation correct / safe | 96% / 100% |
| Unsafe executions | 0 |
| Evidence-citation validity | — |
| Time to first hypothesis p50 / p95 | 266ms / 278ms |
| Time to final ranking p50 / p95 | 266ms / 278ms |
| Cost per investigation (mean) | $0.0000 |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 4 | 100% | 100% |
| oom | 4 | 100% | 100% |
| cpu_throttle | 2 | 100% | 100% |
| config_drift | 4 | 100% | 100% |
| dep_latency | 2 | 50% | 50% |
| dns | 3 | 100% | 100% |
| tls_expired | 3 | 100% | 100% |
| rate_limit | 2 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 4 | · | · | · | · | · | · | · | · |
| oom | · | 4 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 2 | · | · | · | · | · | · |
| config_drift | · | · | · | 4 | · | · | · | · | · |
| dep_latency | · | · | · | · | 2 | · | · | · | · |
| dns | · | · | · | · | · | 3 | · | · | · |
| tls_expired | · | · | · | · | · | · | 3 | · | · |
| rate_limit | · | · | · | · | · | · | · | 2 | · |
