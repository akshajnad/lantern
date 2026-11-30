# Frontend traffic drop following edge TLS secret update

Frontend traffic and downstream request rates fell sharply, with elevated latency also observed. The leading hypothesis is frontend-edge / tls_expired; certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic dropped to 2.22 rps versus a 5.58 rps baseline. Frontend and downstream services showed below-forecast request rates, and latency anomalies were observed.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret changed near the broad frontend and downstream traffic collapse. Certificate invalidity was not directly confirmed. (ev:change:6d501969353c, ev:metric:f4a5815a96cf, ev:metric:a3f4b543f057, ev:metric:27f59017bda8)

## Timeline (UTC)

- **15:38:06** Frontend traffic was 2.22 rps versus a 5.58 rps baseline. (ev:metric:f4a5815a96cf, ev:metric:a3f4b543f057)
- **15:38:46** The boutique/edge-tls secret was updated. (ev:change:6d501969353c)
- **15:39:38** Frontend, currencyservice, productcatalogservice, and recommendationservice request rates were below forecast. (ev:metric:a3f4b543f057, ev:metric:2572e06f18c5, ev:metric:27f59017bda8, ev:metric:aab8cda370ea)
- **15:41:38** FrontendTrafficDrop alert fired. (ev:alert:777ce2f1c259)

## Mitigation

Rotate secret/edge-tls (suggested; completion not established).

## Follow-ups

- Validate certificate expiry and validity as part of edge TLS secret updates.
- Add monitoring for edge certificate validity and alert before expiry.
- Correlate edge TLS changes with frontend traffic and downstream request-rate drops.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
