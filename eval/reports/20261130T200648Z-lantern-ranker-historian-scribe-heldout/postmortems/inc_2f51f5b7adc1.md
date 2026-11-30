# Checkoutservice currency conversion failures

Checkoutservice currency conversion calls began failing with connection errors, and order placement errors followed. The leading hypothesis is checkoutservice config drift after its currency service address changed; earlier errors preceded that change.

**Impact.** Checkout requests failed, with checkoutservice calls to CurrencyService/Convert failing 100%.

## Root cause

**checkoutservice / config_drift.** The currency service address was changed without an image change, followed by connection errors and failed currency conversions. The earlier 12:18 errors preceded this edit and are not explained by it. (ev:change:2533266b3207, ev:trace:37f55eb7f992, ev:metric:17716413ab8d, ev:trace:be09172894e0)

## Timeline (UTC)

- **12:18:00** Checkoutservice server errors peaked at 100%; calls to PaymentService failed 14%. These metrics predate the currency address change. (ev:metric:06a239afb296, ev:metric:ae52a2bbafc5)
- **12:19:15** Checkoutservice currency service address changed from currencyservice:7000 to currencyservice:7001. (ev:change:2533266b3207)
- **12:19:27** Checkoutservice traces showed connection errors calling currencyservice. (ev:trace:37f55eb7f992, ev:trace:b7421ffab336)
- **12:20:15** Checkoutservice calls to CurrencyService/Convert were failing 100%. (ev:metric:17716413ab8d)
- **12:21:30** Service error rate and CurrencyService/Convert dependency alerts fired for checkoutservice. (ev:alert:580796265209, ev:alert:14cba5618808)

## Mitigation

Suggested mitigation: rollback deployment/checkoutservice.

## Follow-ups

- Validate currency service address and port against the service endpoint before applying checkoutservice configuration changes.
- Alert on unexpected checkoutservice dependency address changes.
- Add a post-change check for CurrencyService/Convert connection errors and conversion failures.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
