# Checkout rollout caused shipping quote failures

A checkoutservice rollout changed the shipping service address to port 50052, and connections to that port timed out. Shipping quote failures caused checkout order requests to fail.

**Impact.** Checkout order requests failed; checkoutservice calls to ShippingService/GetQuote had a 100% error rate.

## Root cause

**checkoutservice / bad_rollout.** The checkoutservice rollout changed the shipping service port to 50052, where connection attempts timed out and shipping quotes failed. (ev:change:3bf2e1b38f36, ev:log:6e5f7265a9f1, ev:metric:b62b15166c05, ev:trace:7c46882aefa7)

## Timeline (UTC)

- **21:44:27** checkoutservice v0.10.8 was deployed and changed SHIPPING_SERVICE_ADDR from shippingservice:50051 to shippingservice:50052. (ev:change:3bf2e1b38f36)
- **21:44:36** Checkout traces showed shipping quote failures from connection errors to shippingservice. (ev:trace:7c46882aefa7, ev:trace:768493e30ed6)
- **21:44:56** Frontend logs recorded a timeout dialing shippingservice at port 50052. (ev:log:6e5f7265a9f1)
- **21:45:24** Checkoutservice calls to ShippingService/GetQuote were failing at 100%. (ev:metric:b62b15166c05)
- **21:46:24** An alert fired for frontend PlaceOrder dependency errors. (ev:alert:a751b48de2ee)
- **21:46:39** Checkoutservice service-error and ShippingService/GetQuote dependency-error alerts fired. (ev:alert:ff7c55e5f7e7, ev:alert:5969c677e23f)

## Mitigation

Rollback deployment/checkoutservice was suggested.

## Follow-ups

- Validate downstream service addresses and ports during checkoutservice rollout.
- Add a deployment smoke test that verifies a shipping quote before rollout completion.
- Alert on shipping quote connection failures and dependency error rates.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
