# Elevated latency across cart operations

Cart operations were slow for both frontend and checkoutservice, alongside elevated latency in frontend and checkoutservice. The ranked investigation identifies cartservice / dep_latency as the leading hypothesis, with moderate confidence.

**Impact.** Frontend cart calls and checkoutservice cart calls had p95 latency of 4875ms, well above their recorded baselines. Elevated service latency alerts fired for frontend and checkoutservice.

## Root cause

**cartservice / dep_latency.** Ranked hypothesis #1: multiple cart operations were slow for both frontend and checkoutservice, consistent with a slowdown at or behind cartservice. This is a hypothesis, not a confirmed direct measurement of cartservice. (ev:metric:e485554de437, ev:metric:6cef302d3c3e, ev:metric:3790d72c0a8e, ev:metric:652f5b74075d)

## Timeline (UTC)

- **18:51:58** paymentservice image changed to v0.10.8. (ev:change:114fb63400e7)
- **18:52:33** checkoutservice-to-paymentservice Charge p95 rose to 227ms from a 24ms baseline. (ev:metric:2dbe79e0d452)
- **18:53:03** frontend-to-checkoutservice PlaceOrder and checkoutservice server p95 rose to 9750ms from a 190ms baseline. (ev:metric:db454f4ba70f, ev:metric:b0c4b2244475)
- **18:53:18** Frontend AddItem and GetCart calls to cartservice had p95 latency of 4875ms, versus a 10ms baseline; frontend server p95 was 4896ms. (ev:metric:e485554de437, ev:metric:6cef302d3c3e, ev:metric:3871a6c98a80)
- **18:53:33** checkoutservice EmptyCart and GetCart calls to cartservice had p95 latency of 4875ms. (ev:metric:3790d72c0a8e, ev:metric:652f5b74075d)
- **18:55:33** ServiceLatencyP95High alert fired for frontend. (ev:alert:30feddf67f2d)
- **18:55:48** ServiceLatencyP95High alert fired for checkoutservice. (ev:alert:505ad63a05cb)

## Mitigation

Escalate service/cartservice; escalation was suggested.

## Follow-ups

- Add cartservice server-side latency and dependency telemetry to distinguish cartservice processing from downstream storage latency.
- Alert on elevated cart-operation latency across multiple callers, with service and operation context.
- Document a response procedure for investigating shared cart-operation latency and escalating to cartservice.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
