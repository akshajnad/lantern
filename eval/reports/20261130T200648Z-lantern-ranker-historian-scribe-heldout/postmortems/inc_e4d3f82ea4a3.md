# Frontend CPU limit reduction caused elevated latency and dependency errors

The frontend CPU limit was reduced shortly before CPU throttling, elevated request latency, and errors calling dependencies were observed. The investigation ranked frontend CPU throttling as the root cause.

**Impact.** Frontend requests experienced elevated latency and failed ad-service calls; the frontend's ad-service error rate reached 80%.

## Root cause

**frontend / cpu_throttle.** The frontend CPU limit was reduced to 15m shortly before elevated CPU throttling, frontend latency, and slow calls to multiple dependencies. (ev:change:cafc000965a4, ev:metric:27d1e641dd9c, ev:metric:748d8ee05518, ev:metric:f042426aa483, ev:metric:0070b2636934, ev:metric:e85a6f6578d7)

## Timeline (UTC)

- **10:58:05** Frontend CPU limit changed from 200m to 15m. (ev:change:cafc000965a4)
- **10:58:35** Frontend began logging failed ad retrievals with deadline exceeded errors. (ev:log:8efad0536b5f)
- **10:58:42** Traces recorded 118 frontend calls to adservice failing with context deadline exceeded. (ev:trace:d7841c9576bf, ev:trace:26a7d02c0b68)
- **10:58:58** Frontend server latency and calls to multiple dependencies rose above baseline. (ev:metric:748d8ee05518, ev:metric:0070b2636934, ev:metric:e85a6f6578d7)
- **10:59:13** Frontend CPU throttling reached 47% of periods and ad-service calls failed at an 80% rate. (ev:metric:27d1e641dd9c, ev:metric:f042426aa483)
- **11:00:28** DependencyErrorRateHigh alert fired for frontend calls to AdService/GetAds. (ev:alert:4b12d78e4f75)

## Mitigation

Rollback deployment/frontend was suggested; the available investigation facts do not confirm that it was applied.

## Follow-ups

- Add safeguards and review for frontend CPU-limit reductions that could cause throttling.
- Alert on frontend CPU throttling and latency increases before dependency error rates become high.
- Validate frontend performance and dependency-call latency after deployment or resource-limit changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
