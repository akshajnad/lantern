# Adservice restarts after memory limit reduction

Adservice’s memory limit was reduced shortly before memory usage approached the new limit and the containers restarted repeatedly. The investigation ranked adservice / oom as the root cause.

**Impact.** Adservice experienced repeated container restarts and a PodRestarting alert. The available evidence does not quantify user impact.

## Root cause

**adservice / oom.** The memory limit was reduced to 64Mi shortly before high memory usage, repeated restarts and the PodRestarting alert. (ev:change:5cbf96cead5a, ev:metric:a4408e541b98, ev:metric:78918eebd1cb, ev:alert:baeee79e0f0c)

## Timeline (UTC)

- **14:34:30** Adservice memory limit was reduced from 300Mi to 64Mi. (ev:change:5cbf96cead5a)
- **14:34:42** Adservice working set reached 93% of its 64Mi limit. (ev:metric:a4408e541b98)
- **14:35:12** Adservice containers had restarted twice in the preceding four minutes. (ev:metric:78918eebd1cb)
- **14:35:57** PodRestarting alert fired for adservice. (ev:alert:baeee79e0f0c)

## Mitigation

Rollback deployment/adservice was suggested; completion is not confirmed.

## Follow-ups

- Review the adservice memory-limit change and establish a validated minimum limit before rollout.
- Add deployment guardrails or automated rollback for sustained near-limit memory usage and repeated restarts.
- Alert on memory-limit changes that leave workloads close to their configured limits.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
