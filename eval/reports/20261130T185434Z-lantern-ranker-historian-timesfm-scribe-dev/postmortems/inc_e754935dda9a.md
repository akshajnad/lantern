# Currency service latency propagated to checkout and frontend

CurrencyService calls became extremely slow for both checkoutservice and frontend, with latency then propagating through checkoutservice to frontend. The investigation ranked currencyservice dependency latency as the primary hypothesis.

**Impact.** Checkout and frontend requests experienced elevated p95 latency; request rates for frontend and productcatalogservice fell below forecast.

## Root cause

**currencyservice / dep_latency.** Both frontend and checkoutservice independently observed slow currencyservice calls, consistent with latency propagating through checkoutservice to frontend. (ev:metric:9fa0c30473ec, ev:metric:70cb7abd2452, ev:metric:912a68a41a9c, ev:metric:605b53cd7f2f)

## Timeline (UTC)

- **12:33:05** Checkoutservice-to-currencyservice Convert p95 rose to 488ms from a 5ms baseline; frontend currency calls also showed p95 around 491–492ms from a 5ms baseline. (ev:metric:9fa0c30473ec, ev:metric:70cb7abd2452, ev:metric:912a68a41a9c)
- **12:33:05** Frontend-to-checkoutservice PlaceOrder p95 rose to 2410ms from a 24ms baseline, while checkoutservice server p95 rose to 2425ms from a 23ms baseline. (ev:metric:605b53cd7f2f, ev:metric:6e3560edc85f)
- **12:33:05** Frontend server p95 rose to 3508ms from a 31ms baseline. (ev:metric:e0a5df85e422)
- **12:33:20** Frontend request rate fell below its forecast. (ev:metric:be00e0f10072)
- **12:35:05** Service latency alerts fired for checkoutservice and frontend. (ev:alert:7022caa5f317, ev:alert:540be252773b)

## Mitigation

Escalate currencyservice; mitigation status is suggested.

## Follow-ups

- Add alerting for elevated currencyservice dependency latency as observed by callers.
- Add detection for latency propagation from currencyservice through checkoutservice to frontend.
- Review currencyservice latency and request-rate dashboards during incident response.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
