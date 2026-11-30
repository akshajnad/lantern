# Frontend rollout caused product catalog connection failures

The frontend rollout changed the product catalog service port from 3550 to 3551. Frontend requests then timed out dialing port 3551, and calls to the product catalog service failed completely.

**Impact.** Frontend requests depending on product catalog operations experienced connection failures; frontend server errors peaked at 79%.

## Root cause

**frontend / bad_rollout.** The frontend rollout changed the product catalog port from 3550 to 3551, followed by dialing timeouts on port 3551 and complete failure of catalog calls. (ev:change:d7747d429eac, ev:log:f040880a4140, ev:metric:a00bcbf4ae65, ev:metric:3d894901014d)

## Timeline (UTC)

- **16:04:29** Frontend v0.10.8 rollout changed PRODUCT_CATALOG_SERVICE_ADDR from port 3550 to 3551. (ev:change:d7747d429eac)
- **16:04:41** Traces showed frontend errors, including connection errors calling productcatalogservice. (ev:trace:2f4124c60167, ev:trace:5cb513ae0c3b)
- **16:05:01** Frontend logs reported dialing timeouts to product catalog at port 3551. (ev:log:f040880a4140)
- **16:05:32** Frontend calls to both product catalog methods failed 100%; frontend server errors peaked at 79%. (ev:metric:a00bcbf4ae65, ev:metric:3d894901014d, ev:metric:6f316b3d0c0b)
- **16:06:47** Service error rate and product catalog ListProducts dependency alerts fired. (ev:alert:ad04c106c4b7, ev:alert:13f75ce3f9a4)

## Mitigation

Rollback deployment/frontend was suggested; no completed mitigation is documented.

## Follow-ups

- Validate the product catalog service address and port during frontend rollout checks.
- Add rollout gating that detects failed product catalog calls and frontend error-rate increases.
- Alert on dependency connection failures early enough to shorten detection time.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
