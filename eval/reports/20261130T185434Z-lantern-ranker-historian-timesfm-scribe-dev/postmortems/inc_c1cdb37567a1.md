# Cart storage connection failures caused elevated service errors

Cartservice’s Redis address changed from port 6379 to 6380 without a new version, followed by cart storage connection failures. Those failures propagated to checkoutservice and frontend, producing elevated latency and errors.

**Impact.** Cartservice calls from frontend and checkoutservice failed, with frontend and checkoutservice error rates reaching 100% and frontend latency rising substantially.

## Root cause

**cartservice / config_drift.** The Redis address changed to port 6380 without a new version, followed by cart storage connection failures that propagated through checkoutservice and frontend. (ev:change:40bc471bfeb5, ev:log:7554629c0c2d, ev:metric:a9177da527fc, ev:log:be0d859c0e15)

## Timeline (UTC)

- **10:23:58** Shippingservice CPU limit changed from 15m to 200m. (ev:change:34ec5b46086f)
- **10:27:31** Checkoutservice v0.10.8 was deployed with debug logging enabled. (ev:change:7555bed43072)
- **10:27:44** Frontend-to-checkoutservice PlaceOrder p95 latency rose to 8750ms. (ev:metric:fa35f41b9902)
- **10:28:49** Cartservice Redis address changed from redis-cart:6379 to redis-cart:6380. (ev:change:40bc471bfeb5)
- **10:29:29** Frontend server errors peaked at 89% and p95 latency reached 9677ms. (ev:metric:c5b156e6268b, ev:metric:1ff5a56f9b9f)
- **10:29:44** Frontend calls to cartservice GetCart failed 100%; p95 latency reached 9005ms. (ev:metric:f7819b7546fe, ev:metric:e7c2815809cd)
- **10:29:45** Frontend traces reported cart storage Redis connection failures. (ev:trace:b1652e11a09e, ev:trace:1b4cc226d1ed)
- **10:29:59** Checkoutservice calls to cartservice failed 100%, and checkoutservice errors peaked at 100%. (ev:metric:a9177da527fc, ev:metric:c7c310dfb0c0)
- **10:30:59** ServiceErrorRateHigh and DependencyErrorRateHigh alerts fired for frontend. (ev:alert:f8678c8fed43, ev:alert:61708dc26235)

## Mitigation

Rollback deployment/cartservice was suggested.

## Follow-ups

- Validate Redis address and port reachability before applying cartservice configuration changes.
- Alert on cart storage connection failures and cartservice dependency error rates.
- Add a deployment guard to detect cartservice configuration changes made without a new version.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
