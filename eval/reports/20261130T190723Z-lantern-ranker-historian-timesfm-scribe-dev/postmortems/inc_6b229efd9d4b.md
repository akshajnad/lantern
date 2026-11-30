# Elevated latency involving cartservice

Frontend and checkoutservice calls to cartservice showed severe latency, alongside elevated latency in those callers. The investigation ranked cartservice dependency latency as the leading hypothesis; no cartservice change or resource evidence was reported.

**Impact.** Frontend and checkoutservice experienced elevated latency, including slow cartservice calls. The supplied evidence does not quantify affected requests or users.

## Root cause

**cartservice / dep_latency.** Ranked first as the leading hypothesis: multiple frontend and checkoutservice calls to cartservice showed severe latency. No cartservice change or resource evidence was reported. (ev:metric:e485554de437, ev:metric:6cef302d3c3e, ev:metric:3790d72c0a8e, ev:metric:652f5b74075d)

## Timeline (UTC)

- **18:52:33** Checkoutservice-to-paymentservice Charge latency rose to 227 ms p95 from a 24 ms baseline. (ev:metric:2dbe79e0d452)
- **18:53:03** Frontend-to-checkoutservice PlaceOrder and checkoutservice server latency rose to 9750 ms p95 from a 190 ms baseline. (ev:metric:db454f4ba70f, ev:metric:b0c4b2244475)
- **18:53:18** Frontend-to-cartservice AddItem and GetCart latency rose to 4875 ms p95 from a 10 ms baseline. (ev:metric:e485554de437, ev:metric:6cef302d3c3e)
- **18:53:33** Checkoutservice-to-cartservice EmptyCart and GetCart latency rose to 4875 ms p95 from baselines of 5 ms and 7 ms. (ev:metric:3790d72c0a8e, ev:metric:652f5b74075d)
- **18:55:33** Frontend ServiceLatencyP95High alert fired. (ev:alert:30feddf67f2d)
- **18:55:48** Checkoutservice ServiceLatencyP95High alert fired. (ev:alert:505ad63a05cb)

## Mitigation

Escalate service/cartservice (suggested).

## Follow-ups

- Investigate cartservice latency and its dependencies, using the affected AddItem, GetCart, and EmptyCart paths.
- Add or tune alerts for elevated latency on cartservice client calls from frontend and checkoutservice.
- Add dashboards correlating cartservice dependency latency with frontend and checkoutservice server latency.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
