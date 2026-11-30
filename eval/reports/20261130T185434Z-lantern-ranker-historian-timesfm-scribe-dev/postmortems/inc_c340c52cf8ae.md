# Product catalog quota exhaustion caused service errors

Product catalog requests began failing with explicit rate-limit quota-exhaustion errors. These failures propagated to frontend, recommendationservice, and checkoutservice, increasing service errors across the affected paths.

**Impact.** Frontend product and recommendation requests and checkout requests failed at elevated rates; recorded failure rates reached 63% for frontend calls to ListProducts, 49% for recommendationservice calls to ListProducts, and 86% for checkoutservice calls to GetProduct.

## Root cause

**productcatalogservice / rate_limit.** Product catalog request quota exhaustion produced explicit rate-limit errors, explaining failures across frontend, recommendationservice, and checkoutservice. (ev:log:558bdd5fb989, ev:trace:431044d0d7ff, ev:metric:996e072b47e9, ev:metric:29f850da0308)

## Timeline (UTC)

- **09:38:25** productcatalogservice client latency p95 exceeded its forecast. (ev:metric:fc544c34aab1)
- **09:39:48** Frontend logs began showing product catalog request quota-exhaustion errors. (ev:log:558bdd5fb989)
- **09:40:05** Traces showed frontend calls to productcatalogservice failing with quota-exhaustion errors. (ev:trace:431044d0d7ff, ev:trace:da6c77139bbc)
- **09:40:25** Failures were recorded across frontend, recommendationservice, and checkoutservice calls to productcatalogservice. (ev:metric:996e072b47e9, ev:metric:7496c937fc2f, ev:metric:29f850da0308)
- **09:41:25** Service and dependency error-rate alerts fired for frontend and its product catalog dependency. (ev:alert:f90411ed1259, ev:alert:4748b366e522)

## Mitigation

Raising the productcatalogservice quota was suggested; the available facts do not confirm it was applied.

## Follow-ups

- Review productcatalogservice quota limits against demand from all callers and adjust capacity to prevent exhaustion.
- Add or tune alerts for productcatalogservice quota-exhaustion errors so detection precedes downstream service alerts.
- Ensure dashboards correlate product catalog quota errors with caller failures across frontend, recommendationservice, and checkoutservice.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
