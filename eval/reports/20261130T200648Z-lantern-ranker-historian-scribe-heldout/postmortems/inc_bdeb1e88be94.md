# Checkout rollout caused cart connection failures

The checkoutservice v0.10.8 rollout changed the cart service address from port 7070 to 7071. Checkout calls to CartService then timed out, producing 100% GetCart failures and elevated errors for callers.

**Impact.** Checkout order placement failed, with frontend PlaceOrder calls failing at 100% and frontend server errors reaching 6%.

## Root cause

**checkoutservice / bad_rollout.** The checkout rollout changed the cart address to port 7071, followed by cart connection timeouts on that port and 100% GetCart call failures. (ev:change:d1f1b5a734ee, ev:trace:c2fa60fe4d9e, ev:log:1965a888c1e1, ev:metric:f8e85e4e1501)

## Timeline (UTC)

- **13:26:26** checkoutservice v0.10.8 was deployed and CART_SERVICE_ADDR changed from cartservice:7070 to cartservice:7071. (ev:change:d1f1b5a734ee)
- **13:26:39** Trace errors showed checkoutservice failing to connect to cartservice during GetCart calls. (ev:trace:c2fa60fe4d9e)
- **13:26:59** Frontend logs recorded a cart connection timeout dialing port 7071. (ev:log:1965a888c1e1)
- **13:27:17** Frontend PlaceOrder calls to checkoutservice were failing at 100%. (ev:metric:740cf68121a6)
- **13:27:32** Checkoutservice GetCart calls were failing at 100%, and checkoutservice server errors peaked at 100%. (ev:metric:f8e85e4e1501, ev:metric:65ac45c1b889)
- **13:28:32** A DependencyErrorRateHigh alert fired for frontend PlaceOrder calls. (ev:alert:386f3a42aa56)

## Mitigation

Rollback of deployment/checkoutservice was suggested; the investigation facts do not confirm that it was executed.

## Follow-ups

- Validate configured downstream service addresses and ports during deployment checks.
- Add a canary check that exercises checkout-to-cart GetCart calls before completing a rollout.
- Alert on checkoutservice-to-cartservice connection failures and error-rate increases.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
