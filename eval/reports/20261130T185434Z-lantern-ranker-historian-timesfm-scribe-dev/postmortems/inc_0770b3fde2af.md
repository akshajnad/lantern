# Recommendationservice rollout caused recommendation failures

Following the recommendationservice v0.10.8 rollout, which also changed the product catalog address from port 3550 to 3551, frontend recommendation calls began failing and recommendationservice pods restarted. The precise cause of the restarts is not confirmed.

**Impact.** Frontend requests that depended on recommendations failed, and frontend latency rose sharply.

## Root cause

**recommendationservice / bad_rollout.** The rollout changed the product catalog port alongside the image shortly before recommendation calls failed and pods restarted. The exact restart cause is not confirmed. (ev:change:c0845e5d4ea7, ev:trace:9e554122b260, ev:metric:78bcf79ac532, ev:metric:ee0ddc5c41a5, ev:metric:a30c96b3617d)

## Timeline (UTC)

- **10:32:43** Recommendationservice was deployed with image v0.10.8 and its product catalog address changed from port 3550 to 3551. (ev:change:c0845e5d4ea7)
- **10:32:56** Frontend traces recorded 86 error spans calling recommendationservice. (ev:trace:9e554122b260, ev:trace:931d29b953d3)
- **10:33:28** Frontend calls to RecommendationService/ListRecommendations were failing at 100%. (ev:metric:78bcf79ac532)
- **10:33:28** Recommendationservice had restarted three times in four minutes and was below its desired replica count. (ev:metric:ee0ddc5c41a5, ev:metric:a30c96b3617d)
- **10:33:58** The PodRestarting alert fired for recommendationservice. (ev:alert:565f1b64263c)

## Mitigation

Rollback deployment/recommendationservice was suggested; the investigation does not report that it was executed.

## Follow-ups

- Validate service-address configuration and dependency connectivity before promoting a recommendationservice rollout.
- Use staged rollout checks that halt promotion when recommendation calls fail or pods fall below desired replicas.
- Add an alert linking recommendation call failures with replica shortfall and container restarts.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
