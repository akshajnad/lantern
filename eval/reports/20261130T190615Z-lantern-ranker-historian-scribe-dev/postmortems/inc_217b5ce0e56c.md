# Paymentservice quota exhaustion caused order failures

Paymentservice quota exhaustion rejected Charge calls, and the errors propagated through checkoutservice to frontend. The investigation found no evidence that the nearby configuration, image, or TLS changes caused the failures.

**Impact.** At 16:26:09, 62% of checkoutservice calls to PaymentService/Charge and 62% of frontend calls to CheckoutService/PlaceOrder failed; paymentservice server errors peaked at 33%.

## Root cause

**paymentservice / rate_limit.** Paymentservice quota exhaustion rejects Charge calls, propagating errors through checkoutservice to frontend. (ev:trace:0b8cae8f4982, ev:trace:e0e2f3285ffd, ev:metric:4255fea7bbc2, ev:metric:38cf117c6bad)

## Timeline (UTC)

- **16:25:48** Traces showed paymentservice request quota exhaustion rejecting Charge calls, with errors propagating through checkoutservice to frontend. (ev:trace:0b8cae8f4982, ev:trace:e0e2f3285ffd)
- **16:25:48** Frontend logs recorded new order-completion errors consistent with the propagated paymentservice quota rejection. (ev:log:de9c5ccf6128)
- **16:26:09** Checkoutservice-to-paymentservice and frontend-to-checkoutservice client error ratios both reached 62%. (ev:metric:4255fea7bbc2, ev:metric:fae071883100)
- **16:26:39** Paymentservice server errors peaked at 33%. (ev:metric:38cf117c6bad)
- **16:27:24** High error-rate alerts fired for checkoutservice and its PaymentService/Charge and frontend's CheckoutService/PlaceOrder dependencies. (ev:alert:add24d6ddc74, ev:alert:47b395e638be, ev:alert:79a3b8754dce)

## Mitigation

Raise the paymentservice quota (suggested; status: suggested).

## Follow-ups

- Review paymentservice quota sizing against Charge traffic and expected peaks.
- Alert on paymentservice quota exhaustion and rising Charge error rates before downstream order failures escalate.
- Add or verify dashboards tracing Charge failures through checkoutservice to frontend.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
