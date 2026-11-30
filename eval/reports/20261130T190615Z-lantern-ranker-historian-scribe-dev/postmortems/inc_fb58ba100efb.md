# Checkout latency associated with CPU throttling

Checkoutservice latency increased after its CPU limit was reduced from 200m to 20m, with CPU throttling rising at the same time. The investigation ranked checkoutservice CPU throttling as the root cause.

**Impact.** Checkoutservice p95 latency rose to 2050ms from a 227ms baseline, and frontend PlaceOrder p95 rose to 2125ms from a 230ms baseline.

## Root cause

**checkoutservice / cpu_throttle.** The CPU limit fell from 200m to 20m, followed by heavy throttling and elevated checkout latency. (ev:change:565089a4ec8f, ev:metric:ddf0c36abe1c, ev:metric:f7feee90143e, ev:metric:aa4fa53573dc, ev:metric:27f5d21d30cd)

## Timeline (UTC)

- **03:33:16** Checkoutservice CPU limit changed from 200m to 20m. (ev:change:565089a4ec8f)
- **03:33:52** Checkoutservice was CPU-throttled in 49% of periods, versus a 2% baseline. (ev:metric:ddf0c36abe1c, ev:metric:f7feee90143e)
- **03:34:22** Frontend PlaceOrder p95 increased to 2125ms from a 230ms baseline. (ev:metric:27f5d21d30cd)
- **03:34:37** Checkoutservice p95 increased to 2050ms from a 227ms baseline. (ev:metric:aa4fa53573dc)
- **03:36:07** ContainerCPUThrottled alert fired for checkoutservice. (ev:alert:57b519039b2f)
- **03:36:37** ServiceLatencyP95High alert fired for checkoutservice. (ev:alert:429f0924e0c2)

## Mitigation

Rollback deployment/checkoutservice was suggested; completion is not established by the available facts.

## Follow-ups

- Add safeguards against checkoutservice CPU-limit reductions that could cause substantial throttling.
- Alert on checkoutservice CPU throttling and latency increases with thresholds that detect the change sooner.
- Correlate resource-limit changes with service latency and throttling alerts.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
