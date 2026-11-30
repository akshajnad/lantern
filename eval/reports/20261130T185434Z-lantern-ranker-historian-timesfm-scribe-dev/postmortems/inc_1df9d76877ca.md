# Cartservice OOM caused cart request failures

A reduction in cartservice's memory limit was followed by OOM kills and repeated restarts. Frontend cart requests then failed because connections to cartservice were refused.

**Impact.** Frontend GET and POST requests to /cart failed while cartservice connections were refused.

## Root cause

**cartservice / oom.** The memory limit was reduced to 24Mi, after which cartservice was OOMKilled and restarted, causing frontend cart connections to be refused. (ev:change:e1e5171bf522, ev:metric:77bc5420abd5, ev:metric:b4ebf6957afe, ev:log:58cc6764eaeb, ev:log:9624847e4c1e)

## Timeline (UTC)

- **16:21:42** cartservice memory limit was reduced from 256Mi to 24Mi. (ev:change:e1e5171bf522)
- **16:22:24** A cartservice container was OOMKilled, and cartservice had restarted twice in the prior 4 minutes. (ev:metric:77bc5420abd5, ev:metric:b4ebf6957afe)
- **16:22:39** The ContainerOOMKilled alert fired for cartservice. (ev:alert:c7c642ef0240)
- **16:22:54** The PodRestarting alert fired for cartservice. (ev:alert:7495079237e0)
- **16:22:58** Frontend logged a GET /cart error with connection refused while dialing cartservice. (ev:log:58cc6764eaeb)
- **16:22:59** Frontend logged a POST /cart error with connection refused while dialing cartservice. (ev:log:9624847e4c1e)

## Mitigation

Rollback deployment/cartservice (suggested).

## Follow-ups

- Add safeguards against deploying cartservice with an unsafe memory limit.
- Alert on cartservice OOM kills and repeated restarts.
- Add an alert for frontend cart request failures caused by refused cartservice connections.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
