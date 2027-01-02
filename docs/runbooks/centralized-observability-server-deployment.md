# Runbook: centralized-observability-server-deployment

Target: the server-deployment feature (in-process bridge). Used for server facts, saved application health checks, retention plans. Degradation mode: fail-closed (requests that need it answer an error).

## Confirm the problem is on the other side
1. Open the Grafana dashboard "Centralized observability integrations" and pick `centralized-observability-server-deployment`: compare the error rate by kind with the other integrations.
2. Vendor status page: none is recorded in the registry.
3. Manual probe: there is no vendor. Read the provider feature logs; the call runs in the same process.

## Degradation mode and kill switch
Set `feature_flags.integrations.centralized-observability-server-deployment: false` in the configuration and restart the API (read at startup). To stop the whole feature, set `centralized_observability.enable_centralized_observability: false`.

## Drain queued work after recovery
Adoption of application health checks runs again on the next worker tick. No drain step.

## Rotate or revoke credentials
No credential: the call stays in process.

## Reach the vendor or owner
Owning internal team: `@platform-core`, on-call `platform-core-oncall`.

## Replay dead letters and inbox items
Not applicable: no events, inbox or dead-letter queue.
