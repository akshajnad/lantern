# Frontend traffic drop following edge TLS secret update

Frontend traffic fell to 0.91 rps against a 5.44 rps baseline after the edge TLS secret was updated. The leading hypothesis is an edge TLS issue; certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic dropped below baseline, while checkout and payment request latency increased.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret changed shortly before frontend traffic dropped, making an edge TLS issue the leading hypothesis. Certificate invalidity was not directly confirmed. (ev:change:f207dcacd350, ev:metric:68b113b927ca, ev:metric:1215ce960c27, ev:alert:e5cc5b9b3a9e)

## Timeline (UTC)

- **19:20:36** The boutique/edge-tls secret was updated. (ev:change:f207dcacd350)
- **19:21:01** Frontend traffic measured 0.91 rps against a 5.44 rps baseline. (ev:metric:68b113b927ca, ev:metric:1215ce960c27)
- **19:21:18** Checkout-to-payment Charge p95 latency rose to 205 ms from a 23 ms baseline. (ev:metric:f07f228bdc60)
- **19:21:18** Frontend-to-checkout PlaceOrder p95 and checkoutservice p95 latency rose to 375 ms from an 85 ms baseline. (ev:metric:4661d30411b8, ev:metric:b5a0d253d71d)
- **19:24:33** FrontendTrafficDrop alert fired. (ev:alert:e5cc5b9b3a9e)

## Mitigation

Rotate the edge-tls secret; this mitigation was suggested.

## Follow-ups

- Validate certificate expiry and validity before applying edge TLS secret updates.
- Add automated certificate-expiry and TLS-handshake checks after secret rotation.
- Alert on frontend traffic drops and correlate them with recent edge TLS changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
