# Frontend traffic drop associated with edge TLS issue

Frontend traffic fell to 1.58 rps against a 5.38 rps baseline, triggering an alert. The leading hypothesis is an edge TLS issue; certificate validity was not confirmed, and the secret update occurred after the drop was first observed.

**Impact.** Frontend traffic was observed at 1.58 rps versus a 5.38 rps baseline. The investigation does not establish the duration or downstream customer impact.

## Root cause

**frontend-edge / tls_expired.** The ranked leading hypothesis is an edge TLS issue. Certificate validity is not confirmed, and the secret update followed the first traffic-drop observation, so the evidence does not establish that an expired certificate caused the drop. (ev:metric:46183261c1ec, ev:metric:20d48fef6970, ev:change:1027360acf48, ev:alert:30ac22fbd870)

## Timeline (UTC)

- **13:19:42** Paymentservice image changed from lantern/paymentservice:v0.10.8 to lantern/paymentservice:v0.10.7. (ev:change:18d06e20e439)
- **13:25:56** CoreDNS configuration added a productcatalogservice-specific template record. (ev:change:445433ac6e36)
- **13:31:41** The productcatalogservice-specific CoreDNS template record was removed. (ev:change:4ce35008ba7b)
- **13:44:20** Frontend traffic was measured at 1.58 rps against a 5.38 rps baseline. (ev:metric:46183261c1ec, ev:metric:20d48fef6970)
- **13:45:10** The boutique/edge-tls secret was updated, after the first observed traffic drop. (ev:change:1027360acf48)
- **13:48:00** FrontendTrafficDrop alert fired on frontend. (ev:alert:30ac22fbd870)

## Mitigation

Rotate the edge-tls secret; this mitigation was suggested, with no completion reported.

## Follow-ups

- Automate edge certificate validity checks and alert before expiry.
- Alert on frontend traffic drops with baseline comparison and clear escalation guidance.
- Record and verify the outcome of edge-tls rotation when it is performed.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
