# Frontend traffic drop associated with edge TLS secret update

Frontend traffic dropped shortly after the edge TLS secret was updated, and the FrontendTrafficDrop alert fired. The investigation ranked frontend-edge / tls_expired as the leading hypothesis, though certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic fell to 2.60 rps from a 5.42 rps baseline.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret changed immediately before frontend traffic dropped. Certificate invalidity was not directly confirmed. (ev:change:21b5d424ee8b, ev:metric:fdc85886454d, ev:metric:360428f35e28, ev:alert:bffdd5fa7f64)

## Timeline (UTC)

- **11:25:06** emailservice image changed from v0.10.7 to v0.10.8. (ev:change:e9cbc02a14cb)
- **11:31:38** emailservice image reverted from v0.10.8 to v0.10.7. (ev:change:63dfde019ecf)
- **11:37:42** A CoreDNS config change added a Redis DNS override. (ev:change:9a84352c3586)
- **11:42:53** The Redis DNS override was removed from the CoreDNS config. (ev:change:0314107b9208)
- **11:47:14** The boutique/edge-tls secret was updated. (ev:change:21b5d424ee8b)
- **11:47:20** Frontend traffic measured 2.60 rps versus a 5.42 rps baseline. (ev:metric:fdc85886454d, ev:metric:360428f35e28)
- **11:51:02** FrontendTrafficDrop alert fired. (ev:alert:bffdd5fa7f64)

## Mitigation

Certificate rotation for secret edge-tls was suggested; completion was not confirmed.

## Follow-ups

- Alert on edge TLS certificates approaching or reaching expiration.
- Validate certificate validity and chain before applying edge TLS secret updates.
- Add post-update checks for frontend traffic and TLS handshake failures.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
