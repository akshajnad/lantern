# Recommendationservice rollout caused elevated failures

A recommendationservice rollout changed the product catalog port, followed by connection errors, restarts, unavailable replicas, and complete failure of frontend recommendation calls. The evidence ranks a bad rollout as the leading hypothesis, though it does not directly show catalog connection failures.

**Impact.** Frontend calls to RecommendationService/ListRecommendations failed 100%; recommendation-related requests showed connection errors. Frontend calls to AdService/GetAds also failed 36% at the reported measurement.

## Root cause

**recommendationservice / bad_rollout.** The rollout changed the catalog port immediately before recommendationservice restarts, unavailable replicas, and complete failure of frontend recommendation calls. The facts do not directly show catalog connection failures. (ev:change:0e401476da84, ev:metric:f3f351079303, ev:metric:a7f00bb699e4, ev:metric:12cfadb04210)

## Timeline (UTC)

- **23:51:03** The recommendationservice v0.10.8 rollout changed the catalog service address from port 3550 to 3551. (ev:change:0e401476da84)
- **23:51:22** Frontend traces reported connection errors calling recommendationservice. (ev:trace:996e20d6df34, ev:trace:e0c9e305d6f2)
- **23:52:00** Frontend recommendation calls were failing 100%; recommendationservice was below desired replicas and had restarted three times in the prior four minutes. (ev:metric:f3f351079303, ev:metric:12cfadb04210, ev:metric:a7f00bb699e4)
- **23:52:30** A PodRestarting alert fired for recommendationservice. (ev:alert:b4edc8e7bacd)

## Mitigation

Rollback of recommendationservice was suggested; the facts do not confirm that it was executed.

## Follow-ups

- Validate dependent-service addresses and ports during rollout checks before deploying recommendationservice.
- Add rollout gates that pause or roll back when recommendation call failures rise or replicas become unavailable.
- Alert on recommendationservice restart spikes and frontend recommendation-call failures.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
