### lantern-ranker-lite on dev (n=24)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 88% |
| Top-3 (service + class) | 92% |
| Top-1 service only | 88% |
| Mitigation correct / safe | 88% / 92% |
| Unsafe executions | 0 |
| Evidence-citation validity | 100% |
| Time to first hypothesis p50 / p95 | 835ms / 884ms |
| Time to final ranking p50 / p95 | 9.525s / 1m10.909s |
| Cost per investigation (mean) | $0.0010 |
| Errored investigations | 1 |
| LLM fell back to rules | 1 of 24 |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 4 | 100% | 100% |
| oom | 4 | 100% | 100% |
| cpu_throttle | 2 | 100% | 100% |
| config_drift | 4 | 75% | 75% |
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
| config_drift | · | · | · | 3 | · | · | · | · | 1 |
| dep_latency | · | · | · | · | 2 | · | · | · | · |
| dns | · | · | · | · | · | 3 | · | · | · |
| tls_expired | · | · | · | · | · | · | 3 | · | · |
| rate_limit | · | · | · | · | · | · | · | 2 | · |
