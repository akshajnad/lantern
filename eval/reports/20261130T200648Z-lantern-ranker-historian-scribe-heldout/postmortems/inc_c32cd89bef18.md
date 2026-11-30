# Checkoutservice rollout caused shipping quote failures

A checkoutservice rollout changed the shipping service address port to 50052. Checkoutservice then logged connection timeouts while requesting shipping quotes, and order requests failed.

**Impact.** Checkoutservice PlaceOrder requests failed at a 100% rate in the observed metric, and calls from checkoutservice to ShippingService/GetQuote failed at a 100% rate.

## Root cause

**checkoutservice / bad_rollout.** The checkout rollout changed the shipping port to 50052, matching the dial timeout behind failed shipping quotes and orders. (ev:change:3bf2e1b38f36, ev:log:6e5f7265a9f1, ev:metric:b62b15166c05, ev:trace:7c46882aefa7)

## Timeline (UTC)

- **21:44:24** Frontend calls to checkoutservice PlaceOrder failed at 100%, and checkoutservice server errors peaked at 100%. (ev:metric:3aac8ff0503b, ev:metric:89e4cb6130b2)
- **21:44:27** Checkoutservice was deployed as v0.10.8 with SHIPPING_SERVICE_ADDR changed from shippingservice:50051 to shippingservice:50052. (ev:change:3bf2e1b38f36)
- **21:44:36** Traces showed checkoutservice failing to connect to shippingservice while retrieving a shipping quote. (ev:trace:7c46882aefa7, ev:trace:768493e30ed6)
- **21:44:56** Frontend logs recorded a shipping quote failure caused by a dial timeout to 10.96.42.72:50052. (ev:log:6e5f7265a9f1)
- **21:45:24** Checkoutservice calls to ShippingService/GetQuote failed at 100%. (ev:metric:b62b15166c05)
- **21:46:39** Alerts fired for checkoutservice service errors and its ShippingService/GetQuote dependency errors. (ev:alert:ff7c55e5f7e7, ev:alert:5969c677e23f)

## Mitigation

Rollback deployment/checkoutservice was suggested; the investigation does not report whether it was performed.

## Follow-ups

- Validate configured downstream service ports against the deployed service before promoting checkoutservice.
- Add rollout checks that exercise shipping quote retrieval before sending traffic to a new checkoutservice version.
- Alert on checkoutservice ShippingService/GetQuote connection failures and PlaceOrder errors during rollout.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
