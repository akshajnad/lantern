# Cartservice latency affected frontend and checkout

Elevated latency was observed in cart operations called by both frontend and checkoutservice. The investigation ranked cartservice dependency latency as the leading hypothesis.

**Impact.** Frontend and checkoutservice calls involving cartservice had elevated p95 latency; alerts fired for frontend and checkoutservice.

## Root cause

**cartservice / dep_latency.** Multiple cart operations are slow for both frontend and checkoutservice, pointing to cartservice latency upstream of their symptoms. (ev:metric:fd7f3018f2d3, ev:metric:7a6ddb199b4c, ev:metric:f89b4c0b53d0, ev:metric:b03c9ed7687b)

## Timeline (UTC)

- **13:13:58** Frontend-to-checkoutservice PlaceOrder p95 rose to 2425ms from a 190ms baseline; checkoutservice p95 also rose to 2425ms from 190ms. (ev:metric:a038946ae1d0, ev:metric:557a83f9f82f)
- **13:14:13** Frontend-to-cartservice GetCart p95 rose to 978ms from a 10ms baseline, and frontend p95 rose to 2200ms from 208ms. (ev:metric:fd7f3018f2d3, ev:metric:6a2c66120441)
- **13:14:28** Checkoutservice EmptyCart and GetCart calls to cartservice reached 975ms p95; frontend AddItem to cartservice reached 2425ms p95. (ev:metric:7a6ddb199b4c, ev:metric:f89b4c0b53d0, ev:metric:b03c9ed7687b)
- **13:16:43** ServiceLatencyP95High alerts fired for checkoutservice and frontend. (ev:alert:5168b7ea702c, ev:alert:e6421b0df11c)

## Mitigation

Escalate service/cartservice (suggested).

## Follow-ups

- Add alerting for elevated latency across cartservice operations and its callers.
- Add dashboards that correlate cartservice operation latency with frontend and checkoutservice latency.
- Document an escalation and response runbook for cartservice latency.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
