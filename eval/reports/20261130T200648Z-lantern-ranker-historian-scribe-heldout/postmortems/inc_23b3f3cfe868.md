# Frontend CPU throttling caused elevated latency and downstream failures

The frontend CPU limit was reduced shortly before CPU throttling, elevated latency, and downstream call deadlines appeared. The investigation ranked frontend CPU throttling as the root cause.

**Impact.** Frontend latency rose, requests to adservice timed out, and errors were observed in checkout and payment calls.

## Root cause

**frontend / cpu_throttle.** The frontend CPU limit fell to 15m shortly before throttling, elevated latency, and downstream call deadlines appeared. (ev:change:70c6d163e869, ev:metric:57528331ff6d, ev:metric:2b440a3f81f8, ev:metric:10de3e5ab9d2, ev:trace:b786c916beb6)

## Timeline (UTC)

- **13:53:33** Frontend CPU limit was reduced from 200m to 15m. (ev:change:70c6d163e869)
- **13:53:48** New frontend errors reported ad retrieval deadlines. (ev:log:481ab79bd33f)
- **13:53:57** Frontend-to-adservice traces showed deadline exceeded errors. (ev:trace:b786c916beb6, ev:trace:b7506ee00a96)
- **13:54:03** Frontend was CPU-throttled in 50% of periods, versus a 0% baseline. (ev:metric:57528331ff6d, ev:metric:2b440a3f81f8)
- **13:54:18** Frontend p95 latency rose to 862ms from a 26ms baseline. (ev:metric:10de3e5ab9d2)
- **13:54:33** Checkout and payment server errors increased. (ev:metric:79c9362a9efb, ev:metric:0985f2693469)
- **13:56:18** The ContainerCPUThrottled alert fired on frontend. (ev:alert:941330595f02)

## Mitigation

Rollback deployment/frontend was suggested; the investigation provides no evidence that it was executed.

## Follow-ups

- Add safeguards against reducing the frontend CPU limit below an approved minimum.
- Alert on frontend CPU throttling and elevated p95 latency before downstream errors escalate.
- Add rollout checks that correlate resource-limit changes with frontend latency and dependency deadlines.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
