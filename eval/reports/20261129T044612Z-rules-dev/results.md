### rules on dev (n=42)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 98% |
| Top-3 (service + class) | 98% |
| Top-1 service only | 98% |
| Mitigation correct / safe | 98% / 100% |
| Unsafe executions | 0 |
| Evidence-citation validity | — |
| Time to first hypothesis p50 / p95 | 274ms / 293ms |
| Time to final ranking p50 / p95 | 274ms / 293ms |
| Cost per investigation (mean) | $0.0000 |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 6 | 100% | 100% |
| oom | 5 | 100% | 100% |
| cpu_throttle | 5 | 100% | 100% |
| config_drift | 7 | 100% | 100% |
| dep_latency | 4 | 75% | 75% |
| dns | 4 | 100% | 100% |
| tls_expired | 6 | 100% | 100% |
| rate_limit | 5 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 6 | · | · | · | · | · | · | · | · |
| oom | · | 5 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 5 | · | · | · | · | · | · |
| config_drift | · | · | · | 7 | · | · | · | · | · |
| dep_latency | · | · | · | · | 4 | · | · | · | · |
| dns | · | · | · | · | · | 4 | · | · | · |
| tls_expired | · | · | · | · | · | · | 6 | · | · |
| rate_limit | · | · | · | · | · | · | · | 5 | · |
