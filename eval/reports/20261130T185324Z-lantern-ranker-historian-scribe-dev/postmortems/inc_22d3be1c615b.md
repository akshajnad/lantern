# Adservice OOM after memory limit reduction

Adservice’s memory limit was reduced to 64Mi shortly before its working set reached 94% of the limit. The container was OOMKilled and restarted, triggering alerts.

**Impact.** Adservice experienced OOM termination and repeated container restarts; the available evidence does not establish broader impact.

## Root cause

**adservice / oom.** The memory limit was reduced to 64Mi shortly before adservice approached the limit, was OOMKilled, and restarted. (ev:change:e308b7df3bce, ev:metric:78d5c3542058, ev:metric:b6a4e9bcb02d, ev:metric:afdd628deec2, ev:alert:b093a02467aa)

## Timeline (UTC)

- **06:25:04** Adservice memory limit was reduced from 300Mi to 64Mi. (ev:change:e308b7df3bce)
- **06:25:13** Adservice working set reached 94% of its 64Mi limit. (ev:metric:78d5c3542058)
- **06:25:43** Adservice container was OOMKilled; two restarts were reported in the last four minutes. (ev:metric:b6a4e9bcb02d, ev:metric:afdd628deec2)
- **06:25:58** ContainerOOMKilled alert fired for adservice. (ev:alert:b093a02467aa)
- **06:26:43** PodRestarting alert fired for adservice. (ev:alert:8ac234ec933f)

## Mitigation

Rollback deployment/adservice was suggested; completion is not established by the available evidence.

## Follow-ups

- Add guardrails to prevent adservice memory limits from being reduced below a validated minimum.
- Alert on memory-limit changes and high working-set-to-limit ratios before OOM termination.
- Require rollout checks that validate memory headroom and restart behavior after resource-limit changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
