# Currency service quota exhaustion caused request failures

Currencyservice rejected requests after its quota was exhausted, causing currency operations to fail in frontend and checkoutservice. The failures appeared in logs and traces before related error-rate alerts fired.

**Impact.** Frontend currency retrieval and conversion requests failed, and checkout requests also failed when currency conversion could not complete. Frontend server errors peaked at 79%.

## Root cause

**currencyservice / rate_limit.** Currencyservice explicitly rejected requests because its request quota was exhausted, explaining currency failures in both frontend and checkoutservice. (ev:log:4d3dfd9d0030, ev:trace:0ca3f2fc52af, ev:metric:b3f58d348674, ev:metric:e42ca9e08c60, ev:log:d9443ac126a0)

## Timeline (UTC)

- **04:06:53** Checkoutservice latency rose above forecast, including latency on calls to shippingservice. (ev:metric:c4d7ef19b994, ev:metric:0676a49975d1)
- **04:08:32** Frontend logs began reporting currencyservice quota-exhaustion errors on currency retrieval. (ev:log:4d3dfd9d0030)
- **04:08:34** Frontend traces showed failures calling currencyservice due to rate limiting. (ev:trace:0ca3f2fc52af, ev:trace:6c9a5aecd3e0)
- **04:08:37** Frontend logs showed checkout failures after currency conversion failed. (ev:log:d9443ac126a0)
- **04:08:53** Currencyservice call failure rates rose to 87% from checkoutservice and 82% from frontend; frontend server errors peaked at 79%. (ev:metric:b3f58d348674, ev:metric:e42ca9e08c60, ev:metric:09fb0c5d928f)
- **04:09:53** Service error-rate and frontend checkout dependency alerts fired. (ev:alert:215126177f30, ev:alert:1a423a753e86)

## Mitigation

Suggested mitigation: raise the currencyservice quota.

## Follow-ups

- Review and size currencyservice quotas against expected request demand.
- Alert on currencyservice quota exhaustion before dependent services experience elevated errors.
- Track currencyservice dependency error rates and frontend/checkout conversion failures together to speed up diagnosis.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
