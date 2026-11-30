# Recommendationservice bad rollout caused frontend failures

A recommendationservice rollout changed the product catalog address and image, after which the service restarted and became unavailable. Frontend recommendation calls failed completely, with elevated frontend latency and downstream ad deadlines also observed.

**Impact.** Frontend recommendation requests failed 100%; frontend latency increased, and ad requests also experienced deadline errors.

## Root cause

**recommendationservice / bad_rollout.** The rollout changed the product catalog port alongside the image, followed by recommendationservice restarts, unavailable replicas, and complete failure of frontend recommendation calls. (ev:change:0e401476da84, ev:trace:996e20d6df34, ev:metric:f3f351079303, ev:metric:a7f00bb699e4, ev:metric:12cfadb04210)

## Timeline (UTC)

- **23:51:03** Recommendationservice was deployed with an image change and product catalog address changed from port 3550 to 3551. (ev:change:0e401476da84)
- **23:51:22** Frontend traces recorded connection errors when calling recommendationservice. (ev:trace:996e20d6df34, ev:trace:e0c9e305d6f2)
- **23:52:00** Frontend recommendation calls were failing 100%; recommendationservice was below desired replicas and had restarted three times in the prior four minutes. (ev:metric:f3f351079303, ev:metric:12cfadb04210, ev:metric:a7f00bb699e4)
- **23:52:10** Frontend traces recorded deadline errors calling adservice. (ev:trace:e0c9e305d6f2, ev:trace:8c14f6190ed9)
- **23:52:30** A PodRestarting alert fired for recommendationservice. (ev:alert:b4edc8e7bacd)

## Mitigation

Rollback of deployment/recommendationservice was suggested; completion is not established by the available facts.

## Follow-ups

- Add rollout validation that checks configured downstream service addresses and ports before deployment.
- Gate recommendationservice rollouts on readiness, replica availability, and successful frontend recommendation calls.
- Automatically halt or roll back a rollout when restart and unavailable-replica signals coincide with elevated client errors.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
