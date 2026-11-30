# Frontend CPU throttling caused request latency and ad lookup failures

After the frontend CPU limit was reduced from 200m to 15m, CPU throttling and frontend latency rose, while calls to adservice began timing out. The investigation ranked frontend CPU throttling as the root cause.

**Impact.** Frontend requests experienced elevated latency and some ad lookups failed with deadline exceeded errors.

## Root cause

**frontend / cpu_throttle.** The frontend CPU limit dropped from 200m to 15m before errors appeared; subsequent high CPU throttling and latency plausibly caused adservice call deadlines. (ev:change:e896dcc44a92, ev:metric:5f0ff3c65596, ev:metric:19c254f33481, ev:trace:315922d997b0)

## Timeline (UTC)

- **18:23:16** Frontend CPU limit changed from 200m to 15m. (ev:change:e896dcc44a92)
- **18:23:38** Frontend logs showed ad retrieval deadline errors, and traces showed frontend-to-adservice deadline exceeded errors. (ev:log:2b8b4d723861, ev:trace:315922d997b0)
- **18:23:54** Frontend was CPU-throttled in 52% of periods, up from a 5% baseline. (ev:metric:5f0ff3c65596)
- **18:24:09** Frontend p95 latency rose to 1193ms from a 242ms baseline. (ev:metric:19c254f33481)
- **18:25:39** Frontend calls to adservice GetAds failed at an 8% rate, up from a 0% baseline. (ev:metric:2687c17e71d9)
- **18:25:54** ContainerCPUThrottled alert fired on frontend. (ev:alert:a7454a3a0194)

## Mitigation

Rollback deployment/frontend was suggested; the available investigation facts do not confirm it was applied.

## Follow-ups

- Review frontend CPU resource limits and validate changes against workload demand before rollout.
- Alert on frontend CPU throttling and latency increases so resource regressions are detected promptly.
- Add monitoring for frontend-to-adservice deadline errors to speed up detection of downstream call impact.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
