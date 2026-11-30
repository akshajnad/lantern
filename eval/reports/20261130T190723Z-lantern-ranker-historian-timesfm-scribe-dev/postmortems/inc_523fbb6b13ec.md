# Frontend rollout caused product catalog connection failures

The frontend rollout changed the product catalog address from port 3550 to 3551, and subsequent calls to that port timed out. Frontend product catalog calls failed completely, with frontend server errors peaking at 79%.

**Impact.** Frontend product listing and product retrieval calls to productcatalogservice failed 100%; frontend server errors reached 79%.

## Root cause

**frontend / bad_rollout.** The frontend rollout changed the product catalog port from 3550 to 3551, and subsequent calls timed out on port 3551. (ev:change:d7747d429eac, ev:log:f040880a4140, ev:metric:a00bcbf4ae65, ev:metric:3d894901014d)

## Timeline (UTC)

- **16:04:29** Frontend v0.10.8 rollout changed PRODUCT_CATALOG_SERVICE_ADDR from productcatalogservice:3550 to productcatalogservice:3551. (ev:change:d7747d429eac)
- **16:04:41** Frontend traces recorded connection errors calling productcatalogservice. (ev:trace:2f4124c60167, ev:trace:5cb513ae0c3b)
- **16:05:01** Frontend logs showed product requests timing out while dialing productcatalogservice on port 3551. (ev:log:f040880a4140, ev:log:74458e79c6bc)
- **16:05:32** Frontend GetProduct and ListProducts calls failed 100%, and frontend server errors peaked at 79%. (ev:metric:a00bcbf4ae65, ev:metric:3d894901014d, ev:metric:6f316b3d0c0b)
- **16:06:47** ServiceErrorRateHigh and ListProducts DependencyErrorRateHigh alerts fired for the frontend. (ev:alert:ad04c106c4b7, ev:alert:13f75ce3f9a4)
- **16:07:02** GetProduct DependencyErrorRateHigh alert fired for the frontend. (ev:alert:4f84ac1b8b66)

## Mitigation

Rollback deployment/frontend was suggested; the investigation facts do not report that it was executed.

## Follow-ups

- Validate dependent service addresses and ports during frontend rollout checks.
- Add a rollout gate that exercises product catalog calls before promoting a frontend release.
- Alert on frontend dependency connection timeouts and elevated product catalog call failures.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
