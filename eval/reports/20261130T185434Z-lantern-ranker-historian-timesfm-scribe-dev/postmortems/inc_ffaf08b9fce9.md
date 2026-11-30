# Frontend traffic drop associated with edge TLS secret update

Frontend traffic fell sharply, reaching 0.22 rps against a 5.56 rps baseline, and triggered the FrontendTrafficDrop alert. The leading hypothesis is an expired TLS certificate following an edge TLS secret update; certificate invalidity was not directly confirmed.

**Impact.** Frontend traffic dropped substantially. Other services also showed below-forecast request rates, but the available evidence does not establish the full customer impact.

## Root cause

**frontend-edge / tls_expired.** The leading hypothesis is that an expired edge TLS certificate caused the frontend traffic drop. The secret changed near the drop, but certificate invalidity was not directly confirmed. (ev:change:3dae4557f3ff, ev:metric:423d04189f8b, ev:alert:896e650a1af7)

## Timeline (UTC)

- **16:12:16** Frontend traffic measured 0.22 rps versus a 5.56 rps baseline. (ev:metric:423d04189f8b, ev:metric:b73bfbe21090)
- **16:12:35** The boutique/edge-tls secret was updated. (ev:change:3dae4557f3ff)
- **16:15:46** The FrontendTrafficDrop alert fired. (ev:alert:896e650a1af7)

## Mitigation

Certificate rotation for secret/edge-tls was suggested; completion is not confirmed.

## Follow-ups

- Validate certificate expiry and chain before updating the edge TLS secret.
- Alert on certificate expiry and TLS handshake failures before frontend traffic drops.
- Add a post-update edge TLS health check that verifies successful client connections.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
