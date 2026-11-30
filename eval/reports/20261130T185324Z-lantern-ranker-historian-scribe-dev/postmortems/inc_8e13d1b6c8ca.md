# Frontend traffic drop associated with edge TLS

Frontend traffic fell to 2.22 rps against a 5.58 rps baseline, triggering a FrontendTrafficDrop alert. The leading hypothesis is an expired TLS certificate at frontend-edge; certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic was below its observed baseline.

## Root cause

**frontend-edge / tls_expired.** This is the ranked #1 hypothesis. The edge TLS secret changed near the frontend traffic drop, but certificate invalidity was not directly confirmed, and the traffic metric predates the secret update. (ev:change:6d501969353c, ev:metric:f4a5815a96cf, ev:metric:a3f4b543f057, ev:alert:777ce2f1c259)

## Timeline (UTC)

- **15:38:06** Frontend traffic measured 2.22 rps versus a 5.58 rps baseline. (ev:metric:f4a5815a96cf, ev:metric:a3f4b543f057)
- **15:38:46** The boutique/edge-tls secret was updated, after the traffic drop measurement. (ev:change:6d501969353c)
- **15:41:38** FrontendTrafficDrop alert fired. (ev:alert:777ce2f1c259)

## Mitigation

Rotate the edge-tls secret; this mitigation was suggested.

## Follow-ups

- Validate certificate expiry and validity before deploying edge TLS secret changes.
- Add monitoring for certificate validity and expiry at the frontend edge.
- Correlate frontend traffic alerts with TLS handshake and certificate validation signals.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
