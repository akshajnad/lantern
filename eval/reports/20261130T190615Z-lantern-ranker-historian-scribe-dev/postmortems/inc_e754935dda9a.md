# Elevated currencyservice latency caused checkout and frontend latency

At 12:33:05, currencyservice latency was elevated for requests from both checkoutservice and frontend, alongside elevated checkoutservice and frontend latency. Alerts for both services fired at 12:35:05; the leading investigation hypothesis identifies currencyservice dependency latency as the root cause.

**Impact.** Elevated p95 latency for checkoutservice and frontend, with ServiceLatencyP95High alerts firing for both.

## Root cause

**currencyservice / dep_latency.** The leading hypothesis is elevated currencyservice dependency latency: both checkoutservice and frontend observed elevated latency to currencyservice, alongside their own elevated latency. (ev:metric:9fa0c30473ec, ev:metric:70cb7abd2452, ev:metric:912a68a41a9c, ev:metric:605b53cd7f2f)

## Timeline (UTC)

- **12:24:19** checkoutservice currency service address was reverted to currencyservice:7000 before the latency symptoms. (ev:change:75cc1679f230)
- **12:33:05** checkoutservice and frontend both recorded elevated latency to currencyservice; frontend also recorded elevated checkoutservice latency. (ev:metric:9fa0c30473ec, ev:metric:70cb7abd2452, ev:metric:912a68a41a9c, ev:metric:605b53cd7f2f)
- **12:33:05** Server-side p95 latency was elevated for checkoutservice and frontend. (ev:metric:6e3560edc85f, ev:metric:e0a5df85e422)
- **12:35:05** ServiceLatencyP95High alerts fired for checkoutservice and frontend. (ev:alert:7022caa5f317, ev:alert:540be252773b)

## Mitigation

Escalate currencyservice, as suggested by the investigation.

## Follow-ups

- Add or tune alerts for elevated currencyservice latency observed by multiple callers.
- Add a runbook step to check shared dependency latency when checkoutservice and frontend latency rise together.
- Review currencyservice latency metrics during incident triage to help distinguish dependency latency from caller-side symptoms.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
