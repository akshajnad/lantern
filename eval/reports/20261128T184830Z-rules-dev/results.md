### rules on dev (n=23)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 91% |
| Top-3 (service + class) | 96% |
| Top-1 service only | 91% |
| Mitigation correct / safe | 91% / 96% |
| Unsafe executions | 0 |
| Evidence-citation validity | — |
| Time to first hypothesis p50 / p95 | 228ms / 239ms |
| Time to final ranking p50 / p95 | 228ms / 239ms |
| Cost per investigation (mean) | $0.0000 |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 4 | 100% | 100% |
| oom | 4 | 100% | 100% |
| cpu_throttle | 2 | 100% | 100% |
| config_drift | 3 | 100% | 100% |
| dep_latency | 2 | 50% | 50% |
| dns | 3 | 100% | 100% |
| tls_expired | 3 | 100% | 100% |
| rate_limit | 2 | 50% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 4 | · | · | · | · | · | · | · | · |
| oom | · | 4 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 2 | · | · | · | · | · | · |
| config_drift | · | · | · | 3 | · | · | · | · | · |
| dep_latency | · | · | · | · | 2 | · | · | · | · |
| dns | · | · | · | · | · | 3 | · | · | · |
| tls_expired | · | · | · | · | · | · | 3 | · | · |
| rate_limit | · | · | · | · | · | · | · | 2 | · |
