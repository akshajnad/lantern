# Cartservice Redis connection failures

Cartservice began failing to access cart storage after its Redis address changed from port 6379 to 6380. The resulting failures propagated to frontend and checkoutservice, with elevated latency and errors.

**Impact.** Frontend GetCart and AddItem calls and checkoutservice PlaceOrder calls failed; frontend server errors peaked at 85% and checkoutservice server errors at 100%.

## Root cause

**cartservice / config_drift.** The Redis port change plausibly caused cart storage connection failures that propagated to frontend and checkoutservice. A cart latency anomaly was recorded shortly before the edit, so the timing does not establish the edit as the first symptom. (ev:change:46af3e7af29a, ev:log:bfef84100a5b, ev:metric:22735f24c17c)

## Timeline (UTC)

- **01:12:13** Frontend-to-cartservice client latency exceeded its forecast before the recorded Redis address change. (ev:metric:818054de42b6)
- **01:12:33** Cartservice Redis address changed from redis-cart:6379 to redis-cart:6380. (ev:change:46af3e7af29a)
- **01:13:12** Cartservice logged Redis connection timeouts while attempting to access cart storage. (ev:log:bfef84100a5b)
- **01:13:28** Frontend GetCart calls to cartservice failed 100%, with p95 latency at 9750ms. (ev:metric:22735f24c17c, ev:metric:0b3aacc8bcf9)
- **01:13:58** Frontend AddItem and PlaceOrder calls failed 100%; checkoutservice errors peaked at 100%. (ev:metric:40ad42f46e1c, ev:metric:54a5586f3b7c, ev:metric:05d16ecb139b)
- **01:14:19** Traces showed frontend errors calling cartservice due to Redis connection timeouts. (ev:trace:30b904ec142e, ev:trace:8da8cd0bb46d)

## Mitigation

Rollback deployment/cartservice was suggested; the investigation does not confirm it was applied.

## Follow-ups

- Validate Redis connectivity and the configured port before applying cartservice configuration changes.
- Add an alert for cartservice Redis connection failures and cart storage timeouts.
- Use staged rollout checks that verify cart reads and writes after configuration changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
