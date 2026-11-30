# Frontend traffic drop after edge TLS secret update

Frontend traffic fell to 0.98 rps from a 5.29 rps baseline, and FrontendTrafficDrop fired. The leading hypothesis is an invalid edge TLS certificate following an edge TLS secret update; certificate validity was not directly observed.

**Impact.** Frontend traffic was 0.98 rps versus a 5.29 rps baseline.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret changed shortly before frontend traffic dropped, suggesting an invalid certificate may have prevented users from connecting. Certificate validity was not directly observed. (ev:change:5a975de47f18, ev:metric:6bde9db82230, ev:metric:059edbb491ad, ev:alert:fa2653cda0d5)

## Timeline (UTC)

- **09:46:08** Productcatalogservice image changed from v0.10.8 to v0.10.7. (ev:change:1e68f52a9105)
- **09:52:10** CoreDNS configuration added an override for productcatalogservice. (ev:change:2bf415d33042)
- **09:57:41** The CoreDNS productcatalogservice override was removed. (ev:change:c50b5774163d)
- **10:06:11** The boutique/edge-tls secret was updated. (ev:change:5a975de47f18)
- **10:06:27** Frontend traffic measured 0.98 rps against a 5.29 rps baseline. (ev:metric:6bde9db82230, ev:metric:059edbb491ad)
- **10:09:50** FrontendTrafficDrop fired. (ev:alert:fa2653cda0d5)

## Mitigation

Suggested mitigation: rotate_cert secret/edge-tls.

## Follow-ups

- Validate certificate validity before applying edge TLS secret updates.
- Add monitoring for edge certificate expiration and validity.
- Alert on frontend traffic drops and correlate them with edge TLS secret changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
