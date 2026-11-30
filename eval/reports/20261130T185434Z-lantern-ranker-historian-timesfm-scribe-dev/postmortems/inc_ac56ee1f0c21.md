# Cartservice failures after Redis address change

A cartservice Redis address change preceded cart storage connection failures, causing cart requests from frontend and checkoutservice to fail. The evidence supports cartservice configuration drift as the root cause.

**Impact.** Frontend cart operations failed, and checkoutservice cart lookups and frontend order placement also failed.

## Root cause

**cartservice / config_drift.** The Redis address was changed to port 6380 before the failures, and cart storage connection errors propagated to frontend and checkout. (ev:change:32bd470f14a7, ev:trace:a4cf9c844e64)

## Timeline (UTC)

- **00:48:23** Frontend checkout calls and checkoutservice requests showed elevated failures. (ev:metric:41ea9d8e8097, ev:metric:7f7f3f19fe6f)
- **00:48:48** A cartservice environment change updated REDIS_ADDR from redis-cart:6379 to redis-cart:6380. (ev:change:32bd470f14a7)
- **00:49:28** Frontend traces reported cart storage connection timeouts while calling cartservice. (ev:trace:9956043e54a7, ev:trace:a4cf9c844e64)
- **00:49:38** Frontend GetCart calls failed completely, with p95 latency reaching 9750ms. (ev:metric:8e74d3e6b6df, ev:metric:750e5c66905e)
- **00:50:08** Checkoutservice GetCart calls failed completely, and checkout latency rose. (ev:metric:dbc7f9555c11, ev:metric:988684297753)
- **00:50:53** Frontend service and cart dependency error alerts fired. (ev:alert:da8f8a7fdd0b, ev:alert:2f810b8da631, ev:alert:529d27c65ada)

## Mitigation

Rollback deployment/cartservice was suggested.

## Follow-ups

- Validate Redis address configuration before deploying cartservice changes.
- Add a cartservice readiness check that verifies Redis connectivity.
- Alert on cart storage connection failures and cart request error rates.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
