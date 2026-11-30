# Frontend traffic drop associated with suspected edge TLS issue

Frontend traffic fell sharply, followed by frontend errors and failures calling currencyservice. The investigation ranked frontend-edge / tls_expired as the leading hypothesis, but certificate validity was unconfirmed.

**Impact.** Frontend traffic dropped to 0.20 rps from a 5.49 rps baseline; frontend server errors reached 6%, and calls to currencyservice failed 100%. Checkout and payment errors were also observed.

## Root cause

**frontend-edge / tls_expired.** Ranked as the leading hypothesis: an invalid edge certificate could explain the frontend traffic collapse. Certificate validity was unconfirmed, and the secret update followed the observed drop. (ev:metric:5cac267e2d92, ev:metric:07957d3730b3, ev:change:39d371b7e1fa)

## Timeline (UTC)

- **23:23:49** Frontend traffic dropped to 0.20 rps versus a 5.49 rps baseline. (ev:metric:5cac267e2d92, ev:metric:07957d3730b3)
- **23:24:02** Checkoutservice calls to paymentservice failed 14%; frontend calls to checkoutservice failed 12%, and checkoutservice server errors peaked at 14%. (ev:metric:b9b9eb88d76e, ev:metric:586a98f8887f, ev:metric:f68c93a549e7)
- **23:24:19** The boutique/edge-tls secret was updated, after the observed traffic drop. (ev:change:39d371b7e1fa, ev:metric:5cac267e2d92, ev:metric:07957d3730b3)
- **23:24:39** Frontend traces showed errors calling currencyservice with context canceled. (ev:trace:6990ff592369, ev:trace:094fe2be41f5)
- **23:25:32** Frontend server errors peaked at 6% versus a 0% baseline. (ev:metric:328388db6a64)
- **23:25:47** Frontend calls to currencyservice Convert and GetSupportedCurrencies failed 100%. (ev:metric:66007fc07367, ev:metric:a35d449d9fb7)
- **23:27:17** FrontendTrafficDrop alert fired. (ev:alert:26ed068be639)

## Mitigation

Rotate the edge-tls certificate; this mitigation was suggested, not confirmed as completed.

## Follow-ups

- Add automated edge-certificate validity checks and alert before expiration or invalidity.
- Verify certificate validity and edge configuration after certificate secret updates.
- Alert on sustained frontend traffic drops and correlated currencyservice call failures.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
