# Cartservice quota exhaustion caused cart and checkout errors

Cartservice rate-limit quota exhaustion caused requests from frontend and checkoutservice to fail. Errors propagated to cart retrieval, cart updates, and checkout, with elevated service error rates.

**Impact.** Cart operations and order placement were impaired: frontend AddItem failures reached 45%, frontend PlaceOrder failures reached 60%, and checkoutservice server errors peaked at 60%.

## Root cause

**cartservice / rate_limit.** Cartservice request quota exhaustion directly caused failures from frontend and checkoutservice, including propagated checkout errors. (ev:log:c925a69eded2, ev:log:c68c5b17647f, ev:log:9f9445860a14, ev:metric:7508e0cfceca, ev:metric:582050c5f82c)

## Timeline (UTC)

- **19:33:58** Frontend began logging cart retrieval failures explicitly reporting cartservice request quota exhaustion. (ev:log:c925a69eded2)
- **19:33:59** Frontend also logged failed cart additions with the same quota-exhaustion error. (ev:log:c68c5b17647f)
- **19:34:26** Checkoutservice calls to CartService/GetCart failed 60%, and checkoutservice server errors peaked at 60%. (ev:metric:7508e0cfceca, ev:metric:1593c6cc21b7)
- **19:35:41** A dependency error-rate alert fired for frontend calls to CartService/AddItem. (ev:alert:65243dd21a74)

## Mitigation

Raising the cartservice quota was suggested; the investigation facts do not indicate that it was applied.

## Follow-ups

- Review and size cartservice request quotas against expected peak demand.
- Alert on cartservice quota exhaustion before dependent service error rates rise.
- Add monitoring for cartservice quota utilization and rejection rates.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
