# Adservice restarts after memory limit reduction

Adservice began restarting after its memory limit was reduced from 300Mi to 64Mi. The investigation ranked the reduced limit and resulting memory pressure as the root cause.

**Impact.** Adservice experienced repeated container restarts, triggering a PodRestarting alert. The provided evidence does not quantify downstream impact.

## Root cause

**adservice / oom.** The memory limit was reduced from 300Mi to 64Mi shortly before adservice approached the new limit and began restarting. (ev:change:5cbf96cead5a, ev:metric:a4408e541b98, ev:metric:78918eebd1cb, ev:alert:baeee79e0f0c)

## Timeline (UTC)

- **14:34:30** Adservice memory limit reduced from 300Mi to 64Mi. (ev:change:5cbf96cead5a)
- **14:34:42** Adservice working set reached 93% of its 64Mi limit. (ev:metric:a4408e541b98)
- **14:35:12** Adservice containers had restarted twice in the last four minutes. (ev:metric:78918eebd1cb)
- **14:35:57** PodRestarting alert fired for adservice. (ev:alert:baeee79e0f0c)

## Mitigation

Rollback the adservice deployment (suggested).

## Follow-ups

- Add safeguards or review for adservice memory-limit reductions that could leave insufficient headroom.
- Alert on memory usage approaching the configured limit before restarts occur.
- Track memory-limit changes alongside restart alerts to speed up diagnosis.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
