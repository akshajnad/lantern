# Recommendation service failures after rollout

A recommendationservice rollout changed both the image and product catalog service address shortly before recommendation calls began failing. The service then restarted and fell below its desired replica count; the investigation ranked a bad rollout as the root cause.

**Impact.** Frontend calls to RecommendationService/ListRecommendations failed 100%, with connection errors, refusals, and timeouts recorded for requests that needed recommendations.

## Root cause

**recommendationservice / bad_rollout.** The rollout changed the product catalog port alongside the image shortly before recommendation calls began failing and replicas restarted. (ev:change:c0845e5d4ea7, ev:trace:9e554122b260, ev:metric:78bcf79ac532, ev:metric:ee0ddc5c41a5, ev:metric:a30c96b3617d)

## Timeline (UTC)

- **10:32:43** recommendationservice v0.10.8 was deployed with a product catalog address change from port 3550 to 3551. (ev:change:c0845e5d4ea7)
- **10:32:56** Frontend traces showed errors calling recommendationservice. (ev:trace:9e554122b260, ev:trace:931d29b953d3)
- **10:32:58** recommendationservice CPU throttling rose to 32% of periods from a 7% baseline. (ev:metric:80509783f43f, ev:metric:f221c06b9d22)
- **10:33:28** Frontend recommendation calls were failing 100%; recommendationservice was below desired replicas and had restarted three times in four minutes. (ev:metric:78bcf79ac532, ev:metric:a30c96b3617d, ev:metric:ee0ddc5c41a5)
- **10:33:58** The PodRestarting alert fired for recommendationservice. (ev:alert:565f1b64263c)

## Mitigation

Rollback of deployment/recommendationservice was suggested; the investigation does not record that it was executed.

## Follow-ups

- Validate product catalog service addresses and ports as part of recommendationservice rollout checks.
- Use staged rollout checks that halt or roll back when recommendation calls fail or replicas become unavailable.
- Alert on recommendation call failures and repeated service restarts to speed detection.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
