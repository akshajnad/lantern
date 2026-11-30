# Checkout latency following CPU limit reduction

Checkoutservice’s CPU limit was reduced from 200m to 20m, followed by substantial CPU throttling and elevated checkout latency. The investigation ranked checkoutservice CPU throttling as the root cause.

**Impact.** Checkoutservice p95 latency reached 958ms versus a 224ms baseline, and frontend PlaceOrder p95 reached 969ms versus a 225ms baseline.

## Root cause

**checkoutservice / cpu_throttle.** Checkoutservice's CPU limit fell from 200m to 20m, followed by substantial throttling and increased checkout latency observed by both the service and frontend. (ev:change:61b44a5e91e4, ev:metric:3221e36b74aa, ev:metric:f2011449bd84, ev:metric:6236315e97e6, ev:metric:c912a9f29e61)

## Timeline (UTC)

- **12:47:09** Checkoutservice CPU limit changed from 200m to 20m. (ev:change:61b44a5e91e4)
- **12:48:11** Checkoutservice was CPU-throttled in 43% of periods, compared with a 2% baseline; its client latency also rose above forecast. (ev:metric:3221e36b74aa, ev:metric:f2011449bd84, ev:metric:0490a9eaad7d)
- **12:48:26** Checkoutservice p95 server latency reached 958ms versus a 224ms baseline, with latency above forecast. (ev:metric:6236315e97e6)
- **12:47:56** Frontend PlaceOrder p95 reached 969ms versus a 225ms baseline. (ev:metric:c912a9f29e61)
- **12:50:26** ContainerCPUThrottled alert fired for checkoutservice. (ev:alert:7689ef5a2327)
- **12:50:41** ServiceLatencyP95High alert fired for checkoutservice. (ev:alert:8f43065cdf0d)

## Mitigation

Rollback deployment/checkoutservice was suggested; completion is not confirmed.

## Follow-ups

- Add safeguards or review for checkoutservice CPU limit reductions before deployment.
- Alert on checkoutservice CPU throttling and latency together to detect this failure mode earlier.
- Verify rollback completion and confirm CPU throttling and checkout latency return to baseline.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
