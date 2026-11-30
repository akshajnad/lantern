# Cartservice OOMs caused cart request failures

A reduction in cartservice’s memory limit was followed by OOM kills and container restarts. Frontend cart requests then failed with connection-refused errors.

**Impact.** Frontend cart retrieval and add-to-cart requests failed; cartservice was OOM-killed and restarted.

## Root cause

**cartservice / oom.** The memory limit was reduced to 24Mi, followed by OOM kills and restarts that explain frontend cart connection failures. (ev:change:e1e5171bf522, ev:metric:77bc5420abd5, ev:metric:b4ebf6957afe, ev:log:58cc6764eaeb, ev:log:9624847e4c1e)

## Timeline (UTC)

- **16:21:42** cartservice memory limit changed from 256Mi to 24Mi. (ev:change:e1e5171bf522)
- **16:22:05** New cartservice log errors appeared: “Error reading message.” (ev:log:a0b3f6be238d)
- **16:22:24** cartservice reported an OOM kill and two container restarts in the prior four minutes. (ev:metric:77bc5420abd5, ev:metric:b4ebf6957afe)
- **16:22:39** The ContainerOOMKilled alert fired for cartservice. (ev:alert:c7c642ef0240)
- **16:22:54** The PodRestarting alert fired for cartservice. (ev:alert:7495079237e0)
- **16:22:58** Frontend logs showed cart retrieval failing with connection refused. (ev:log:58cc6764eaeb)
- **16:22:59** Frontend logs showed add-to-cart requests failing with connection refused. (ev:log:9624847e4c1e)

## Mitigation

Rollback deployment/cartservice is suggested; completion is not established by the available facts.

## Follow-ups

- Add deployment validation or policy checks to prevent unsafe cartservice memory-limit reductions.
- Alert on cartservice OOM kills and restart increases before frontend cart requests fail.
- Add a post-deployment check for cartservice health and frontend cart request success.

_Drafted by Lantern Scribe from the investigation's evidence; IDs refer to obs-mcp evidence items._
