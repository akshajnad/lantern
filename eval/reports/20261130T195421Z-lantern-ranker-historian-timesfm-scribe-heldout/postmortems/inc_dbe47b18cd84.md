# Elevated cartservice latency

Frontend and checkoutservice experienced multi-second calls to cartservice, followed by elevated service latency. Investigation ranked cartservice dependency latency as the leading hypothesis; the underlying cause was not confirmed.

**Impact.** Elevated latency affected frontend and checkoutservice requests involving cart operations.

## Root cause

**cartservice / dep_latency.** Ranked as the leading hypothesis because both frontend and checkoutservice experienced multi-second cart calls, indicating cartservice as their common slow dependency. (ev:metric:47c5ad3a1e55, ev:metric:1ccdcf3fa443, ev:metric:94fcf08b4d68, ev:metric:5a137abeb2f0)

## Timeline (UTC)

- **09:41:04** Frontend cart AddItem and GetCart calls rose to multi-second p95 latency. (ev:metric:47c5ad3a1e55, ev:metric:1ccdcf3fa443)
- **09:41:19** Checkoutservice GetCart calls rose to multi-second p95 latency. (ev:metric:94fcf08b4d68)
- **09:41:34** Checkoutservice EmptyCart calls were also elevated; checkoutservice server latency increased. (ev:metric:5a137abeb2f0, ev:metric:fcebf36faf89)
- **09:43:04** Frontend ServiceLatencyP95High alert fired. (ev:alert:869b8d973486)
- **09:43:34** Checkoutservice ServiceLatencyP95High alert fired. (ev:alert:2b41cb7fd2f3)

## Mitigation

Escalate service/cartservice (suggested).

## Follow-ups

- Instrument and alert on cartservice dependency latency to identify the slow path sooner.
- Add caller-level monitoring for cart operations and correlate elevated latency across services.
- Investigate cartservice and its dependencies when multi-second cart calls recur.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
