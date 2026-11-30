# Elevated currencyservice latency propagated to checkoutservice and frontend

Currencyservice calls from both frontend and checkoutservice showed sharply elevated latency, consistent with the ranked hypothesis that dependency latency propagated to those services. Frontend traffic also dropped, and latency alerts fired for frontend and checkoutservice.

**Impact.** Frontend traffic fell to 1.71 rps from a 5.42 rps baseline. Frontend and checkoutservice experienced elevated latency, including p95 values of 10,000 ms and 9,750 ms respectively.

## Root cause

**currencyservice / dep_latency.** The ranked #1 hypothesis is that high latency in currencyservice calls propagated to checkoutservice and frontend. (ev:metric:b6a5a4993b6f, ev:metric:cd559b5efbb8, ev:metric:7e72a0c0029d, ev:metric:0b5f9003cd6a)

## Timeline (UTC)

- **10:41:10** Checkoutservice image changed to v0.10.8. (ev:change:871682c401c2)
- **10:41:48** Frontend traffic was 1.71 rps versus a 5.42 rps baseline. (ev:metric:19176aaf5555, ev:metric:b0a0a0af3f83)
- **10:41:54** Frontend-to-checkoutservice PlaceOrder p95 latency rose to 9750 ms from a 24 ms baseline. (ev:metric:f7f5067e9d2a)
- **10:42:54** Frontend-to-currencyservice GetSupportedCurrencies p95 latency rose to 4875 ms from a 5 ms baseline; frontend p95 reached 10000 ms. (ev:metric:b6a5a4993b6f, ev:metric:a4f81d0c8ccb)
- **10:43:09** Currencyservice Convert p95 latency was 4875 ms from both checkoutservice and frontend; checkoutservice p95 reached 9750 ms. (ev:metric:cd559b5efbb8, ev:metric:7e72a0c0029d, ev:metric:0b5f9003cd6a)
- **10:45:09** ServiceLatencyP95High alerts fired for checkoutservice and frontend. (ev:alert:713ff4ca95f9, ev:alert:ed9ac062b44b)

## Mitigation

Escalate service/currencyservice; mitigation status is suggested.

## Follow-ups

- Add detection for elevated currencyservice dependency latency and alert before it propagates to callers.
- Track caller-side latency and traffic together to help identify cross-service impact earlier.
- Review dependency timeout and failure-handling behavior in frontend and checkoutservice.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
