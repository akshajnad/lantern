# Shippingservice CPU throttling and elevated latency

Shippingservice latency rose after its CPU limit was reduced from 200m to 15m. CPU throttling and elevated latency for multiple callers were observed, followed by a CPU-throttling alert.

**Impact.** Frontend and checkoutservice experienced elevated latency on shippingservice calls.

## Root cause

**shippingservice / cpu_throttle.** The CPU limit was reduced from 200m to 15m shortly before shippingservice throttling and elevated caller latency. (ev:change:3834b30fb78c, ev:metric:fe4aaa893148, ev:metric:fda60eb3efa8, ev:metric:100c24d4b815, ev:metric:7bac0173455f, ev:alert:7e9f47013817)

## Timeline (UTC)

- **00:54:47** Shippingservice CPU limit was reduced from 200m to 15m. (ev:change:3834b30fb78c)
- **00:56:01** Frontend-to-shippingservice GetQuote p95 latency rose to 662ms from a 22ms baseline. (ev:metric:100c24d4b815)
- **00:56:16** Checkoutservice-to-shippingservice GetQuote p95 latency rose to 175ms from an 8ms baseline; shippingservice was CPU-throttled in 47% of periods, up from 1%. (ev:metric:7bac0173455f, ev:metric:fe4aaa893148, ev:metric:fda60eb3efa8)
- **00:56:31** Checkoutservice-to-shippingservice ShipOrder p95 latency rose to 175ms from a 5ms baseline. (ev:metric:83e9c2997591)
- **00:58:16** ContainerCPUThrottled alert fired for shippingservice. (ev:alert:7e9f47013817)

## Mitigation

Rollback of the shippingservice deployment was suggested; status is suggested.

## Follow-ups

- Add safeguards or review checks for substantial reductions to shippingservice CPU limits.
- Alert on shippingservice CPU throttling before caller latency rises.
- Monitor shippingservice call latency across frontend and checkoutservice.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
