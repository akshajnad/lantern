# Cartservice latency propagated to callers

Frontend and checkoutservice saw severe latency while calling cartservice, consistent with cartservice dependency latency propagating upstream. The investigation ranked cartservice / dep_latency as the leading hypothesis.

**Impact.** Frontend cart calls and checkoutservice operations were substantially slower than baseline; latency alerts fired for frontend and checkoutservice.

## Root cause

**cartservice / dep_latency.** Ranked hypothesis #1: severe latency from both frontend and checkoutservice calling cartservice is consistent with a slow dependency propagating latency upstream. (ev:metric:fd7f3018f2d3, ev:metric:b03c9ed7687b, ev:metric:7a6ddb199b4c, ev:metric:f89b4c0b53d0, ev:metric:557a83f9f82f)

## Timeline (UTC)

- **13:13:28** Frontend-to-cartservice client latency exceeded its forecast. (ev:metric:fd7f3018f2d3)
- **13:13:58** Checkoutservice server latency rose to 2425ms, with elevated latency on calls to paymentservice. (ev:metric:557a83f9f82f, ev:metric:8aa92dd93d95)
- **13:14:28** Both frontend and checkoutservice showed elevated latency calling cartservice. (ev:metric:b03c9ed7687b, ev:metric:7a6ddb199b4c, ev:metric:f89b4c0b53d0)
- **13:16:43** ServiceLatencyP95High alerts fired for checkoutservice and frontend. (ev:alert:5168b7ea702c, ev:alert:e6421b0df11c)

## Mitigation

Escalate service/cartservice; mitigation is suggested.

## Follow-ups

- Add or refine cartservice dependency-latency alerts to detect degradation before it propagates to callers.
- Add dashboards correlating cartservice latency with frontend and checkoutservice request latency.
- Document and rehearse the escalation and mitigation procedure for cartservice latency.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
