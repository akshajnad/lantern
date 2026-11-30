# Checkout rollout caused cart connection failures

After checkoutservice v0.10.8 changed the cart service address from port 7070 to 7071, checkout calls to cartservice timed out and GetCart failures reached 100%. The investigation ranked a checkoutservice bad rollout as the root cause.

**Impact.** Frontend PlaceOrder calls to checkoutservice failed 100%; frontend server errors peaked at 6%.

## Root cause

**checkoutservice / bad_rollout.** The checkout rollout changed the cart address from port 7070 to 7071; calls to cartservice then timed out on port 7071 and GetCart failed 100%. (ev:change:d1f1b5a734ee, ev:log:1965a888c1e1, ev:metric:f8e85e4e1501)

## Timeline (UTC)

- **13:26:26** checkoutservice v0.10.8 changed CART_SERVICE_ADDR from cartservice:7070 to cartservice:7071. (ev:change:d1f1b5a734ee)
- **13:26:39** Traces showed checkoutservice calls to cartservice failing with connection errors. (ev:trace:c2fa60fe4d9e, ev:trace:a728061dacbc)
- **13:26:59** A new frontend error log showed a TCP dial timeout to 10.96.163.47:7071 during checkout. (ev:log:1965a888c1e1)
- **13:27:32** checkoutservice calls to CartService/GetCart failed 100%. (ev:metric:f8e85e4e1501)
- **13:28:47** ServiceErrorRateHigh and DependencyErrorRateHigh alerts fired for checkoutservice and its CartService/GetCart dependency. (ev:alert:8379f1ee6360, ev:alert:b8590611261b)

## Mitigation

Rollback of deployment/checkoutservice was suggested; the facts do not confirm it was applied.

## Follow-ups

- Validate dependency addresses and ports against service configuration before rollout.
- Add a deployment guard that can halt or roll back when dependency call failures rise after a release.
- Alert on connection timeouts to dependencies and elevated GetCart failure rates.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
