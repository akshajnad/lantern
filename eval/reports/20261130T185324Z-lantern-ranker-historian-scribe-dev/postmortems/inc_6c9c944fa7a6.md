# Cart storage failures after Redis address change

Cartservice began failing to reach Redis after its configured address changed from port 6379 to 6380. The storage failures propagated to checkoutservice and frontend, causing elevated errors and latency.

**Impact.** Cart retrieval and add-to-cart requests failed, and order completion was affected. Frontend and checkoutservice error-rate alerts fired.

## Root cause

**cartservice / config_drift.** The Redis address changed from port 6379 to 6380 without a new cartservice version. Cart storage connection failures followed and propagated to checkoutservice and frontend. (ev:change:732fcb96ca9e, ev:log:762020a71960, ev:metric:85e077a54ae3, ev:log:3f400a232d39)

## Timeline (UTC)

- **09:27:14** Cartservice Redis address changed from redis-cart:6379 to redis-cart:6380. (ev:change:732fcb96ca9e)
- **09:27:52** Cartservice logged Redis connection timeouts while attempting to access cart storage. (ev:log:762020a71960)
- **09:28:04** Frontend logged order-completion failures that included cart storage errors. (ev:log:3f400a232d39)
- **09:28:09** Frontend PlaceOrder calls failed 100%, and frontend server errors and latency rose. (ev:metric:281307c33cd7, ev:metric:3e2a7fba7e35, ev:metric:a63a1dd91b55)
- **09:28:24** Checkoutservice GetCart and frontend AddItem/GetCart calls failed 100%; checkoutservice server errors peaked at 100%. (ev:metric:85e077a54ae3, ev:metric:e64a6b725b5a, ev:metric:fdfb990f08f7, ev:metric:51a4981c4d79)
- **09:29:24** Frontend service-error and PlaceOrder dependency-error alerts fired. (ev:alert:333874e0e433, ev:alert:0f8dce376d83)
- **09:29:39** Checkoutservice service-error and dependency-error alerts, and frontend cart dependency-error alerts, fired. (ev:alert:47b0a8f91951, ev:alert:782962336d1a, ev:alert:25a8b087f8bc, ev:alert:6156d9e26e77)

## Mitigation

Rollback deployment/cartservice was suggested; the available facts do not confirm it was applied.

## Follow-ups

- Validate Redis endpoints and ports in cartservice configuration changes before deployment.
- Add deployment checks that detect configuration drift between cartservice and its Redis endpoint.
- Alert on cart storage connection failures and cartservice dependency errors to accelerate detection.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
