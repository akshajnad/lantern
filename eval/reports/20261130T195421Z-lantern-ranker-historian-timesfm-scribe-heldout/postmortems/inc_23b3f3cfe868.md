# Frontend latency and CPU throttling

Frontend latency rose across multiple dependencies after its CPU limit was reduced to 15m, and frontend CPU throttling was observed. The investigation ranked frontend CPU throttling as the root cause.

**Impact.** Frontend requests experienced elevated latency, with errors including deadline timeouts when calling adservice.

## Root cause

**frontend / cpu_throttle.** The frontend CPU limit fell to 15m shortly before throttling and widespread frontend latency across multiple dependencies. (ev:change:70c6d163e869, ev:metric:57528331ff6d, ev:metric:10de3e5ab9d2, ev:metric:f19bcc0c90e6, ev:metric:49b78e997fd4)

## Timeline (UTC)

- **13:53:33** Frontend CPU limit was reduced from 200m to 15m. (ev:change:70c6d163e869)
- **13:53:48** Frontend client latency to checkoutservice rose above its forecast; new frontend errors reported adservice deadline timeouts. (ev:metric:2570fa17e5ec, ev:log:481ab79bd33f)
- **13:53:57** Frontend traces showed deadline-exceeded errors calling adservice. (ev:trace:b786c916beb6, ev:trace:b7506ee00a96)
- **13:54:03** Frontend was CPU-throttled in 50% of periods, compared with a 0% baseline. (ev:metric:57528331ff6d, ev:metric:2b440a3f81f8)
- **13:54:18** Frontend server latency reached 862ms p95, and latency was above forecast across multiple dependencies. (ev:metric:10de3e5ab9d2, ev:metric:f19bcc0c90e6, ev:metric:49b78e997fd4)
- **13:56:18** ContainerCPUThrottled alert fired for frontend. (ev:alert:941330595f02)

## Mitigation

Rollback of deployment/frontend was suggested; the investigation facts do not confirm it was performed.

## Follow-ups

- Add safeguards or review requirements for frontend CPU-limit reductions.
- Alert on frontend CPU throttling alongside latency degradation across dependencies.
- Add a deployment rollback procedure triggered by frontend throttling and elevated latency.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
