# Paymentservice errors propagated to checkout and frontend

Paymentservice errors coincided with elevated failures in checkoutservice and frontend. The leading hypothesis is paymentservice rate limiting, but the investigation found no quota or RESOURCE_EXHAUSTED evidence confirming it.

**Impact.** Paymentservice server errors peaked at 14%, while checkoutservice-to-paymentservice and frontend-to-checkoutservice call failures each reached 17% against a 1% baseline.

## Root cause

**paymentservice / rate_limit.** This is the ranked #1 hypothesis: payment errors propagated through checkoutservice to frontend. No quota or RESOURCE_EXHAUSTED evidence confirms rate limiting. (ev:metric:d3acb7350601, ev:metric:f5a1d36c71e1, ev:metric:d4d1673ef5c6)

## Timeline (UTC)

- **12:44:45** Paymentservice image changed from v0.10.7 to v0.10.8. (ev:change:d287006438ee)
- **12:52:53** Paymentservice image changed back from v0.10.8 to v0.10.7. (ev:change:e19d13d1ce02)
- **13:02:23** Paymentservice server errors peaked at 14%; checkoutservice calls to PaymentService/Charge and frontend calls to CheckoutService/PlaceOrder each failed at 17%, against 1% baselines. (ev:metric:f5a1d36c71e1, ev:metric:d3acb7350601, ev:metric:d4d1673ef5c6)
- **13:04:08** Service and dependency error-rate alerts fired for paymentservice, checkoutservice, and frontend. (ev:alert:0187c9f7a674, ev:alert:f65928fbfe6b, ev:alert:53278a8f074c, ev:alert:6b68f88b7579)

## Mitigation

Raising the paymentservice quota was suggested; the investigation does not show that it was applied.

## Follow-ups

- Verify paymentservice quota limits and monitor quota exhaustion signals.
- Add or improve alerting for paymentservice error rates and downstream dependency failures.
- Document a paymentservice quota-raising response procedure for confirmed rate-limit incidents.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
