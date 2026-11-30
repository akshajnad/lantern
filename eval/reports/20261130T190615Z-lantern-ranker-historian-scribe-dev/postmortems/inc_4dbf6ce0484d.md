# adservice OOMs after memory limit reduction

adservice was OOMKilled and restarted after its memory limit was reduced from 300Mi to 48Mi. Checkout and payment errors were also observed, but the investigation did not establish a causal link between those errors and the adservice OOM.

**Impact.** adservice experienced three container restarts within four minutes. Elevated checkout and payment errors were observed.

## Root cause

**adservice / oom.** The memory limit was reduced to 48Mi shortly before adservice was OOMKilled and restarted. (ev:change:88c58b8e2b5c, ev:metric:ca411744b67a, ev:metric:ab060449ceb5, ev:alert:c9887d37fc9f)

## Timeline (UTC)

- **19:57:45** Checkout-to-payment calls failed at 25%, frontend-to-checkout calls failed at 20%, and server errors peaked at 25% for checkoutservice and 17% for paymentservice. (ev:metric:bedc458e2847, ev:metric:d702f231ef72, ev:metric:9fd06ae80313, ev:metric:4c22bc8eedca)
- **20:00:14** adservice memory limit was reduced from 300Mi to 48Mi. (ev:change:88c58b8e2b5c)
- **20:00:45** adservice fired a ContainerOOMKilled alert; a pod was OOMKilled and containers had restarted three times in the last four minutes. (ev:alert:c9887d37fc9f, ev:metric:ca411744b67a, ev:metric:ab060449ceb5)
- **20:01:00** adservice fired a PodRestarting alert. (ev:alert:ad8852a9ad34)

## Mitigation

Rollback deployment/adservice (suggested).

## Follow-ups

- Add validation or guardrails to prevent unsafe reductions in container memory limits.
- Alert on memory-limit changes and correlate them with OOMKilled events and restart increases.
- Document and verify the adservice rollback procedure.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
