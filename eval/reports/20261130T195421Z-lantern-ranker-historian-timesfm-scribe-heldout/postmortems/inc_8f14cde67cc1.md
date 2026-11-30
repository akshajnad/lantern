# Frontend CPU throttling caused elevated latency and downstream timeouts

A frontend CPU limit reduction preceded increased CPU throttling and frontend latency, followed by timeouts to downstream services. The investigation ranked frontend CPU throttling as the root cause.

**Impact.** Frontend requests experienced elevated latency and failures, including 8% of calls to adservice failing.

## Root cause

**frontend / cpu_throttle.** The frontend CPU limit was reduced from 200m to 15m before CPU throttling, latency increases, and downstream call timeouts appeared. (ev:change:e896dcc44a92, ev:metric:5f0ff3c65596, ev:metric:19c254f33481, ev:trace:315922d997b0)

## Timeline (UTC)

- **18:23:16** Frontend CPU limit was reduced from 200m to 15m. (ev:change:e896dcc44a92)
- **18:23:38** Frontend logs showed ad retrieval deadlines, and traces recorded errors calling adservice. (ev:log:2b8b4d723861, ev:trace:315922d997b0, ev:trace:9be1f549bb04)
- **18:23:54** Frontend CPU throttling rose to 52% of periods, from a 5% baseline. (ev:metric:5f0ff3c65596, ev:metric:6f76db1d461f)
- **18:24:09** Frontend server latency and client latency across multiple downstream calls increased above baseline or forecast. (ev:metric:69bfaeb1d443, ev:metric:7742559b5169, ev:metric:53e6a2e4b28f, ev:metric:e0906c653a68, ev:metric:f839434c40f2, ev:metric:fc6cb7eb98c9, ev:metric:c8443971a4f4, ev:metric:19c254f33481)
- **18:25:39** Frontend calls to AdService/GetAds were failing at 8%, against a 0% baseline. (ev:metric:2687c17e71d9)
- **18:25:54** ContainerCPUThrottled alert fired on frontend. (ev:alert:a7454a3a0194)
- **18:26:09** ServiceLatencyP95High alert fired on frontend. (ev:alert:d1c7658a17df)

## Mitigation

Rollback deployment/frontend was suggested; the provided investigation does not report its status as completed.

## Follow-ups

- Require resource-limit changes to be reviewed and validated against frontend workload needs before deployment.
- Alert on significant CPU throttling and frontend latency increases, with linked downstream timeout signals.
- Add post-deployment checks for CPU throttling and latency regressions after frontend resource changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
