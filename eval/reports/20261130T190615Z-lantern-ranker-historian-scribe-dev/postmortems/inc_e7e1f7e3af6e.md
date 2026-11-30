# Frontend traffic drop following edge TLS secret change

Frontend traffic fell sharply after the edge TLS secret changed, and a FrontendTrafficDrop alert fired. The leading hypothesis is an expired or invalid edge certificate; certificate validity was not directly observed.

**Impact.** Frontend traffic dropped to 0.22 rps from a 5.51 rps baseline. Checkout request and service p95 latency rose to 167 ms from a 24 ms baseline.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret changed immediately before frontend traffic collapsed, making an invalid certificate the leading hypothesis. Certificate validity was not directly observed. (ev:change:5d92d9a59d03, ev:metric:42a7dc67fac0, ev:metric:60ae5379f1cf, ev:alert:5b4e85ae77dd)

## Timeline (UTC)

- **07:39:48** The boutique/edge-tls secret was updated. (ev:change:5d92d9a59d03)
- **07:39:53** Frontend traffic dropped to 0.22 rps from a 5.51 rps baseline. (ev:metric:42a7dc67fac0, ev:metric:60ae5379f1cf)
- **07:40:33** Checkout request and checkoutservice p95 latency reached 167 ms, up from a 24 ms baseline. (ev:metric:b893484a8548, ev:metric:3e0d315d9d02)
- **07:43:18** FrontendTrafficDrop alert fired. (ev:alert:5b4e85ae77dd)

## Mitigation

Suggested mitigation: rotate_cert secret/edge-tls. Completion was not reported.

## Follow-ups

- Validate certificate expiry and chain before applying edge TLS secret updates.
- Alert on certificate validity and handshake failures at the edge.
- Add a post-update check that confirms frontend traffic remains healthy after TLS secret changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
