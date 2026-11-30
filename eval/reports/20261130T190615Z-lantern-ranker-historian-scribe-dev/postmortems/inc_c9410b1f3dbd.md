# Checkout failures caused by catalog address configuration drift

Checkout requests began failing after checkoutservice's product catalog address changed from port 3550 to 3551. The investigation ranked checkoutservice config drift as the root cause; the catalog dependency and checkout operations subsequently reported 100% failures.

**Impact.** Frontend PlaceOrder calls and checkoutservice GetProduct calls failed at 100%; frontend server errors peaked at 6%.

## Root cause

**checkoutservice / config_drift.** checkoutservice's catalog address changed from port 3550 to 3551 shortly before catalog connection errors and a 100% GetProduct failure rate. (ev:change:e376cb85b996, ev:trace:223ef1f8dce0, ev:metric:b9a36de6979b)

## Timeline (UTC)

- **04:59:04** checkoutservice's product catalog address changed from productcatalogservice:3550 to productcatalogservice:3551. (ev:change:e376cb85b996)
- **04:59:09** Traces showed checkoutservice failing to connect to productcatalogservice while preparing orders. (ev:trace:223ef1f8dce0, ev:trace:b0ca0c08671c)
- **04:59:48** Frontend PlaceOrder calls to checkoutservice were failing at 100%. (ev:metric:7d06e140b4c5)
- **05:00:03** checkoutservice GetProduct calls to productcatalogservice were failing at 100%, and checkoutservice server errors peaked at 100%. (ev:metric:b9a36de6979b, ev:metric:bf0dae43bd74)
- **05:01:03** The frontend PlaceOrder dependency error-rate alert fired. (ev:alert:d78efa3f193c)

## Mitigation

Rollback deployment/checkoutservice was suggested; the investigation does not establish that it was performed.

## Follow-ups

- Validate checkoutservice's catalog address against the service's configured listening port during deployment.
- Add deployment checks that detect unexpected dependency endpoint changes.
- Alert on catalog connection errors and elevated GetProduct failures to surface dependency breakage sooner.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
