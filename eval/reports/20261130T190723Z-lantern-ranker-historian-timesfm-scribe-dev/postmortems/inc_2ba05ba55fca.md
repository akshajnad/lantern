# Elevated latency associated with slow currencyservice calls

Frontend and checkoutservice experienced elevated latency while calls to currencyservice were roughly 490 ms, far above baseline. The investigation ranked currencyservice dependency latency as the leading hypothesis for the incident.

**Impact.** Elevated latency on checkoutservice and frontend, with request rates below forecast for frontend, productcatalogservice, and recommendationservice.

## Root cause

**currencyservice / dep_latency.** Ranked hypothesis: slow currencyservice calls were experienced independently by frontend and checkoutservice and could propagate into their elevated latency. (ev:metric:00f81d5aec3a, ev:metric:b04d687042a8, ev:metric:a4a983191329, ev:metric:a13ac15d9112)

## Timeline (UTC)

- **14:49:28** Checkoutservice client latency to paymentservice rose above its forecast. (ev:metric:421a331ee337)
- **14:50:13** Checkoutservice and frontend currencyservice calls reached roughly 488–493 ms p95, against 5 ms baselines; checkoutservice and frontend latency also rose sharply. (ev:metric:00f81d5aec3a, ev:metric:b04d687042a8, ev:metric:a13ac15d9112, ev:metric:f5b231e5dfdd, ev:metric:f7d68848281a)
- **14:50:43** Request rates for frontend, productcatalogservice, and recommendationservice fell below forecast. (ev:metric:6e80b312ef3e, ev:metric:2b7e99f66f56, ev:metric:a2a3a44836ab)
- **14:52:28** ServiceLatencyP95High alerts fired for checkoutservice and frontend. (ev:alert:89ad34eed2b5, ev:alert:200e149016cc)

## Mitigation

Escalate currencyservice, as suggested by the investigation.

## Follow-ups

- Add alerting on currencyservice call latency and its impact on dependent services.
- Review currencyservice latency objectives and dashboards for dependency-level visibility.
- Document a response procedure for elevated currencyservice latency, including how to assess effects on frontend and checkoutservice.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
