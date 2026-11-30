# Recommendation service rollout caused unavailable recommendation calls

A recommendationservice rollout changed the image and PRODUCT_CATALOG_SERVICE_ADDR port, followed by repeated restarts, unavailable replicas, and failed frontend recommendation calls. The evidence supports recommendationservice / bad_rollout as the root cause.

**Impact.** Frontend calls to RecommendationService/ListRecommendations failed 100%, with elevated frontend latency and errors on cart and product requests.

## Root cause

**recommendationservice / bad_rollout.** The rollout changed the product catalog port alongside the image, followed by recommendationservice restarts, unavailable replicas, and failed frontend calls. (ev:change:cd3f853ec106, ev:metric:5f7226e3de53, ev:metric:fc01f34468f3, ev:metric:9b341c8e8dc5)

## Timeline (UTC)

- **12:16:26** productcatalogservice image changed from v0.10.7 to v0.10.8. (ev:change:b321a5d2e9fb)
- **12:17:23** recommendationservice rollout changed its image and PRODUCT_CATALOG_SERVICE_ADDR from port 3550 to 3551. (ev:change:cd3f853ec106)
- **12:17:40** Frontend traces showed connection errors calling recommendationservice. (ev:trace:e0243239d6b6, ev:trace:f15de1acf55d)
- **12:18:13** Frontend recommendation calls were failing 100%; recommendationservice was below desired replicas and had restarted three times in four minutes. (ev:metric:5f7226e3de53, ev:metric:9b341c8e8dc5, ev:metric:fc01f34468f3)
- **12:18:43** PodRestarting alert fired for recommendationservice. (ev:alert:8878923a1bc9)

## Mitigation

Rollback of deployment/recommendationservice was suggested; the investigation facts do not confirm that it was performed.

## Follow-ups

- Validate configured downstream service ports against service endpoints during deployment.
- Add rollout checks that pause or roll back when recommendationservice restarts or becomes unavailable.
- Alert on elevated failure rates for frontend calls to RecommendationService/ListRecommendations.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
