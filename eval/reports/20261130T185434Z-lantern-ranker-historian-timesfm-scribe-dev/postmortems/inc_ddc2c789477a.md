# Frontend traffic drop associated with edge TLS secret change

Frontend traffic fell sharply, with downstream request failures and reduced activity across several services. The leading hypothesis is an expired TLS certificate at frontend-edge; certificate invalidity is not confirmed, and the traffic drop was observed before the secret update.

**Impact.** Frontend traffic reached 0.20 rps versus a 5.49 rps baseline. Checkout and currency-service calls also showed elevated failures.

## Root cause

**frontend-edge / tls_expired.** This is the ranked leading hypothesis: the edge TLS secret changed during a severe frontend traffic drop. The drop preceded the secret update, and certificate invalidity is not confirmed. (ev:change:39d371b7e1fa, ev:metric:5cac267e2d92, ev:alert:26ed068be639)

## Timeline (UTC)

- **23:23:49** Frontend traffic measured 0.20 rps versus a 5.49 rps baseline. (ev:metric:5cac267e2d92, ev:metric:07957d3730b3)
- **23:24:02** Checkout calls to PaymentService and frontend calls to CheckoutService began showing failures; checkout server errors peaked at 14%. (ev:metric:b9b9eb88d76e, ev:metric:586a98f8887f, ev:metric:f68c93a549e7)
- **23:24:19** The boutique/edge-tls secret was updated, after the frontend traffic drop was observed. (ev:change:39d371b7e1fa, ev:metric:5cac267e2d92)
- **23:25:47** Frontend calls to CurrencyService methods were failing at 100%. (ev:metric:66007fc07367, ev:metric:a35d449d9fb7)
- **23:27:17** FrontendTrafficDrop alert fired. (ev:alert:26ed068be639)

## Mitigation

Certificate rotation for secret/edge-tls was suggested; completion is not documented.

## Follow-ups

- Validate edge certificate expiry and validity before TLS secret updates, and alert on impending expiry.
- Add edge TLS health checks that distinguish certificate-handshake failures from upstream request failures.
- Correlate frontend traffic-drop alerts with TLS handshake errors and relevant secret changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
