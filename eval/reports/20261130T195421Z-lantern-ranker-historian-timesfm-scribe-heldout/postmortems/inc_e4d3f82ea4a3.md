# Frontend CPU limit reduction caused elevated latency

Frontend CPU limit was reduced from 200m to 15m, followed by severe frontend latency and timeouts calling AdService. Some latency anomalies preceded the limit change, but the ranked investigation identifies frontend CPU throttling as the root cause. [ev:change:cafc000965a4]

**Impact.** Frontend requests experienced severe latency, and 80% of frontend calls to AdService/GetAds failed. [ev:metric:748d8ee05518] [ev:metric:f042426aa483]

## Root cause

**frontend / cpu_throttle.** The frontend CPU limit fell from 200m to 15m, followed by elevated throttling, severe frontend latency, and AdService call timeouts; some latency anomalies preceded the limit change. (ev:change:cafc000965a4, ev:metric:27d1e641dd9c, ev:metric:15076056fc6e, ev:metric:748d8ee05518, ev:trace:d7841c9576bf)

## Timeline (UTC)

- **10:56:58** Frontend client latency to cartservice exceeded its forecast. (ev:metric:e85a6f6578d7)
- **10:58:05** Frontend CPU limit changed from 200m to 15m. (ev:change:cafc000965a4)
- **10:58:42** Frontend recorded error spans calling adservice, with context deadline exceeded. (ev:trace:d7841c9576bf, ev:trace:26a7d02c0b68)
- **10:58:58** Frontend server latency rose to 8781ms, from a 217ms baseline. (ev:metric:748d8ee05518)
- **10:59:13** 80% of frontend calls to AdService/GetAds failed. (ev:metric:f042426aa483)
- **11:00:28** DependencyErrorRateHigh alert fired for frontend calls to AdService/GetAds. (ev:alert:4b12d78e4f75)

## Mitigation

Rollback deployment/frontend was suggested; the provided investigation does not report it as completed.

## Follow-ups

- Add validation or policy checks to prevent unsafe reductions to frontend CPU limits.
- Alert on frontend CPU throttling and CPU-limit changes before broad request latency and dependency errors escalate.
- Add a deployment rollback runbook for frontend latency and throttling incidents.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
