# Currencyservice quota exhaustion caused frontend and checkout failures

Currencyservice rate-limit errors affected frontend currency requests and checkoutservice conversions. Frontend and checkoutservice errors and latency increased, leading to dependency and service alerts.

**Impact.** Frontend currency calls failed at rates up to 95%, checkoutservice currency conversions failed at 100%, and checkoutservice PlaceOrder calls from frontend failed at 100%. Frontend server errors peaked at 79% and checkoutservice server errors at 100%.

## Root cause

**currencyservice / rate_limit.** Currencyservice quota errors affected frontend calls directly and explain checkoutservice's failed currency conversions. (ev:log:7d26c7c8c7ba, ev:log:89f17df3980b, ev:metric:0f9b31024bf4, ev:log:2b65980193ca)

## Timeline (UTC)

- **02:10:22** Checkoutservice v0.10.8 was deployed. (ev:change:0104d87697b1)
- **02:11:02** Frontend client latency to checkoutservice exceeded its forecast. (ev:metric:73881ea7e394)
- **02:11:17** Checkoutservice server latency exceeded its forecast. (ev:metric:95e87d659abc)
- **02:11:41** Frontend logs reported currencyservice request quota exhaustion. (ev:log:7d26c7c8c7ba)
- **02:11:42** Frontend logs reported checkout order failures while converting currency. (ev:log:2b65980193ca)
- **02:12:17** Checkoutservice currency conversion calls failed at 100%, and checkoutservice server errors peaked at 100%. (ev:metric:0f9b31024bf4, ev:metric:3cbc2f3f84da)
- **02:13:32** A dependency error-rate alert fired for checkoutservice calls to currencyservice Convert. (ev:alert:2879254cd004)

## Mitigation

Raise the currencyservice quota; this mitigation was suggested.

## Follow-ups

- Review currencyservice quota sizing against frontend and checkoutservice request demand.
- Add alerting for currencyservice quota exhaustion and rate-limit errors.
- Track currencyservice conversion failures alongside frontend and checkoutservice dependency error rates.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
