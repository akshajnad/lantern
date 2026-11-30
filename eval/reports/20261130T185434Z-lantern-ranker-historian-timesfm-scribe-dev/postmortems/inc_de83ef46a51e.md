# Payment errors propagated through checkout

Checkout and payment errors rose, and frontend calls to checkout also began failing. The leading hypothesis is paymentservice rate limiting, but the available evidence does not confirm a quota or RESOURCE_EXHAUSTED condition.

**Impact.** Checkout-to-payment and frontend-to-checkout calls failed at 17% versus a 1% baseline; paymentservice server errors peaked at 14% versus a 1% baseline.

## Root cause

**paymentservice / rate_limit.** The ranked leading hypothesis is paymentservice rate limiting, with errors propagating through checkoutservice to frontend. This is not confirmed: there is no quota or RESOURCE_EXHAUSTED evidence. (ev:metric:d3acb7350601, ev:metric:f5a1d36c71e1, ev:metric:d4d1673ef5c6)

## Timeline (UTC)

- **12:44:45** paymentservice image changed from v0.10.7 to v0.10.8. (ev:change:d287006438ee)
- **12:52:53** paymentservice image was rolled back to v0.10.7. (ev:change:e19d13d1ce02)
- **13:02:23** Checkout-to-payment and frontend-to-checkout calls failed at 17%; paymentservice server errors peaked at 14%. (ev:metric:d3acb7350601, ev:metric:d4d1673ef5c6, ev:metric:f5a1d36c71e1)
- **13:04:08** Service error alerts fired for checkoutservice and paymentservice, alongside dependency error alerts for the payment and checkout calls. (ev:alert:f65928fbfe6b, ev:alert:53278a8f074c, ev:alert:6b68f88b7579, ev:alert:0187c9f7a674)

## Mitigation

Raising the paymentservice quota was suggested; the available facts do not establish that it was applied.

## Follow-ups

- Instrument and alert on paymentservice quota exhaustion and RESOURCE_EXHAUSTED responses.
- Review paymentservice capacity and quota thresholds against request-rate surges.
- Add a checkout-to-payment dependency dashboard and alert on rising dependency error rates.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
