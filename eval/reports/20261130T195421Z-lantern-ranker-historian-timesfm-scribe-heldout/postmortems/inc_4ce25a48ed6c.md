# Elevated checkout and frontend latency from currencyservice dependency latency

Frontend and checkoutservice experienced severe latency as calls to currencyservice rose to 4875ms p95 from a 5ms baseline. The investigation ranked currencyservice dependency latency as the leading hypothesis; no currencyservice change was observed in the supplied evidence.

**Impact.** Frontend traffic fell to 1.71 rps versus a 5.42 rps baseline, with frontend and checkoutservice latency reaching approximately 10 seconds p95.

## Root cause

**currencyservice / dep_latency.** Ranked hypothesis #1: severe currencyservice call latency observed from both frontend and checkoutservice explains the upstream latency. No currencyservice change was observed in the supplied evidence. (ev:metric:b6a5a4993b6f, ev:metric:cd559b5efbb8, ev:metric:7e72a0c0029d, ev:metric:0b5f9003cd6a)

## Timeline (UTC)

- **10:41:48** Frontend traffic was below baseline at 1.71 rps versus 5.42 rps. (ev:metric:19176aaf5555, ev:metric:b0a0a0af3f83)
- **10:41:54** Frontend PlaceOrder calls to checkoutservice reached 9750ms p95 versus a 24ms baseline. (ev:metric:f7f5067e9d2a)
- **10:42:54** Frontend calls to currencyservice reached 4875ms p95 versus a 5ms baseline; frontend server latency reached 10000ms p95 versus 25ms. (ev:metric:b6a5a4993b6f, ev:metric:a4f81d0c8ccb)
- **10:43:09** Checkoutservice calls to currencyservice also reached 4875ms p95 versus a 5ms baseline; checkoutservice server latency reached 9750ms p95 versus 23ms. (ev:metric:cd559b5efbb8, ev:metric:0b5f9003cd6a)
- **10:45:09** High-latency alerts fired for checkoutservice and frontend. (ev:alert:713ff4ca95f9, ev:alert:ed9ac062b44b)

## Mitigation

Escalate currencyservice; mitigation was suggested in the investigation.

## Follow-ups

- Add alerting for elevated currencyservice request latency as observed by callers.
- Add or review dependency-latency dashboards spanning currencyservice callers and upstream service latency.
- Document and rehearse escalation procedures for currencyservice latency incidents.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
