# Recommendation service failures after catalog address change

A change to recommendationservice’s product catalog address was followed by container restarts and failed frontend recommendation calls. The investigation ranked recommendationservice config drift as the root cause.

**Impact.** Frontend calls to RecommendationService/ListRecommendations failed 100%; frontend latency also rose substantially.

## Root cause

**recommendationservice / config_drift.** The product catalog address was changed to a different port shortly before recommendationservice restarted and frontend recommendation calls began failing. (ev:change:03ed291d01f9, ev:metric:c394fb91a671, ev:metric:9141bf385521, ev:metric:67898cfeb7d7, ev:log:d511dd00e0f9)

## Timeline (UTC)

- **06:57:04** recommendationservice product catalog address changed from port 3550 to 3551. (ev:change:03ed291d01f9)
- **06:57:33** Frontend logs recorded recommendation failures including connection refused errors. (ev:log:d511dd00e0f9)
- **06:57:43** recommendationservice had three container restarts in four minutes and was below desired replicas. (ev:metric:c394fb91a671, ev:metric:9141bf385521)
- **06:58:13** PodRestarting alert fired and frontend calls to RecommendationService/ListRecommendations were failing 100%. (ev:alert:681572d6a82a, ev:metric:67898cfeb7d7)

## Mitigation

Rollback of deployment/recommendationservice was suggested; no completed mitigation is documented.

## Follow-ups

- Validate service address ports against the catalog service before applying recommendationservice configuration changes.
- Add deployment checks that detect recommendationservice restarts or replica deficits after configuration changes.
- Alert on elevated frontend recommendation-call failures and connection-refused errors.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
