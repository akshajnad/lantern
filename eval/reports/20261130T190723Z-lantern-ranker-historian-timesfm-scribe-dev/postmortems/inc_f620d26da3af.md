# Currencyservice OOM after memory limit reduction

Currencyservice’s memory limit was reduced from 256Mi to 24Mi shortly before the service was OOMKilled and repeatedly restarted. During the same period, elevated latency was observed for checkoutservice and paymentservice.

**Impact.** Currencyservice was OOMKilled and restarted repeatedly; elevated latency was observed for checkoutservice and paymentservice. The available evidence does not establish broader customer impact.

## Root cause

**currencyservice / oom.** The memory limit was reduced from 256Mi to 24Mi shortly before currencyservice was OOMKilled and repeatedly restarted. (ev:change:8767c64ad601, ev:metric:36bf65df7dc0, ev:metric:3da0981d3165, ev:alert:5b5aed0c8592)

## Timeline (UTC)

- **10:46:03** Currencyservice memory limit changed from 256Mi to 24Mi. (ev:change:8767c64ad601)
- **10:46:23** Currencyservice was OOMKilled, with three container restarts in the last four minutes. (ev:metric:36bf65df7dc0, ev:metric:3da0981d3165)
- **10:46:23** Checkoutservice client latency to cartservice exceeded its forecast. (ev:metric:1b6fd19cccbb)
- **10:46:38** A ContainerOOMKilled alert fired for currencyservice; elevated latency was also observed for checkoutservice to emailservice and paymentservice. (ev:alert:5b5aed0c8592, ev:metric:81558ca268bc, ev:metric:f239a677e611)
- **10:46:53** A PodRestarting alert fired for currencyservice. (ev:alert:13a1a7dbed32)

## Mitigation

Rollback of deployment/currencyservice was suggested; the available facts do not confirm it was performed.

## Follow-ups

- Add validation or policy checks to block memory-limit reductions below an approved minimum.
- Alert on abrupt memory-limit changes and correlate them with OOM kills and restart rates.
- Verify the currencyservice rollback and confirm memory limits and restart rates have recovered.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
