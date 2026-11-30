# Currency service DNS change caused frontend failures

A CoreDNS configuration change mapped currencyservice to 10.96.250.9, the address frontend later timed out dialing. The investigation ranked currencyservice / dns as the root cause, with confidence 0.98.

**Impact.** Frontend calls to CurrencyService/GetSupportedCurrencies failed 100%, and frontend server errors peaked at 81%. A ServiceErrorRateHigh alert and a dependency error-rate alert fired.

## Root cause

**currencyservice / dns.** The CoreDNS change mapped currencyservice to 10.96.250.9, the exact address frontend subsequently timed out dialing, with all currency calls failing. (ev:change:380a03cf97db, ev:log:a118752ee907, ev:metric:a3362efa6b86)

## Timeline (UTC)

- **10:55:41** CoreDNS configuration added a currencyservice DNS template mapping to 10.96.250.9. (ev:change:380a03cf97db)
- **10:56:46** Frontend traces recorded connection errors when calling currencyservice. (ev:trace:11520fc3c621, ev:trace:7f2c1a105a1e)
- **10:57:06** Frontend logs reported currency retrieval failures after a dial timeout to 10.96.250.9:7000. (ev:log:a118752ee907)
- **10:57:38** Frontend calls to GetSupportedCurrencies were failing 100%. (ev:metric:a3362efa6b86)
- **10:58:38** Frontend service and CurrencyService dependency error-rate alerts fired. (ev:alert:2f0e9b676dcc, ev:alert:bf8a6b54823f)

## Mitigation

Revert the CoreDNS configmap change; this mitigation was suggested, not confirmed as applied.

## Follow-ups

- Validate DNS answers against the intended service endpoint before applying CoreDNS changes.
- Add post-change checks that exercise frontend calls to CurrencyService and alert on DNS or connection failures.
- Use a staged rollout with automatic rollback for DNS changes when dependency error rates rise.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
