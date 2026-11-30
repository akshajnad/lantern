# Recommendation calls failed after recommendationservice config drift

Frontend recommendation requests began failing after recommendationservice's product catalog address changed. The service then restarted repeatedly and fell below its desired replica count.

**Impact.** Frontend calls to RecommendationService/ListRecommendations failed at a 100% rate at 06:58:13 UTC; some ad requests also timed out.

## Root cause

**recommendationservice / config_drift.** The product catalog address port changed without a rollout shortly before recommendationservice restarted and frontend recommendation calls began failing. (ev:change:03ed291d01f9, ev:trace:118f58cabdec, ev:metric:c394fb91a671, ev:metric:67898cfeb7d7)

## Timeline (UTC)

- **06:57:04** recommendationservice's product catalog address changed from port 3550 to 3551. (ev:change:03ed291d01f9)
- **06:57:18** Frontend traces recorded connection errors calling recommendationservice. (ev:trace:118f58cabdec, ev:trace:b2e6cc44e8e6)
- **06:57:43** recommendationservice was below desired replicas and had restarted three times in the last four minutes. (ev:metric:9141bf385521, ev:metric:c394fb91a671)
- **06:58:13** PodRestarting fired and frontend recommendation call failures reached 100%. (ev:alert:681572d6a82a, ev:metric:67898cfeb7d7)

## Mitigation

Rollback deployment/recommendationservice was suggested; the available facts do not confirm it was carried out.

## Follow-ups

- Manage recommendationservice address changes through versioned deployment configuration and require a rollout when configuration changes.
- Validate configured upstream addresses and ports before applying deployment changes.
- Alert on recommendationservice replica deficits and restarts, and on elevated frontend recommendation-call failures.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
