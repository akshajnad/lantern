# Adservice OOM after memory limit reduction

Adservice was OOMKilled after its memory limit was reduced to 64Mi; it had reached 99% of that limit. The investigation ranked adservice / oom as the root cause.

**Impact.** Adservice experienced a container OOM kill and restart. Other services also showed latency or error anomalies during the incident.

## Root cause

**adservice / oom.** The memory limit was reduced to 64Mi, after which adservice reached 99% of the limit and was OOMKilled. (ev:change:d35b74402534, ev:metric:67fbe351de01, ev:metric:3c3ecfebb1f2, ev:alert:ae17f94d3654)

## Timeline (UTC)

- **10:05:59** Adservice memory limit was reduced from 300Mi to 64Mi. (ev:change:d35b74402534)
- **10:06:02** Adservice working set reached 99% of its 64Mi memory limit. (ev:metric:67fbe351de01)
- **10:06:47** Adservice was reported OOMKilled, with one container restart in the prior four minutes. (ev:alert:ae17f94d3654, ev:metric:3c3ecfebb1f2, ev:metric:39c72803a5dd)

## Mitigation

Rollback deployment/adservice was suggested.

## Follow-ups

- Add validation or safeguards to prevent unsafe reductions to container memory limits.
- Alert on memory working set nearing the configured limit, before an OOM kill occurs.
- Review memory-limit changes during deployment to catch risky settings before rollout.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
