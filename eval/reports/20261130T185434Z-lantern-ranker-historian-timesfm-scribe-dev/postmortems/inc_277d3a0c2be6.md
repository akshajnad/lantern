# Cartservice quota rejections caused cart and checkout failures

Cartservice rate-limit rejections caused frontend cart requests and checkout calls to fail. The investigation also found elevated service error rates and alerts for frontend and checkoutservice.

**Impact.** Frontend CartService/AddItem calls failed 45% and GetCart calls failed 32%; checkoutservice CartService/GetCart calls failed 60%. Frontend server errors peaked at 31% and checkoutservice server errors at 60%.

## Root cause

**cartservice / rate_limit.** Cartservice quota rejections directly explain frontend cart failures and propagated through checkout. (ev:log:c925a69eded2, ev:log:c68c5b17647f, ev:log:9f9445860a14, ev:metric:7508e0cfceca)

## Timeline (UTC)

- **19:33:58** Frontend began logging cart retrieval failures due to cartservice quota exhaustion. (ev:log:c925a69eded2)
- **19:34:10** Checkout order completion failures also reported cartservice quota exhaustion. (ev:log:9f9445860a14)
- **19:34:26** Checkoutservice CartService/GetCart calls failed 60%, with checkoutservice server errors peaking at 60%. (ev:metric:7508e0cfceca, ev:metric:1593c6cc21b7)
- **19:34:41** Frontend CartService/AddItem and GetCart calls failed 45% and 32%, respectively; PlaceOrder calls failed 60%. (ev:metric:582050c5f82c, ev:metric:0307153d7946, ev:metric:962b379189e0)
- **19:35:41** A high dependency error-rate alert fired for frontend CartService/AddItem. (ev:alert:65243dd21a74)
- **19:35:56** Service and dependency error-rate alerts fired for checkoutservice and frontend. (ev:alert:9e7e778f5114, ev:alert:f135215e5e79, ev:alert:355e522c52c0, ev:alert:fd2a03357d7c, ev:alert:c94aae03928c)

## Mitigation

Raising the cartservice quota was suggested; the investigation provides no evidence that it was applied.

## Follow-ups

- Review cartservice quota sizing against request demand and adjust limits to avoid rejecting valid cart traffic.
- Add alerting for cartservice quota exhaustion so it is detected before downstream service error rates rise.
- Document a response procedure for quota exhaustion, including how to assess and safely raise the limit.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
