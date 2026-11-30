# Checkout latency increase associated with CPU throttling

Checkout latency rose across checkout and frontend-to-checkout requests, and checkoutservice was subsequently observed heavily CPU-throttled. The leading investigation hypothesis is a checkoutservice CPU-limit reduction; some client-latency increases were recorded before that change.

**Impact.** Elevated checkoutservice and frontend-to-checkout latency was observed. The supplied evidence does not quantify affected requests or customers.

## Root cause

**checkoutservice / cpu_throttle.** A tenfold CPU limit reduction was followed by heavy checkout throttling and elevated checkout and frontend-to-checkout latency, although some client latency increases preceded the change. (ev:change:565089a4ec8f, ev:metric:ddf0c36abe1c, ev:metric:f7feee90143e, ev:metric:aa4fa53573dc, ev:metric:27f5d21d30cd)

## Timeline (UTC)

- **03:32:52** Checkoutservice client latency to the trace collector increased, with a forecast break also recorded for calls to cartservice. (ev:metric:7b3b9951fbe3, ev:metric:905a4afa18f1)
- **03:33:16** Checkoutservice CPU limit was reduced from 200m to 20m. (ev:change:565089a4ec8f)
- **03:33:52** Checkoutservice was CPU-throttled in 49% of periods, compared with a 2% baseline. (ev:metric:ddf0c36abe1c, ev:metric:f7feee90143e)
- **03:34:22** Frontend-to-checkout PlaceOrder p95 latency rose to 2125ms from a 230ms baseline; checkoutserver latency also exceeded its forecast. (ev:metric:27f5d21d30cd, ev:metric:aa4fa53573dc)
- **03:36:07** The ContainerCPUThrottled alert fired for checkoutservice. (ev:alert:57b519039b2f)
- **03:36:37** The ServiceLatencyP95High alert fired for checkoutservice. (ev:alert:429f0924e0c2)

## Mitigation

Rollback of deployment/checkoutservice was suggested; the supplied evidence does not confirm that it was performed.

## Follow-ups

- Add safeguards or review for checkoutservice CPU-limit reductions before deployment.
- Alert on checkoutservice CPU throttling and latency together so correlated regressions are detected earlier.
- Track checkoutservice and frontend-to-checkout latency against CPU-limit changes in deployment monitoring.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
