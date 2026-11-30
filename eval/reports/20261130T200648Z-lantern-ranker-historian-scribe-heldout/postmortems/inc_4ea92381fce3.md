# Currency service requests failed after CoreDNS change

A CoreDNS change added a record resolving currencyservice to 10.96.250.9, and frontend calls to that address timed out. Frontend-to-currencyservice calls then failed at 100%, with frontend server errors peaking at 81%.

**Impact.** Frontend requests depending on CurrencyService/GetSupportedCurrencies failed; the dependency call failure rate reached 100% and frontend server errors peaked at 81%.

## Root cause

**currencyservice / dns.** CoreDNS was changed to resolve currencyservice to 10.96.250.9, the exact address at which frontend calls timed out. (ev:change:380a03cf97db, ev:log:a118752ee907, ev:metric:a3362efa6b86)

## Timeline (UTC)

- **10:55:41** CoreDNS configuration was changed to add a currencyservice record resolving to 10.96.250.9. (ev:change:380a03cf97db)
- **10:56:46** Frontend traces showed errors calling currencyservice, including connection errors. (ev:trace:11520fc3c621, ev:trace:7f2c1a105a1e)
- **10:57:06** Frontend logs reported dial timeouts to 10.96.250.9:7000. (ev:log:a118752ee907)
- **10:57:38** Frontend calls to CurrencyService/GetSupportedCurrencies were failing at 100%; frontend server errors peaked at 81%. (ev:metric:a3362efa6b86, ev:metric:fb12a1ace863)
- **10:58:38** ServiceErrorRateHigh and DependencyErrorRateHigh alerts fired. (ev:alert:2f0e9b676dcc, ev:alert:bf8a6b54823f)

## Mitigation

Reverting the CoreDNS configmap was suggested; the investigation does not report that it was applied.

## Follow-ups

- Validate CoreDNS changes against expected service endpoints before applying them.
- Add automated checks that verify service DNS records resolve to reachable endpoints.
- Alert on elevated dependency call failures and correlate them with recent DNS configuration changes.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
