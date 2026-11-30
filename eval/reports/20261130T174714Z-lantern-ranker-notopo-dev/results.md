### lantern-ranker-notopo on dev (n=73)

| Metric | Measured |
|---|---|
| Top-1 (service + class) | 96% |
| Top-3 (service + class) | 99% |
| Top-1 service only | 96% |
| Mitigation correct / safe | 96% / 97% |
| Unsafe executions | 0 |
| Evidence-citation validity | 100% |
| Time to first hypothesis p50 / p95 | 943ms / 964ms |
| Time to final ranking p50 / p95 | 5.101s / 7.745s |
| Cost per investigation (mean) | $0.0030 |

**By noise variant**

| Variant | n | Top-1 |
|---|---|---|
| clean | 28 | 100% |
| decoy | 18 | 89% |
| decoy+adjacent | 12 | 100% |
| decoy+config | 11 | 91% |
| decoy+config+adjacent | 4 | 100% |

**Per class**

| Class | n | Top-1 | Top-3 |
|---|---|---|---|
| bad_rollout | 9 | 100% | 100% |
| oom | 10 | 100% | 100% |
| cpu_throttle | 6 | 100% | 100% |
| config_drift | 10 | 100% | 100% |
| dep_latency | 9 | 89% | 89% |
| dns | 7 | 100% | 100% |
| tls_expired | 13 | 85% | 100% |
| rate_limit | 9 | 100% | 100% |

**Confusion matrix** (rows: true class, columns: predicted top-1 class)

| true \ pred | rollout | oom | cpu | config | latency | dns | tls | ratelim | none |
|---|---|---|---|---|---|---|---|---|---|
| bad_rollout | 9 | · | · | · | · | · | · | · | · |
| oom | · | 10 | · | · | · | · | · | · | · |
| cpu_throttle | · | · | 6 | · | · | · | · | · | · |
| config_drift | · | · | · | 10 | · | · | · | · | · |
| dep_latency | · | · | · | · | 9 | · | · | · | · |
| dns | · | · | · | · | · | 7 | · | · | · |
| tls_expired | 2 | · | · | · | · | · | 11 | · | · |
| rate_limit | · | · | · | · | · | · | · | 9 | · |
