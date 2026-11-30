# Frontend traffic drop following edge TLS secret update

Frontend traffic fell to 2.71 rps from a 5.53 rps baseline, and FrontendTrafficDrop fired. The leading hypothesis is frontend-edge / tls_expired, but certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic was below baseline. Checkoutservice calls to PaymentService/Charge failed at 12% versus a 2% baseline, and paymentservice server errors peaked at 12% versus a 2% baseline.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret update coincided with the frontend traffic drop. Certificate invalidity was not directly confirmed. (ev:change:49787d0f57b6, ev:metric:619fb13257e2, ev:metric:ac36a066c720, ev:alert:701ebcc9f105)

## Timeline (UTC)

- **05:40:45** Adservice image and LOG_LEVEL changed during deployment. (ev:change:6b0d90fc9f6a)
- **05:42:33** The boutique/edge-tls secret was updated; frontend traffic measured 2.71 rps versus a 5.53 rps baseline. (ev:change:49787d0f57b6, ev:metric:619fb13257e2, ev:metric:ac36a066c720)
- **05:42:35** Checkoutservice calls to PaymentService/Charge failed at 12% versus a 2% baseline; paymentservice server errors peaked at 12% versus a 2% baseline. (ev:metric:64106210db09, ev:metric:9eba65454aa3)
- **05:45:50** FrontendTrafficDrop fired. (ev:alert:701ebcc9f105)

## Mitigation

Certificate rotation for secret edge-tls was suggested; completion is not confirmed.

## Follow-ups

- Validate edge certificates and alert on invalid or expiring certificates.
- Add monitoring that correlates edge TLS health with frontend traffic drops.
- Record certificate validation results during edge-tls secret updates.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
