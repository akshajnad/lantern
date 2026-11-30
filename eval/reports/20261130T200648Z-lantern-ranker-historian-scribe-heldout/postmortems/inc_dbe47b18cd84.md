# Elevated latency involving cartservice

Frontend and checkoutservice experienced severe latency on calls to cartservice, followed by service-latency alerts. The investigation ranked cartservice dependency latency as the leading hypothesis.

**Impact.** Frontend cart calls reached p95 latency of 9750ms for AddItem and 4863ms for GetCart; checkoutservice cart calls reached 4859ms for GetCart and 4857ms for EmptyCart. Latency alerts fired for frontend and checkoutservice.

## Root cause

**cartservice / dep_latency.** Both frontend and checkoutservice saw severe latency on calls to cartservice, making cartservice the most directly supported slow dependency. (ev:metric:47c5ad3a1e55, ev:metric:1ccdcf3fa443, ev:metric:94fcf08b4d68, ev:metric:5a137abeb2f0)

## Timeline (UTC)

- **09:27:14** cartservice Redis address changed from redis-cart:6379 to redis-cart:6380. (ev:change:732fcb96ca9e)
- **09:32:28** cartservice Redis address was restored to redis-cart:6379. (ev:change:063600204cb2)
- **09:40:04** Frontend trace-export client latency rose to p95 182ms from a 77ms baseline. (ev:metric:84af7332e59c)
- **09:41:04** Frontend calls to cartservice showed severe latency: AddItem p95 9750ms and GetCart p95 4863ms. (ev:metric:47c5ad3a1e55, ev:metric:1ccdcf3fa443)
- **09:41:19** Checkoutservice GetCart latency rose to p95 4859ms, while frontend PlaceOrder latency rose to p95 9714ms. (ev:metric:94fcf08b4d68, ev:metric:da6fdfe7a805)
- **09:41:34** Checkoutservice EmptyCart latency rose to p95 4857ms; checkoutservice server latency reached p95 9714ms. (ev:metric:5a137abeb2f0, ev:metric:fcebf36faf89)
- **09:43:04** ServiceLatencyP95High fired for frontend. (ev:alert:869b8d973486)
- **09:43:34** ServiceLatencyP95High fired for checkoutservice. (ev:alert:2b41cb7fd2f3)

## Mitigation

Escalate service/cartservice (suggested).

## Follow-ups

- Add direct cartservice dependency-latency monitoring to help distinguish service latency from downstream dependency latency.
- Alert on elevated latency for cartservice operations before it propagates to frontend and checkoutservice.
- Review the cartservice Redis address change and its rollback process to reduce risk from configuration edits.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
