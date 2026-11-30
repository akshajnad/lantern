# Cart storage failures caused by Redis port configuration drift

A cartservice Redis port change was followed by cart storage connection failures, which propagated to frontend and checkout requests. The ranked investigation identifies cartservice config_drift as the root cause.

**Impact.** Frontend calls to PlaceOrder and cart operations failed; checkoutservice and frontend error rates reached 100% on affected calls. Frontend request latency also increased substantially.

## Root cause

**cartservice / config_drift.** The Redis port configuration changed from 6379 to 6380, followed by cart storage connection failures that propagated to frontend and checkout. (ev:change:32bd470f14a7, ev:log:85bef96e44e2, ev:trace:9956043e54a7)

## Timeline (UTC)

- **00:48:23** Frontend calls to checkoutservice PlaceOrder began failing at 100%. (ev:metric:41ea9d8e8097)
- **00:48:48** cartservice Redis address changed from port 6379 to 6380. (ev:change:32bd470f14a7)
- **00:49:28** cartservice logged Redis connection timeouts while accessing cart storage; frontend traces showed corresponding cartservice failures. (ev:log:85bef96e44e2, ev:trace:9956043e54a7)
- **00:49:38** Frontend GetCart calls failed at 100%, with p95 latency rising to 9750ms. (ev:metric:8e74d3e6b6df, ev:metric:750e5c66905e)
- **00:50:08** checkoutservice GetCart calls to cartservice failed at 100%. (ev:metric:dbc7f9555c11)
- **00:50:53** Frontend service and cart dependency error-rate alerts fired. (ev:alert:da8f8a7fdd0b, ev:alert:2f810b8da631, ev:alert:529d27c65ada)
- **00:51:08** checkoutservice service and cart dependency alerts fired. (ev:alert:bd00a02f98eb, ev:alert:20bebbbe8728)

## Mitigation

Rollback deployment/cartservice was suggested; the provided facts do not confirm that it was applied.

## Follow-ups

- Validate Redis endpoint and port configuration before deploying cartservice changes.
- Add an automated check that verifies cartservice can connect to its configured Redis endpoint after deployment.
- Alert on cart storage connection failures and dependency error rates so responders are notified before failures propagate.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
