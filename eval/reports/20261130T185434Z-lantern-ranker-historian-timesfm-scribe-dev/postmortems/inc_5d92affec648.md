# Frontend traffic drop following edge TLS secret update

Frontend traffic fell sharply shortly after the edge TLS secret was updated. The leading hypothesis is an edge TLS certificate issue; certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic was 0.98 rps versus a 5.29 rps baseline, and frontend request rate later fell below forecast. The investigation does not quantify customer impact.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret update shortly preceded a large frontend traffic drop, consistent with a certificate problem, though certificate invalidity is not directly confirmed. (ev:change:5a975de47f18, ev:metric:6bde9db82230, ev:metric:059edbb491ad)

## Timeline (UTC)

- **10:06:11** The boutique/edge-tls secret was updated. (ev:change:5a975de47f18)
- **10:06:27** Frontend traffic measured 0.98 rps versus a 5.29 rps baseline. (ev:metric:6bde9db82230, ev:metric:059edbb491ad)
- **10:08:05** Frontend request rate and CPU usage fell below forecast. (ev:metric:059edbb491ad, ev:metric:d2554864e4e0)
- **10:09:50** FrontendTrafficDrop alert fired. (ev:alert:fa2653cda0d5)

## Mitigation

Rotate the edge-tls secret; this was suggested, not confirmed as completed.

## Follow-ups

- Add automated certificate validity and expiry checks for the edge TLS secret.
- Alert on frontend traffic drops and correlate alerts with edge TLS secret updates.
- Document and verify a rollback or certificate-rotation procedure for edge TLS changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
