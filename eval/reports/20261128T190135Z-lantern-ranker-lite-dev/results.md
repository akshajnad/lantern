### lantern-ranker-lite on dev (n=25)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 92% |
| Top-3 (service + class) | 96% |
| Top-1 service only | 92% |
| Mitigation correct / safe | 92% / 96% |
| Unsafe executions | 0 |
| Evidence-citation validity | 100% |
| Time to first hypothesis p50 / p95 | 991ms / 1.015s |
| Time to final ranking p50 / p95 | 2.223s / 2.706s |
| Cost per investigation (mean) | $0.0010 |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 4 | 100% | 100% |
| oom | 4 | 100% | 100% |
| cpu_throttle | 2 | 100% | 100% |
| config_drift | 4 | 100% | 100% |
| dep_latency | 3 | 33% | 67% |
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
| dep_latency | 1 | · | · | · | 2 | · | · | · | · |
| dns | · | · | · | · | · | 3 | · | · | · |
| tls_expired | · | · | · | · | · | · | 3 | · | · |
| rate_limit | · | · | · | · | · | · | · | 2 | · |
