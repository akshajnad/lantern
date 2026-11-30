# Currencyservice quota exhaustion caused request failures

Currencyservice rejected requests after its quota was exhausted, causing currency operations to fail in the frontend and checkoutservice. The investigation ranked currencyservice rate limiting as the root cause; the productcatalogservice rollout had already been reverted before the observed errors.

**Impact.** Frontend currency-related requests and checkout operations failed. The frontend server error rate peaked at 79%.

## Root cause

**currencyservice / rate_limit.** Currencyservice explicitly rejected requests because its request quota was exhausted, causing failures in both frontend and checkoutservice. (ev:trace:0ca3f2fc52af, ev:log:4d3dfd9d0030, ev:metric:b3f58d348674, ev:metric:e42ca9e08c60)

## Timeline (UTC)

- **04:00:36** The productcatalogservice image was reverted to v0.10.7 before the observed currency errors. (ev:change:566fe9ccf918)
- **04:08:32** Frontend logs reported currency requests failing because currencyservice request quota was exhausted. (ev:log:4d3dfd9d0030)
- **04:08:34** Traces showed frontend calls to currencyservice failing with rate-limit errors. (ev:trace:0ca3f2fc52af, ev:trace:6c9a5aecd3e0)
- **04:08:53** Client error ratios rose for checkoutservice and frontend calls to currencyservice; frontend server errors peaked at 79%. (ev:metric:b3f58d348674, ev:metric:e42ca9e08c60, ev:metric:09fb0c5d928f)
- **04:09:53** Service error and dependency error alerts fired for checkoutservice and frontend. (ev:alert:215126177f30, ev:alert:1a423a753e86)
- **04:10:23** A dependency error alert fired for checkoutservice calls to currencyservice Convert. (ev:alert:e0c24aa72a9f)

## Mitigation

Raising the currencyservice quota was suggested; the investigation facts do not confirm that it was applied.

## Follow-ups

- Review currencyservice quota sizing against request demand and adjust capacity to prevent exhaustion.
- Alert on currencyservice quota consumption and rate-limit rejections before dependent service error rates rise.
- Document and test a response procedure for currencyservice quota exhaustion.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
