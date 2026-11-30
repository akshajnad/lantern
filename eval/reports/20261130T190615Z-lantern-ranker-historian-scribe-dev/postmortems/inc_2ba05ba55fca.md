# Elevated latency associated with currencyservice

Checkoutservice and frontend experienced elevated latency, with both showing slow calls to currencyservice. The investigation ranked currencyservice dependency latency as the primary hypothesis.

**Impact.** Elevated latency affected checkoutservice and frontend; latency alerts fired for both services.

## Root cause

**currencyservice / dep_latency.** Ranked hypothesis: elevated currencyservice latency is the shared upstream source of the checkoutservice and frontend slowdowns. (ev:metric:00f81d5aec3a, ev:metric:b04d687042a8, ev:metric:a4a983191329, ev:metric:a13ac15d9112)

## Timeline (UTC)

- **14:50:13** Metrics showed elevated currencyservice call latency from checkoutservice and frontend, alongside elevated frontend calls to checkoutservice. (ev:metric:00f81d5aec3a, ev:metric:b04d687042a8, ev:metric:a4a983191329, ev:metric:a13ac15d9112)
- **14:52:28** ServiceLatencyP95High alerts fired for checkoutservice and frontend. (ev:alert:89ad34eed2b5, ev:alert:200e149016cc)

## Mitigation

Escalate currencyservice, as suggested by the investigation.

## Follow-ups

- Alert on elevated currencyservice call latency from dependent services.
- Add dashboards correlating currencyservice latency with checkoutservice and frontend latency.
- Review dependency timeout and resilience behavior for currencyservice calls.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
