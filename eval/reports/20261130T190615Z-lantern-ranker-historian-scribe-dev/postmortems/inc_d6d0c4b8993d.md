# Checkoutservice CPU throttling and elevated latency

Checkoutservice latency rose after its CPU limit was reduced from 200m to 20m, alongside increased CPU throttling. The investigation ranked checkoutservice / cpu_throttle as the root cause.

**Impact.** Checkoutservice p95 latency increased, and frontend PlaceOrder latency was elevated.

## Root cause

**checkoutservice / cpu_throttle.** The CPU limit fell from 200m to 20m shortly before checkoutservice showed substantial throttling and elevated latency. (ev:change:61b44a5e91e4, ev:metric:3221e36b74aa, ev:metric:f2011449bd84, ev:metric:6236315e97e6, ev:alert:7689ef5a2327)

## Timeline (UTC)

- **12:47:09** Checkoutservice CPU limit changed from 200m to 20m. (ev:change:61b44a5e91e4)
- **12:47:56** Frontend PlaceOrder p95 increased to 969ms from a 225ms baseline. (ev:metric:c912a9f29e61)
- **12:48:11** Checkoutservice was CPU-throttled in 43% of periods, versus a 2% baseline; its server p95 latency was 958ms versus 224ms. (ev:metric:3221e36b74aa, ev:metric:f2011449bd84, ev:metric:6236315e97e6)
- **12:50:26** ContainerCPUThrottled alert fired for checkoutservice. (ev:alert:7689ef5a2327)
- **12:50:41** ServiceLatencyP95High alert fired for checkoutservice. (ev:alert:8f43065cdf0d)

## Mitigation

Rollback deployment/checkoutservice was suggested.

## Follow-ups

- Add safeguards or review checks for checkoutservice CPU limit reductions.
- Alert on checkoutservice CPU throttling before latency becomes elevated.
- Correlate deployment changes with CPU throttling and service latency alerts.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
