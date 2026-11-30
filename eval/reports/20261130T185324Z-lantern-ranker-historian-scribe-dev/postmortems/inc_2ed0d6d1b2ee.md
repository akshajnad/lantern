# Recommendationservice rollout caused recommendation failures

After recommendationservice v0.10.8 changed its product catalog address from port 3550 to 3551, frontend recommendation calls began failing. Recommendationservice then showed restarts and unavailable replicas, consistent with a bad rollout.

**Impact.** Frontend calls to RecommendationService/ListRecommendations failed 100%; users encountered errors when requesting product recommendations.

## Root cause

**recommendationservice / bad_rollout.** The rollout changed the product catalog port and was followed by recommendationservice restarts, unavailable replicas, and failed frontend calls. (ev:change:cd3f853ec106, ev:metric:fc01f34468f3, ev:metric:9b341c8e8dc5, ev:metric:5f7226e3de53)

## Timeline (UTC)

- **12:16:26** Productcatalogservice image updated to v0.10.8. (ev:change:b321a5d2e9fb)
- **12:17:23** Recommendationservice deployed as v0.10.8, changing its product catalog address from port 3550 to 3551. (ev:change:cd3f853ec106)
- **12:17:40** Frontend traces and logs showed errors calling recommendationservice. (ev:trace:e0243239d6b6, ev:trace:f15de1acf55d, ev:log:94b4e25948f3)
- **12:18:13** Frontend recommendation calls were failing 100%; recommendationservice was below desired replicas and had restarted three times in four minutes. (ev:metric:5f7226e3de53, ev:metric:9b341c8e8dc5, ev:metric:fc01f34468f3)
- **12:18:43** PodRestarting alert fired for recommendationservice. (ev:alert:8878923a1bc9)

## Mitigation

Rollback deployment/recommendationservice was suggested; completion is not confirmed.

## Follow-ups

- Validate dependency addresses and ports during rollout before promoting a recommendationservice deployment.
- Use staged rollout checks that halt promotion when recommendation calls fail or replicas become unavailable.
- Alert on recommendation-call failures and recommendationservice restarts or unavailable replicas.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
