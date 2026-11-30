# Frontend traffic drop associated with edge TLS secret update

Frontend traffic fell sharply, followed by latency anomalies and reduced request rates across several services. The leading hypothesis is an expired edge TLS certificate; certificate invalidity is not confirmed.

**Impact.** Frontend traffic was 1.58 rps versus a 5.38 rps baseline. Metrics also showed elevated latency and reduced request rates in dependent services.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret update and sharp frontend traffic drop suggest a certificate problem. The drop began before the update, and certificate invalidity is not confirmed. (ev:change:1027360acf48, ev:metric:46183261c1ec, ev:metric:20d48fef6970, ev:alert:30ac22fbd870)

## Timeline (UTC)

- **13:44:20** Frontend traffic measured 1.58 rps versus a 5.38 rps baseline. (ev:metric:46183261c1ec, ev:metric:20d48fef6970)
- **13:44:30** Checkoutservice client latency to cartservice rose above forecast. (ev:metric:49481abdacc0)
- **13:44:45** Recommendationservice client latency rose above forecast. (ev:metric:a62ea62f6eda)
- **13:45:10** The boutique edge TLS secret was updated; this was after the first observed traffic drop. (ev:change:1027360acf48, ev:metric:46183261c1ec)
- **13:46:00** Currencyservice request rate and frontend CPU usage fell below forecast; frontend client latency to currencyservice remained elevated. (ev:metric:af34c0a8690e, ev:metric:6a191a7b2a36, ev:metric:9d50ae36449e)
- **13:48:00** FrontendTrafficDrop alert fired. (ev:alert:30ac22fbd870)

## Mitigation

Rotate the edge-tls certificate as suggested; the investigation does not establish that this mitigation was applied.

## Follow-ups

- Alert on edge certificate expiry and validate certificate validity after secret updates.
- Add monitoring for TLS handshake failures at the frontend edge.
- Correlate edge TLS secret changes with frontend traffic and alert on abrupt drops.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
