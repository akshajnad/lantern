# Frontend traffic drop following edge TLS secret change

Frontend traffic fell sharply after the edge TLS secret changed, and the FrontendTrafficDrop alert fired at 05:45:50. The leading hypothesis is an invalid edge certificate; certificate validity was not directly observed.

**Impact.** Frontend traffic fell to 2.71 rps from a 5.53 rps baseline. Checkout calls to paymentservice also showed a 12% failure rate against a 2% baseline.

## Root cause

**frontend-edge / tls_expired.** The leading hypothesis is that an invalid certificate after the edge TLS secret change blocked users. Certificate validity was not directly observed. (ev:change:49787d0f57b6, ev:metric:619fb13257e2, ev:metric:ac36a066c720, ev:alert:701ebcc9f105)

## Timeline (UTC)

- **05:42:33** The boutique/edge-tls secret was updated; frontend traffic was measured at 2.71 rps versus a 5.53 rps baseline. (ev:change:49787d0f57b6, ev:metric:619fb13257e2, ev:metric:ac36a066c720)
- **05:42:35** Checkoutservice calls to PaymentService/Charge failed at 12%, and paymentservice server errors peaked at 12%, both versus 2% baselines. (ev:metric:64106210db09, ev:metric:9eba65454aa3)
- **05:45:50** The FrontendTrafficDrop alert fired. (ev:alert:701ebcc9f105)

## Mitigation

Certificate rotation for secret/edge-tls was suggested; completion is not confirmed.

## Follow-ups

- Validate certificate expiry and chain before applying edge TLS secret updates.
- Add monitoring and alerting for invalid or expired edge certificates.
- Add a post-update check that verifies frontend reachability and traffic after TLS secret changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
