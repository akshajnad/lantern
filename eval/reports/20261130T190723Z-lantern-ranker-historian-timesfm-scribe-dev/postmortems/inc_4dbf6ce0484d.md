# Adservice OOM after memory limit reduction

Adservice’s memory limit was reduced shortly before its container was OOMKilled and restarted repeatedly. Payment and checkout errors were already present earlier and are not explained by the evidence for this incident’s ranked root cause.

**Impact.** Adservice experienced an OOM kill and three container restarts in the preceding four minutes. Payment and checkout errors were also observed; their cause is not established by the ranked root-cause evidence.

## Root cause

**adservice / oom.** The memory limit was reduced to 48Mi shortly before adservice was OOMKilled and restarted, although payment errors began earlier and are not explained by this evidence. (ev:change:88c58b8e2b5c, ev:metric:ca411744b67a, ev:metric:ab060449ceb5, ev:alert:c9887d37fc9f)

## Timeline (UTC)

- **19:57:45** Checkout-to-payment and frontend-to-checkout calls began showing elevated error ratios; payment and checkout server errors also rose. (ev:metric:bedc458e2847, ev:metric:d702f231ef72, ev:metric:9fd06ae80313, ev:metric:4c22bc8eedca)
- **20:00:14** Adservice memory limit was reduced from 300Mi to 48Mi. (ev:change:88c58b8e2b5c)
- **20:00:45** Adservice was OOMKilled, with three container restarts reported in the preceding four minutes; a ContainerOOMKilled alert fired. (ev:metric:ca411744b67a, ev:metric:ab060449ceb5, ev:alert:c9887d37fc9f)
- **20:01:00** A PodRestarting alert fired for adservice. (ev:alert:ad8852a9ad34)

## Mitigation

Rollback deployment/adservice is suggested; the available facts do not confirm it was applied.

## Follow-ups

- Add validation or safeguards to prevent deploying adservice with an unsafe memory limit.
- Alert on abrupt memory-limit reductions and correlate them with OOM kills and restart spikes.
- Investigate the earlier payment and checkout errors separately; their cause is not established here.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
