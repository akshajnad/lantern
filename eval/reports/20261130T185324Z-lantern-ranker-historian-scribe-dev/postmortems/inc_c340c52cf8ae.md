# Product catalog quota exhaustion caused service errors

Product catalog quota rejections drove failures in frontend, checkout, and recommendation calls. The investigation ranked productcatalogservice rate limiting as the root cause.

**Impact.** Frontend requests and dependent checkout and recommendation operations failed; observed error rates reached 80% for checkout calls and 48% for frontend server errors.

## Root cause

**productcatalogservice / rate_limit.** Explicit quota-exhaustion errors from productcatalogservice explain failures in frontend, checkout, and recommendation calls. (ev:trace:431044d0d7ff, ev:trace:687f425e0f16, ev:metric:996e072b47e9, ev:log:558bdd5fb989)

## Timeline (UTC)

- **09:39:48** Frontend logs began showing product catalog quota-exhaustion errors. (ev:log:558bdd5fb989)
- **09:40:05** Traces showed quota-exhaustion errors on frontend calls to productcatalogservice. (ev:trace:431044d0d7ff, ev:trace:da6c77139bbc)
- **09:40:25** Errors affected frontend, recommendationservice, and checkoutservice calls involving productcatalogservice. (ev:metric:996e072b47e9, ev:metric:25592d5a3f18, ev:metric:ca6b38e59d16)
- **09:41:25** Frontend service and product catalog dependency alerts fired. (ev:alert:f90411ed1259, ev:alert:4748b366e522)

## Mitigation

Raise the productcatalogservice quota; this mitigation was suggested.

## Follow-ups

- Review and size productcatalogservice quotas against caller demand.
- Alert on quota exhaustion before dependent service error rates rise.
- Track quota rejection rates across productcatalogservice callers.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
