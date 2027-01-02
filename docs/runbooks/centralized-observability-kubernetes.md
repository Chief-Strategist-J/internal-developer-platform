# Runbook: centralized-observability-kubernetes

Target: the Kubernetes API server. Used for mesh namespaces. Degradation mode: fail-closed (requests that need it answer an error).

## Confirm the problem is on the other side
1. Open the Grafana dashboard "Centralized observability integrations" and pick `centralized-observability-kubernetes`: compare the error rate by kind with the other integrations.
2. Vendor status page: none is recorded in the registry.
3. Manual probe: repeat the failing request from the portal; `credential` errors point at the cloud session, `unavailable` at the provider.

## Degradation mode and kill switch
Set `feature_flags.integrations.centralized-observability-kubernetes: false` in the configuration and restart the API (read at startup). To stop the whole feature, set `centralized_observability.enable_centralized_observability: false`.

## Drain queued work after recovery
Nothing is queued: every call is made on request.

## Rotate or revoke credentials
In-cluster service account of the API. Rotate by restarting the pods; revoke by removing its RBAC binding.

## Reach the vendor or owner
Owning internal team: `@platform-core`, on-call `platform-core-oncall`.
Vendor support tier, account ID and escalation contact: **not recorded (owner to provide)**.

## Replay dead letters and inbox items
Not applicable: no events, inbox or dead-letter queue.
