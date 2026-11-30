# Paymentservice quota exhaustion caused order failures

Paymentservice Charge requests hit a request-quota limit, and the resulting errors propagated through checkoutservice to frontend. The investigation ranked paymentservice rate limiting as the root cause.

**Impact.** Checkoutservice Charge calls to paymentservice and frontend PlaceOrder calls failed at elevated rates; paymentservice server errors also increased.

## Root cause

**paymentservice / rate_limit.** Paymentservice quota exhaustion rejected checkoutservice Charge calls, and those failures propagated to frontend. (ev:trace:e0e2f3285ffd, ev:metric:4255fea7bbc2, ev:metric:38cf117c6bad)

## Timeline (UTC)

- **16:25:48** Traces showed checkoutservice Charge calls failing because paymentservice request quota was exhausted, with errors propagating to frontend. (ev:trace:e0e2f3285ffd)
- **16:26:09** Checkoutservice calls to paymentservice and frontend calls to checkoutservice each had a 62% client error ratio. (ev:metric:4255fea7bbc2, ev:metric:fae071883100)
- **16:26:39** Paymentservice server errors peaked at 33%. (ev:metric:38cf117c6bad)
- **16:27:24** Service and dependency error-rate alerts fired for checkoutservice and the affected payment and checkout calls. (ev:alert:add24d6ddc74, ev:alert:47b395e638be, ev:alert:79a3b8754dce)

## Mitigation

Raising the paymentservice quota was suggested; the provided investigation facts do not confirm that it was applied.

## Follow-ups

- Review and size paymentservice request quotas against expected Charge traffic.
- Add early warning for paymentservice quota exhaustion and rising Charge rejection rates.
- Alert on propagated PlaceOrder failures alongside paymentservice quota errors.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
