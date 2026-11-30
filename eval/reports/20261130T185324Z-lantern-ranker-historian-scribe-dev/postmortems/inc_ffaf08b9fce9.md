# Frontend traffic drop with edge TLS as leading hypothesis

Frontend traffic fell to 0.22 rps versus a 5.56 rps baseline, and a FrontendTrafficDrop alert fired. The investigation ranked frontend-edge / tls_expired first, but the available evidence does not confirm an invalid certificate and shows the traffic drop preceded the secret update.

**Impact.** Frontend traffic was substantially below baseline. Checkout-to-payment failures and paymentservice server errors also rose to 12% from a 1% baseline.

## Root cause

**frontend-edge / tls_expired.** This is the ranked #1 hypothesis. The edge TLS secret changed near the traffic drop, but the evidence does not confirm an invalid certificate, and the drop was observed before the secret update. (ev:change:3dae4557f3ff, ev:metric:423d04189f8b, ev:metric:b73bfbe21090, ev:alert:896e650a1af7)

## Timeline (UTC)

- **16:12:16** Frontend traffic measured 0.22 rps versus a 5.56 rps baseline. (ev:metric:423d04189f8b, ev:metric:b73bfbe21090)
- **16:12:31** Checkoutservice calls to PaymentService/Charge failed at 12%, and paymentservice server errors peaked at 12%; both had a 1% baseline. (ev:metric:9925c90f02d3, ev:metric:059a2f7ea4b7)
- **16:12:35** The boutique/edge-tls secret was updated, after the observed frontend traffic drop. (ev:change:3dae4557f3ff, ev:metric:423d04189f8b, ev:metric:b73bfbe21090)
- **16:15:46** FrontendTrafficDrop fired on frontend. (ev:alert:896e650a1af7)

## Mitigation

Suggested mitigation: rotate_cert secret/edge-tls. The investigation records this as suggested, not confirmed as applied.

## Follow-ups

- Add automated certificate validity and expiry checks for the edge TLS secret.
- Alert on frontend traffic drops and include edge TLS health signals in the alert.
- Verify that TLS secret updates are validated before rollout and that rollback is available.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
