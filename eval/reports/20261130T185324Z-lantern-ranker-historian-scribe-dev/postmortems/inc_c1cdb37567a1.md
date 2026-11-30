# Cart storage connection failures caused service errors

A change to cartservice's Redis address was followed by cart storage connection failures. Those failures propagated to frontend and checkoutservice, causing elevated errors and latency.

**Impact.** Frontend calls to cartservice GetCart failed at 100%, frontend server errors peaked at 89%, and checkoutservice server errors peaked at 100%. Frontend p95 latency rose to 9677ms.

## Root cause

**cartservice / config_drift.** The Redis address changed to port 6380 without a new version, followed by cart storage connection failures propagating to frontend and checkout. (ev:change:40bc471bfeb5, ev:log:7554629c0c2d, ev:trace:924da9fbfa6f, ev:metric:f7819b7546fe)

## Timeline (UTC)

- **10:27:44** Frontend-to-checkoutservice PlaceOrder p95 latency rose to 8750ms from a 23ms baseline. (ev:metric:fa35f41b9902)
- **10:28:49** cartservice Redis address changed from redis-cart:6379 to redis-cart:6380. (ev:change:40bc471bfeb5)
- **10:29:22** cartservice began logging Redis connection timeouts while accessing cart storage. (ev:log:7554629c0c2d)
- **10:29:44** Frontend calls to cartservice GetCart began failing at 100%. (ev:metric:f7819b7546fe)
- **10:29:45** Frontend traces recorded cart storage connection failures when calling cartservice. (ev:trace:b1652e11a09e, ev:trace:1b4cc226d1ed)
- **10:29:59** checkoutservice calls to cartservice GetCart failed at 100%, and checkoutservice server errors peaked at 100%. (ev:metric:a9177da527fc, ev:metric:c7c310dfb0c0)
- **10:30:59** ServiceErrorRateHigh fired for frontend. (ev:alert:f8678c8fed43)

## Mitigation

Rollback deployment/cartservice was suggested; the facts do not indicate that it was performed.

## Follow-ups

- Validate Redis connectivity and endpoint configuration before applying cartservice configuration changes.
- Alert on Redis connection timeouts and cartservice storage failures before they propagate to callers.
- Add a deployment guard or automated rollback for cartservice when dependency error rates rise.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
