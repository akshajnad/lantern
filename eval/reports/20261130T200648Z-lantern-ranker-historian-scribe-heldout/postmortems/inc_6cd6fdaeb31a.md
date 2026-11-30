# Currency service DNS change caused caller failures

A CoreDNS change directed currencyservice to 10.96.200.17, and callers subsequently timed out dialing that address. Frontend and checkoutservice requests to currencyservice failed.

**Impact.** Frontend server errors peaked at 79%, and checkoutservice server errors peaked at 100%.

## Root cause

**currencyservice / dns.** The CoreDNS change directed currencyservice to 10.96.200.17 shortly before callers timed out dialing that address, causing frontend and checkoutservice failures. (ev:change:4a07a263a25a, ev:log:4c18e7433e16, ev:trace:88186c990caf, ev:metric:90408860b1ba, ev:metric:65aa40546676)

## Timeline (UTC)

- **15:29:18** CoreDNS was changed to return 10.96.200.17 for currencyservice. (ev:change:4a07a263a25a)
- **15:30:43** Frontend traces showed connection errors calling currencyservice. (ev:trace:d5ee8d8ec10e, ev:trace:487ce3306a7f)
- **15:31:03** Frontend logs reported timeouts dialing 10.96.200.17:7000; checkoutservice traces also showed currencyservice connection errors. (ev:log:4c18e7433e16, ev:trace:88186c990caf, ev:trace:d8eb35cb1761)
- **15:31:17** Frontend server errors peaked at 79%. (ev:metric:2ea366f279c3)
- **15:31:32** Frontend calls to currencyservice failed 100%; checkoutservice server errors peaked at 100%. (ev:metric:90408860b1ba, ev:metric:34541758cb72)
- **15:31:47** Checkoutservice calls to currencyservice failed 100%. (ev:metric:65aa40546676)
- **15:32:47** Service error alerts fired for frontend and checkoutservice, along with frontend dependency alerts. (ev:alert:9bf332b9e1ff, ev:alert:6434165c85d9, ev:alert:98b7892af0b5, ev:alert:6c21c8fe5409)

## Mitigation

Revert the CoreDNS configmap change (suggested).

## Follow-ups

- Validate DNS answers and service reachability before applying CoreDNS changes.
- Add a rollout guard that detects unexpected DNS targets for service names.
- Alert on DNS resolution changes and connection timeouts to service endpoints.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
