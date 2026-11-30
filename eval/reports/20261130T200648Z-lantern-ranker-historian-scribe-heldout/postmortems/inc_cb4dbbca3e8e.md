# Checkout rollout caused product lookup failures

After the checkoutservice rollout changed the product catalog address from port 3550 to 3551, checkout-to-catalog connection errors began. Checkout order placement and catalog product lookup calls reached a 100% failure rate in the reported metrics.

**Impact.** Checkoutservice calls to ProductCatalogService/GetProduct and frontend calls to CheckoutService/PlaceOrder failed at 100% against a 0% baseline.

## Root cause

**checkoutservice / bad_rollout.** The checkout rollout changed the catalog address from port 3550 to 3551 just before connection errors began, causing product lookups and upstream checkout calls to fail. (ev:change:146812ec1d3d, ev:trace:8039d642a3ef, ev:metric:7636331b960b, ev:metric:b8395457735d)

## Timeline (UTC)

- **14:21:21** checkoutservice v0.10.8 deployed, changing PRODUCT_CATALOG_SERVICE_ADDR from productcatalogservice:3550 to productcatalogservice:3551. (ev:change:146812ec1d3d)
- **14:21:24** Traces showed checkoutservice product catalog calls failing with connection errors, with frontend checkout requests reporting failed product lookups. (ev:trace:8039d642a3ef, ev:trace:f7eb74260385)
- **14:21:44** Frontend logs began reporting failed order completion due to product lookup errors. (ev:log:168d97d4666c)
- **14:22:25** Metrics showed 100% failure rates for checkoutservice product lookups and frontend order placement, and checkoutservice server errors peaked at 100%. (ev:metric:7636331b960b, ev:metric:b8395457735d, ev:metric:6c18496d67b4)
- **14:23:25** Service and dependency error-rate alerts fired for checkoutservice and its upstream calls. (ev:alert:214ac18e3b42, ev:alert:3fdb6e308d31, ev:alert:537f0fb87704)

## Mitigation

Rollback of deployment/checkoutservice was suggested; the investigation facts do not confirm it was performed.

## Follow-ups

- Add deployment validation that verifies configured dependency addresses are reachable before rollout completion.
- Add a canary check for checkoutservice product lookups and frontend order placement, with automatic rollback on failures.
- Alert on checkout-to-catalog connection errors and elevated dependency failure rates earlier in the rollout.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
