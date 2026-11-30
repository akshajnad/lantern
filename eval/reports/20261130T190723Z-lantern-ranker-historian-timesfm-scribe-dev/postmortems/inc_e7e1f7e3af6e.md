# Frontend traffic drop following edge TLS secret update

Frontend traffic fell sharply shortly after the edge TLS secret changed, and the FrontendTrafficDrop alert fired. The investigation ranks frontend-edge / tls_expired as the leading hypothesis; certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic dropped to 0.22 rps from a 5.51 rps baseline. Checkout latency also rose, but the investigation does not establish it as the cause of the traffic collapse.

## Root cause

**frontend-edge / tls_expired.** The edge TLS secret changed immediately before frontend traffic collapsed, making TLS expiry the leading hypothesis. Certificate invalidity is not directly confirmed. (ev:change:5d92d9a59d03, ev:metric:42a7dc67fac0, ev:metric:60ae5379f1cf, ev:alert:5b4e85ae77dd)

## Timeline (UTC)

- **07:39:48** The boutique/edge-tls secret was updated. (ev:change:5d92d9a59d03)
- **07:39:53** Frontend traffic measured 0.22 rps against a 5.51 rps baseline. (ev:metric:42a7dc67fac0, ev:metric:60ae5379f1cf)
- **07:43:18** FrontendTrafficDrop fired on frontend. (ev:alert:5b4e85ae77dd)

## Mitigation

Rotating secret/edge-tls was suggested; the facts do not confirm it was performed.

## Follow-ups

- Add automated certificate validity and expiry checks for the edge TLS secret, with alerts before expiry.
- Validate edge TLS health after secret updates and alert on failed validation.
- Correlate edge secret changes with frontend traffic-drop alerts to speed detection and triage.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
