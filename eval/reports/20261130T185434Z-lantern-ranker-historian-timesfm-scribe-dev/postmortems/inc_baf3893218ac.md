# Frontend traffic drop associated with edge TLS secret update

Frontend traffic fell sharply, followed by elevated frontend and checkout latency and a FrontendTrafficDrop alert. The leading hypothesis is frontend-edge / tls_expired; certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic dropped to 0.91 rps versus a 5.44 rps baseline. Frontend-to-checkout p95 latency reached 375 ms versus an 85 ms baseline.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret update shortly preceded the frontend traffic collapse, making TLS expiry the leading hypothesis; certificate invalidity was not directly confirmed. (ev:change:f207dcacd350, ev:metric:68b113b927ca, ev:alert:e5cc5b9b3a9e)

## Timeline (UTC)

- **19:20:36** The boutique/edge-tls secret was updated. (ev:change:f207dcacd350)
- **19:21:01** Frontend traffic was 0.91 rps versus a 5.44 rps baseline. (ev:metric:68b113b927ca, ev:metric:1215ce960c27)
- **19:21:18** Frontend-to-checkout p95 latency reached 375 ms versus an 85 ms baseline. (ev:metric:4661d30411b8)
- **19:24:33** FrontendTrafficDrop fired on frontend. (ev:alert:e5cc5b9b3a9e)

## Mitigation

Suggested mitigation: rotate the edge-tls secret. The investigation records this as suggested, not confirmed as applied.

## Follow-ups

- Validate certificate validity and chain before applying edge TLS secret updates.
- Add post-update edge TLS health checks and alert on certificate validation failures.
- Correlate edge TLS changes with frontend traffic-drop alerts to speed detection and diagnosis.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
