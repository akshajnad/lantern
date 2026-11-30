# currencyservice OOM after memory limit reduction

currencyservice experienced OOM kills and repeated container restarts after its memory limit was reduced from 256Mi to 24Mi. The investigation ranked this cause first; alerts fired for OOM kills and pod restarts.

**Impact.** currencyservice had an OOM-killed container and restarted three times in four minutes; the provided evidence does not establish broader customer impact.

## Root cause

**currencyservice / oom.** The memory limit was reduced from 256Mi to 24Mi shortly before currencyservice was OOMKilled and restarted. (ev:change:8767c64ad601, ev:metric:36bf65df7dc0, ev:metric:3da0981d3165, ev:alert:5b5aed0c8592)

## Timeline (UTC)

- **10:46:03** currencyservice memory limit changed from 256Mi to 24Mi. (ev:change:8767c64ad601)
- **10:46:23** A currencyservice container was reported OOMKilled, and the service was reported to have restarted three times in the last four minutes. (ev:metric:36bf65df7dc0, ev:metric:3da0981d3165)
- **10:46:38** ContainerOOMKilled alert fired for currencyservice. (ev:alert:5b5aed0c8592)
- **10:46:53** PodRestarting alert fired for currencyservice. (ev:alert:13a1a7dbed32)

## Mitigation

Rollback deployment/currencyservice was suggested; the provided facts do not confirm whether it was applied.

## Follow-ups

- Add validation to prevent currencyservice memory limits from being reduced below a safe minimum.
- Alert on unexpected memory-limit changes and correlate them with OOM and restart signals.
- Review deployment rollback procedures to ensure suggested mitigations can be applied and verified promptly.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
