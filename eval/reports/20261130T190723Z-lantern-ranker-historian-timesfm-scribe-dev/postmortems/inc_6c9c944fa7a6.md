# Cartservice Redis address change caused cart failures

A Redis address change in cartservice was followed by cart storage connection failures and failed cart calls. These failures propagated to checkoutservice and frontend, where elevated errors and latency triggered alerts.

**Impact.** Cart retrieval and item-add calls failed, and checkout calls failed. Frontend and checkoutservice experienced elevated errors and latency.

## Root cause

**cartservice / config_drift.** The Redis address was changed to port 6380 shortly before cart storage connection failures propagated to frontend and checkout calls. (ev:change:732fcb96ca9e, ev:log:762020a71960, ev:metric:85e077a54ae3, ev:metric:fdfb990f08f7)

## Timeline (UTC)

- **09:27:14** cartservice Redis address changed from redis-cart:6379 to redis-cart:6380. (ev:change:732fcb96ca9e)
- **09:27:52** cartservice logged Redis connection timeouts; frontend also logged errors retrieving the cart. (ev:log:762020a71960, ev:log:547f517d4b95)
- **09:28:09** Frontend PlaceOrder calls to checkoutservice failed 100%; frontend server errors peaked at 89%. (ev:metric:281307c33cd7, ev:metric:3e2a7fba7e35)
- **09:28:24** Calls to cartservice GetCart and AddItem failed 100% from checkoutservice and frontend. (ev:metric:85e077a54ae3, ev:metric:e64a6b725b5a, ev:metric:fdfb990f08f7)
- **09:29:24** Frontend service-error and PlaceOrder dependency alerts fired. (ev:alert:333874e0e433, ev:alert:0f8dce376d83)
- **09:29:39** checkoutservice service-error and GetCart dependency alerts fired; frontend cart dependency alerts also fired. (ev:alert:47b0a8f91951, ev:alert:782962336d1a, ev:alert:25a8b087f8bc, ev:alert:6156d9e26e77)

## Mitigation

Rollback of the cartservice deployment was suggested; completion is not established by the available evidence.

## Follow-ups

- Validate Redis endpoint connectivity and port configuration before deploying cartservice changes.
- Add deployment checks that detect Redis address drift from the expected endpoint.
- Alert on cartservice Redis connection timeouts and failed CartService calls to speed detection.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
