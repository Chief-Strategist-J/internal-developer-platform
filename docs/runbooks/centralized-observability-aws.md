# Runbook: centralized-observability-aws

Target: AWS CloudWatch, CloudWatch Logs, EC2 and load balancing APIs. Used for cloud metrics, logs, alarms and inventory. Degradation mode: fail-closed (requests that need it answer an error).

## Confirm the problem is on the other side
1. Open the Grafana dashboard "Centralized observability integrations" and pick `centralized-observability-aws`: compare the error rate by kind with the other integrations.
2. Vendor status page: none is recorded in the registry (owner to provide).
3. Manual probe: repeat the failing request from the portal; `credential` errors point at the cloud session, `unavailable` at the provider.

## Degradation mode and kill switch
Set `feature_flags.integrations.centralized-observability-aws: false` in the configuration and restart the API (read at startup). To stop the whole feature, set `centralized_observability.enable_centralized_observability: false`.

## Drain queued work after recovery
Nothing is queued: every call is made on request.

## Rotate or revoke credentials
The credential is a short-lived cloud session from the infrastructure-as-code connection. Disconnect or reconnect that cloud connection in the portal; revoke the role or service account access in the cloud console.

## Reach the vendor or owner
Owning internal team: `@platform-core`, on-call `platform-core-oncall`.
Vendor support tier, account ID and escalation contact: **not recorded (owner to provide)**.

## Replay dead letters and inbox items
Not applicable: no events, inbox or dead-letter queue.
