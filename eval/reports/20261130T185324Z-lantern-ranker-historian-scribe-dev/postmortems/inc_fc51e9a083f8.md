# Currencyservice quota exhaustion caused checkout and frontend errors

Frontend and checkoutservice requests began failing with currency conversion errors that explicitly reported currencyservice request quota exhaustion. The investigation ranked currencyservice / rate_limit as the root cause; the available mitigation is to raise currencyservice quota.

**Impact.** Frontend server errors peaked at 79%, frontend calls to checkoutservice PlaceOrder failed 100%, and checkoutservice calls to currencyservice Convert failed 100%.

## Root cause

**currencyservice / rate_limit.** Currencyservice quota-exhaustion errors explain both frontend conversion failures and checkoutservice's failed currency calls. (ev:log:7d26c7c8c7ba, ev:log:89f17df3980b, ev:metric:0f9b31024bf4, ev:metric:b4171f585de3)

## Timeline (UTC)

- **02:11:41** Frontend began logging currencyservice quota-exhaustion errors while retrieving currencies. (ev:log:7d26c7c8c7ba)
- **02:11:42** Frontend logged checkout order preparation failure during price conversion to EUR. (ev:log:2b65980193ca)
- **02:11:42** Frontend logged another currencyservice quota-exhaustion error during conversion. (ev:log:89f17df3980b)
- **02:12:02** Frontend calls to checkoutservice PlaceOrder failed 100%; frontend calls to currencyservice GetSupportedCurrencies failed 77%, and frontend server errors peaked at 79%. (ev:metric:bf8b98a39ece, ev:metric:3fdc12282855, ev:metric:6f483ad8bfef)
- **02:12:17** Checkoutservice calls to currencyservice Convert failed 100%, and checkoutservice server errors peaked at 100%. (ev:metric:0f9b31024bf4, ev:metric:3cbc2f3f84da)
- **02:12:32** Frontend calls to currencyservice Convert failed 95%. (ev:metric:b4171f585de3)
- **02:13:02** Dependency error-rate alert fired for frontend calls to checkoutservice PlaceOrder. (ev:alert:6dd4f2324a2a)
- **02:13:32** Dependency error-rate alert fired for checkoutservice calls to currencyservice Convert. (ev:alert:2879254cd004)

## Mitigation

Raise currencyservice quota; mitigation status is suggested.

## Follow-ups

- Review currencyservice quota sizing against observed request demand and adjust limits to prevent exhaustion.
- Alert on currencyservice quota exhaustion and elevated Convert/GetSupportedCurrencies failures before dependent services reach high error rates.
- Add or verify dashboards that correlate currencyservice quota errors with frontend and checkoutservice failures.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
