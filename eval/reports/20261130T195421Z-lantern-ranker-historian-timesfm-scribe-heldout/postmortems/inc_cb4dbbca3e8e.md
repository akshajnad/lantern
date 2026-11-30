# Checkout rollout caused product catalog connection failures

Checkout errors began after the checkoutservice rollout changed the product catalog destination port from 3550 to 3551. Product lookups failed with connection errors, causing order failures to propagate to frontend.

**Impact.** Checkout order requests failed, and frontend requests calling checkoutservice also failed.

## Root cause

**checkoutservice / bad_rollout.** The checkout rollout changed the product catalog destination port from 3550 to 3551, immediately preceding connection errors and failed product lookups that propagated to frontend. (ev:change:146812ec1d3d, ev:trace:8039d642a3ef, ev:metric:7636331b960b, ev:metric:b8395457735d)

## Timeline (UTC)

- **14:20:40** Checkoutservice latency and its calls to currencyservice exceeded forecast; frontend latency to checkoutservice also exceeded forecast. (ev:metric:b263fa0cf805, ev:metric:cf82b6a62ce5, ev:metric:16c5906183d5)
- **14:21:21** Checkoutservice rollout changed PRODUCT_CATALOG_SERVICE_ADDR from productcatalogservice:3550 to productcatalogservice:3551. (ev:change:146812ec1d3d)
- **14:21:24** Traces showed checkoutservice product catalog calls failing with connection errors and frontend order requests failing on product lookups. (ev:trace:8039d642a3ef, ev:trace:963d13fd5bb0)
- **14:22:25** Checkoutservice calls to ProductCatalogService/GetProduct and frontend calls to CheckoutService/PlaceOrder were failing at 100%. (ev:metric:7636331b960b, ev:metric:b8395457735d)
- **14:23:25** Service and dependency error-rate alerts fired for checkoutservice and the affected frontend dependency. (ev:alert:214ac18e3b42, ev:alert:3fdb6e308d31, ev:alert:537f0fb87704)

## Mitigation

Rollback deployment/checkoutservice was suggested; the available facts do not confirm that it was completed.

## Follow-ups

- Validate product catalog service address and port compatibility before deploying checkoutservice.
- Add rollout checks that exercise checkout product lookups and halt or roll back when connection errors occur.
- Alert on checkoutservice ProductCatalogService/GetProduct error rates and frontend PlaceOrder failures.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
