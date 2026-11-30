# Currencyservice failures following CoreDNS change

A CoreDNS configuration change directed currencyservice lookups to 10.96.200.17, and callers subsequently timed out connecting to that address. Frontend and checkout requests that depended on currencyservice failed.

**Impact.** Frontend server errors peaked at 79%, checkoutservice server errors peaked at 100%, and calls from frontend and checkoutservice to currencyservice failed 100%.

## Root cause

**currencyservice / dns.** The CoreDNS change directed currencyservice lookups to 10.96.200.17, which callers timed out connecting to; currencyservice received no requests. (ev:change:4a07a263a25a, ev:log:4c18e7433e16, ev:metric:2bcbe4ae18a2)

## Timeline (UTC)

- **15:29:18** CoreDNS Corefile was changed to return 10.96.200.17 for currencyservice lookups. (ev:change:4a07a263a25a)
- **15:30:43** Frontend traces showed connection errors when calling currencyservice. (ev:trace:d5ee8d8ec10e, ev:trace:487ce3306a7f)
- **15:31:03** Frontend logs reported dialing 10.96.200.17:7000 timed out. (ev:log:4c18e7433e16)
- **15:31:32** Currencyservice received no requests, while frontend calls to GetSupportedCurrencies failed 100%. (ev:metric:2bcbe4ae18a2, ev:metric:90408860b1ba)
- **15:32:47** Service error alerts fired for checkoutservice and frontend, along with dependency alerts for frontend calls to checkout and currency services. (ev:alert:9bf332b9e1ff, ev:alert:6434165c85d9, ev:alert:98b7892af0b5, ev:alert:6c21c8fe5409)

## Mitigation

Revert the CoreDNS configmap change as suggested; the available evidence does not confirm that this mitigation was applied.

## Follow-ups

- Validate CoreDNS changes against service discovery and reachability checks before applying them.
- Alert on currencyservice receiving no requests while dependent callers report connection errors.
- Add a rollout check that verifies resolved service addresses accept connections on the expected port.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
