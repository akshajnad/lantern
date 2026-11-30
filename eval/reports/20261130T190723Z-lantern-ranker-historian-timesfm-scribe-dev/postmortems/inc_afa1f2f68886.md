# Frontend traffic drop following edge TLS secret update

Frontend traffic dropped sharply after the edge TLS secret was updated. The leading hypothesis is an expired or otherwise invalid edge certificate; certificate validity was not directly observed.

**Impact.** Frontend traffic fell to 2.60 rps from a 5.42 rps baseline, followed by below-forecast frontend and service request rates. The available evidence does not quantify affected users or confirm the certificate was invalid.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret changed immediately before frontend traffic dropped sharply, consistent with an invalid certificate blocking users. Certificate validity was not directly observed. (ev:change:21b5d424ee8b, ev:metric:fdc85886454d, ev:metric:360428f35e28, ev:alert:bffdd5fa7f64)

## Timeline (UTC)

- **11:47:14** The boutique/edge-tls secret was updated. (ev:change:21b5d424ee8b)
- **11:47:20** Frontend traffic was measured at 2.60 rps versus a 5.42 rps baseline. (ev:metric:fdc85886454d, ev:metric:360428f35e28)
- **11:49:17** Frontend request rate was below forecast, at 0.178 versus 5.47. (ev:metric:360428f35e28)
- **11:51:02** The FrontendTrafficDrop alert fired. (ev:alert:bffdd5fa7f64)

## Mitigation

Rotating the edge-tls secret was suggested; the investigation does not report that it was performed.

## Follow-ups

- Validate certificate expiry and chain before applying edge TLS secret updates.
- Add post-update certificate health checks and alert on failed TLS handshakes.
- Automate rollback or recovery when an edge TLS change is followed by a frontend traffic drop.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
