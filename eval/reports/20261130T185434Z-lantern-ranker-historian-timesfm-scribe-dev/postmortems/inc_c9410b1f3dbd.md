# Checkout failures caused by checkoutservice catalog address drift

Checkout requests began failing after checkoutservice's product catalog address changed from port 3550 to 3551 without a deployment. Catalog connection errors and 100% dependency failures followed.

**Impact.** Frontend checkout requests failed, and checkoutservice calls to ProductCatalogService/GetProduct failed at a 100% rate.

## Root cause

**checkoutservice / config_drift.** checkoutservice's catalog address changed from port 3550 to 3551 without a deployment, immediately preceding catalog connection errors and failed checkout calls. (ev:change:e376cb85b996, ev:trace:b0ca0c08671c, ev:metric:b9a36de6979b, ev:metric:7d06e140b4c5)

## Timeline (UTC)

- **04:59:04** checkoutservice's PRODUCT_CATALOG_SERVICE_ADDR changed from productcatalogservice:3550 to productcatalogservice:3551. (ev:change:e376cb85b996)
- **04:59:09** Traces showed checkoutservice connection errors when calling productcatalogservice. (ev:trace:b0ca0c08671c)
- **05:00:03** checkoutservice calls to ProductCatalogService/GetProduct were failing at 100%. (ev:metric:b9a36de6979b)
- **05:01:03** The frontend dependency error-rate alert fired for CheckoutService/PlaceOrder. (ev:alert:d78efa3f193c)
- **05:01:18** checkoutservice service-error and catalog dependency error-rate alerts fired. (ev:alert:137bebc5fe0a, ev:alert:01b861e10514)

## Mitigation

Rollback deployment/checkoutservice was suggested; the investigation facts do not report whether it was applied.

## Follow-ups

- Manage checkoutservice catalog addresses through reviewed, version-controlled configuration and prevent untracked drift.
- Validate configured dependency endpoints against service discovery before applying configuration changes.
- Alert on dependency error rates and checkout failures early enough to reduce detection delay.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
