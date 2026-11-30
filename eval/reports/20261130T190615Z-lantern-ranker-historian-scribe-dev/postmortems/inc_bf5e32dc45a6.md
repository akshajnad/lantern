# Recommendation service failures after rollout

A recommendationservice rollout changed the product catalog address from port 3550 to 3551. Recommendation calls then failed as the service restarted and fell below desired replicas.

**Impact.** Frontend requests that depended on product recommendations failed; frontend calls to RecommendationService/ListRecommendations had a 100% failure ratio.

## Root cause

**recommendationservice / bad_rollout.** The rollout changed the product catalog address from port 3550 to 3551 immediately before recommendationservice connection failures, restarts, and unavailable replicas. (ev:change:1020bc91830d, ev:trace:e2bfce26c783, ev:metric:686fad206376, ev:metric:af2281c6fd31, ev:metric:2a2b886e9f2e)

## Timeline (UTC)

- **04:21:19** Recommendationservice v0.10.8 was deployed with PRODUCT_CATALOG_SERVICE_ADDR changed from productcatalogservice:3550 to productcatalogservice:3551. (ev:change:1020bc91830d)
- **04:21:32** Frontend traces recorded errors calling recommendationservice. (ev:trace:e2bfce26c783, ev:trace:fb829c350a74)
- **04:21:46** Frontend logs reported recommendation requests failing with connection errors, including connection refused. (ev:log:60886c26c3c4, ev:log:677407340bc1)
- **04:22:05** Recommendationservice was below desired replicas and its containers had restarted three times in four minutes. (ev:metric:af2281c6fd31, ev:metric:686fad206376)
- **04:22:20** Frontend calls to RecommendationService/ListRecommendations were failing at a 100% ratio. (ev:metric:2a2b886e9f2e)
- **04:22:35** A PodRestarting alert fired for recommendationservice. (ev:alert:51c545922cf1)

## Mitigation

Rollback deployment/recommendationservice was suggested; no completed mitigation is recorded.

## Follow-ups

- Validate downstream service addresses and ports against service discovery before rollout.
- Gate recommendationservice rollouts on successful product-catalog connectivity and readiness checks.
- Alert on recommendation call failures and unavailable replicas to detect rollout regressions sooner.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
