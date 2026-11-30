# Cart storage failures caused by Redis address configuration drift

A change to cartservice's Redis address preceded Redis connection failures in cartservice. Those failures propagated to frontend and checkoutservice, driving elevated errors and latency.

**Impact.** Cart retrieval and add-to-cart requests failed, and checkout requests depending on cartservice failed. Frontend and checkoutservice error rates rose.

## Root cause

**cartservice / config_drift.** The Redis address port was changed without an image change shortly before cart storage connection failures propagated to frontend and checkout. (ev:change:46af3e7af29a, ev:log:bfef84100a5b, ev:metric:22735f24c17c, ev:log:015b95724916)

## Timeline (UTC)

- **01:12:33** cartservice's REDIS_ADDR changed from redis-cart:6379 to redis-cart:6380. (ev:change:46af3e7af29a)
- **01:13:12** cartservice began logging Redis connection timeouts while accessing cart storage. (ev:log:bfef84100a5b)
- **01:13:28** Frontend calls to cartservice GetCart failed 100%, with p95 latency rising to 9750ms. (ev:metric:22735f24c17c, ev:metric:0b3aacc8bcf9)
- **01:13:42** Frontend logs showed checkout failures caused by inability to access cart storage. (ev:log:015b95724916)
- **01:14:43** The frontend ServiceErrorRateHigh alert fired. (ev:alert:31df29d557b8)

## Mitigation

Rollback deployment/cartservice was suggested; the supplied facts do not confirm it was executed.

## Follow-ups

- Validate Redis address and port configuration against the service's expected endpoint before deployment.
- Add deployment checks or alerts for Redis connection failures in cartservice.
- Alert on cartservice dependency error rates and latency so failures are detected before they propagate.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
