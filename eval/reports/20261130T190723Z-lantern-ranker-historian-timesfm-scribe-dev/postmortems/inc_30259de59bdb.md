# Shippingservice CPU throttling increased latency

Shippingservice’s CPU limit was reduced from 200m to 15m, followed by CPU throttling rising from a 1% baseline to 47% of periods. Callers observed elevated shipping latency, and a ContainerCPUThrottled alert fired.

**Impact.** Frontend and checkoutservice experienced elevated latency on calls to shippingservice.

## Root cause

**shippingservice / cpu_throttle.** The CPU limit dropped from 200m to 15m immediately before shipping latency rose, and throttling increased from 1% to 47% of periods. (ev:change:3834b30fb78c, ev:metric:fe4aaa893148, ev:metric:fda60eb3efa8, ev:metric:7bac0173455f, ev:metric:100c24d4b815, ev:alert:7e9f47013817)

## Timeline (UTC)

- **00:54:47** Shippingservice CPU limit changed from 200m to 15m. (ev:change:3834b30fb78c)
- **00:55:01** Checkoutservice client latency to shippingservice exceeded its forecast. (ev:metric:7bac0173455f)
- **00:56:01** Frontend p95 latency to ShippingService/GetQuote rose to 662ms from a 22ms baseline. (ev:metric:100c24d4b815)
- **00:56:16** Shippingservice was CPU-throttled in 47% of periods, compared with a 1% baseline. (ev:metric:fe4aaa893148, ev:metric:fda60eb3efa8)
- **00:58:16** The ContainerCPUThrottled alert fired for shippingservice. (ev:alert:7e9f47013817)

## Mitigation

Rollback of the shippingservice deployment was suggested; the provided investigation facts do not confirm that it was performed.

## Follow-ups

- Add safeguards or review checks for shippingservice CPU-limit reductions.
- Alert on CPU throttling increases before caller latency becomes elevated.
- Track shippingservice caller latency alongside CPU throttling in the service dashboard.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
