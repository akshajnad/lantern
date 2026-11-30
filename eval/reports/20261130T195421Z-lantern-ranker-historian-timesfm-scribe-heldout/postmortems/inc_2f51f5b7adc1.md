# Checkoutservice currency conversion failures

Checkoutservice began failing currency conversions after its currency service address changed from port 7000 to 7001. The connection errors propagated to order placement and triggered service and dependency alerts.

**Impact.** Checkout requests failed during price conversion, with checkoutservice-to-currencyservice calls reporting a 100% failure rate; frontend order placement also failed.

## Root cause

**checkoutservice / config_drift.** Checkoutservice's currency service address changed from port 7000 to 7001 without a new version; connection errors and failed price conversions followed. (ev:change:2533266b3207, ev:trace:37f55eb7f992, ev:metric:17716413ab8d, ev:trace:be09172894e0)

## Timeline (UTC)

- **12:18:00** Checkoutservice calls to paymentservice began failing, and checkoutservice and paymentservice server errors were observed. (ev:metric:ae52a2bbafc5, ev:metric:06a239afb296)
- **12:19:15** Checkoutservice currency service address changed from currencyservice:7000 to currencyservice:7001. (ev:change:2533266b3207)
- **12:19:27** Traces showed connection errors from checkoutservice to currencyservice. (ev:trace:37f55eb7f992, ev:trace:b7421ffab336)
- **12:19:41** Frontend traces showed order preparation failing during price conversion. (ev:trace:be09172894e0, ev:trace:41acdbb85f03)
- **12:20:15** Checkoutservice calls to CurrencyService/Convert were failing at 100%. (ev:metric:17716413ab8d)
- **12:21:15** Frontend dependency error and server error alerts fired. (ev:alert:5d09ab0e0050, ev:metric:ac9661e2bc01)
- **12:21:30** Checkoutservice service-error and CurrencyService dependency-error alerts fired. (ev:alert:580796265209, ev:alert:14cba5618808)

## Mitigation

Rollback deployment/checkoutservice was suggested; the facts do not confirm it was executed.

## Follow-ups

- Validate service addresses against the target service port before applying configuration changes.
- Add a deployment guard that flags configuration-only changes to critical dependency endpoints.
- Alert on checkoutservice-to-currencyservice connection failures and conversion errors.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
