# Product catalog latency drove widespread service slowdowns

Multiple callers experienced sharply increased productcatalogservice latency, accompanied by elevated latency in recommendationservice, frontend, and checkoutservice. The investigation ranked productcatalogservice dependency latency as the leading hypothesis.

**Impact.** Elevated latency affected product catalog requests from frontend and checkoutservice, with slowdowns also observed in recommendationservice and frontend.

## Root cause

**productcatalogservice / dep_latency.** Multiple callers experienced sharply increased product catalog latency, explaining the downstream recommendation, frontend and checkout slowdowns. (ev:metric:f36b0f07a6a5, ev:metric:bf2acf085a6a, ev:metric:705891409a3d, ev:metric:48fca0878639)

## Timeline (UTC)

- **11:26:22** Frontend calls to productcatalogservice GetProduct and ListProducts showed p95 latency of 495 ms and 488 ms, respectively, against baselines of 5 ms and 8 ms; recommendationservice calls to ListProducts also rose to 822 ms. (ev:metric:f36b0f07a6a5, ev:metric:bf2acf085a6a, ev:metric:705891409a3d)
- **11:26:22** Frontend and recommendationservice server latency rose, and productcatalogservice request rate fell below its forecast. (ev:metric:c8cd7f483917, ev:metric:1ae27fd335c5, ev:metric:de0a7c179927)
- **11:26:37** Checkoutservice calls to productcatalogservice GetProduct showed p95 latency of 488 ms against a 5 ms baseline; checkoutservice server latency also rose. (ev:metric:48fca0878639, ev:metric:585378a200f9)
- **11:28:37** ServiceLatencyP95High alerts fired for checkoutservice and frontend. (ev:alert:694bcdd2243e, ev:alert:00cb0b6acb35)
- **11:29:07** ServiceLatencyP95High alert fired for recommendationservice. (ev:alert:f5271987cf4b)

## Mitigation

Escalate productcatalogservice; escalation was suggested.

## Follow-ups

- Investigate productcatalogservice dependency latency and address the underlying source.
- Add or tune alerts for elevated productcatalogservice call latency across multiple callers.
- Review caller-facing latency signals so upstream catalog degradation is identified before downstream service alerts fire.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
