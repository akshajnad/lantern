# Product catalog latency drove downstream service degradation

Product catalog latency increased sharply, with multiple independent callers observing slow responses. Recommendation, checkout, and frontend latency rose alongside it, consistent with the ranked root-cause hypothesis.

**Impact.** Elevated latency was observed in product catalog callers and in recommendationservice, checkoutservice, and frontend.

## Root cause

**productcatalogservice / dep_latency.** Multiple independent callers observed product catalog latency, explaining the downstream recommendation and checkout symptoms. (ev:metric:f36b0f07a6a5, ev:metric:bf2acf085a6a, ev:metric:705891409a3d, ev:metric:48fca0878639, ev:metric:1ae27fd335c5)

## Timeline (UTC)

- **11:25:22** Checkoutservice observed increased latency calling paymentservice. (ev:metric:4daf6ba8ce64)
- **11:26:22** Frontend and recommendationservice observed increased product catalog latency; frontend and recommendationservice server latency also rose. (ev:metric:f36b0f07a6a5, ev:metric:bf2acf085a6a, ev:metric:705891409a3d, ev:metric:1ae27fd335c5, ev:metric:c8cd7f483917)
- **11:26:37** Checkoutservice observed increased product catalog and checkout latency. (ev:metric:48fca0878639, ev:metric:3c6144827b3e, ev:metric:585378a200f9)
- **11:28:37** Service latency alerts fired for checkoutservice and frontend. (ev:alert:694bcdd2243e, ev:alert:00cb0b6acb35)
- **11:29:07** Service latency alert fired for recommendationservice. (ev:alert:f5271987cf4b)

## Mitigation

Escalate service/productcatalogservice (suggested).

## Follow-ups

- Add alerting for product catalog latency as observed by multiple independent callers.
- Add dashboards correlating product catalog latency with recommendationservice and checkoutservice latency.
- Document an escalation procedure for product catalog dependency-latency incidents.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
