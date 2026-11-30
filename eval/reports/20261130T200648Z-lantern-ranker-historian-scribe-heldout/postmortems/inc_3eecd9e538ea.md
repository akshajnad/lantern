# adservice OOMKilled after memory limit reduction

adservice was OOMKilled after its memory limit was reduced from 300Mi to 64Mi. The container reached 99% of the new limit before termination. Checkout and payment errors were traced to unsupported card types, not identified as the root cause. [ev:change:d35b74402534, ev:metric:67fbe351de01, ev:metric:3c3ecfebb1f2]

**Impact.** adservice experienced an OOM kill and restarted; the available evidence does not quantify its user impact. [ev:alert:ae17f94d3654, ev:metric:39c72803a5dd]

## Root cause

**adservice / oom.** The memory limit was cut from 300Mi to 64Mi, after which adservice reached 99% of its limit and was OOMKilled. (ev:change:d35b74402534, ev:metric:67fbe351de01, ev:metric:3c3ecfebb1f2, ev:metric:39c72803a5dd)

## Timeline (UTC)

- **09:52:32** checkoutservice was deployed with a changed payment service address; this change was later reverted. (ev:change:38fdd7cc9f13, ev:change:3140856cdaba)
- **09:57:38** emailservice was rolled back to its prior image. (ev:change:dcf4286a4d1b)
- **10:04:31** paymentservice was deployed with LOG_LEVEL=debug. (ev:change:e6d511a2e73c)
- **10:05:59** adservice memory limit was reduced from 300Mi to 64Mi. (ev:change:d35b74402534)
- **10:06:02** adservice working set reached 99% of its 64Mi limit. (ev:metric:67fbe351de01)
- **10:06:10** Traces showed payment errors explicitly rejecting unsupported visa_electron cards. (ev:trace:a1032fc734ea, ev:trace:1875a5ad4483)
- **10:06:47** ContainerOOMKilled fired for adservice; metrics recorded an OOMKilled termination and one restart in the last 4m. (ev:alert:ae17f94d3654, ev:metric:3c3ecfebb1f2, ev:metric:39c72803a5dd)

## Mitigation

Rollback deployment/adservice was suggested; no completion is recorded.

## Follow-ups

- Add safeguards or review checks for reductions to service memory limits.
- Alert on sustained memory-limit pressure before OOM termination.
- Verify adservice stability and memory usage after rollback.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
