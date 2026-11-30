# Recommendation service failures after rollout

Recommendation requests began showing elevated latency before the recommendationservice rollout. After its product-catalog port change, recommendationservice restarted, fell below desired replicas, and frontend calls to it failed.

**Impact.** Frontend recommendation calls failed, including requests on product and cart pages; frontend latency rose substantially. Evidence shows failures to recommendationservice, but does not quantify the number of affected users.

## Root cause

**recommendationservice / bad_rollout.** The rollout changed the product catalog port and was followed by recommendationservice restarts, unavailable replicas, and failed frontend calls. Elevated latency was observed before the rollout, so the evidence does not establish that it initiated all symptoms. (ev:change:1020bc91830d, ev:metric:686fad206376, ev:metric:af2281c6fd31, ev:metric:2a2b886e9f2e, ev:metric:509e166c0ed7)

## Timeline (UTC)

- **04:19:20** Frontend-to-recommendationservice client latency and recommendationservice server latency exceeded forecast before the rollout. (ev:metric:509e166c0ed7, ev:metric:9d83f73b56b2)
- **04:21:19** Recommendationservice rollout changed PRODUCT_CATALOG_SERVICE_ADDR from port 3550 to 3551 and updated the image. (ev:change:1020bc91830d)
- **04:21:32** Frontend traces showed connection errors calling recommendationservice. (ev:trace:e2bfce26c783, ev:trace:fb829c350a74)
- **04:22:05** Recommendationservice was below desired replicas and had restarted three times; its request rate was also below forecast. (ev:metric:af2281c6fd31, ev:metric:686fad206376, ev:metric:8ce6823adfb8)
- **04:22:20** Frontend calls to ListRecommendations failed at 100%. (ev:metric:2a2b886e9f2e)
- **04:22:35** A PodRestarting alert fired for recommendationservice. (ev:alert:51c545922cf1)

## Mitigation

Rollback of deployment/recommendationservice was suggested; the available evidence does not confirm it was performed.

## Follow-ups

- Add rollout validation for the product-catalog service address and port before promotion.
- Gate recommendationservice rollouts on health checks and sustained availability of desired replicas.
- Alert on recommendation call failures and unavailable replicas, with rollout changes included in the alert context.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
