# Runbook: centralized-observability-node_exporter

Target: the node_exporter server whose address the tenant saved under Monitoring connections. Used for read-only answers of the node_exporter HTTP API. Degradation mode: fail-closed (requests that need it answer an error).

## Confirm the problem is on the other side
1. Open the Grafana dashboard "Centralized observability integrations" and pick `centralized-observability-node_exporter`: compare the error rate by kind with the other integrations.
2. Vendor status page: none is recorded in the registry.
3. Manual probe: `GET /api/v1/monitoring/integrations/node_exporter/health` as a user of the affected tenant.

## Degradation mode and kill switch
Set `feature_flags.integrations.centralized-observability-node_exporter: false` in the configuration and restart the API (read at startup). To stop the whole feature, set `centralized_observability.enable_centralized_observability: false`.

## Drain queued work after recovery
Nothing is queued: every call is made on request.

## Rotate or revoke credentials
Create a new token at the source, then save it with `PUT /api/v1/monitoring/connections/node_exporter` (send `If-Match`). Remove it with `DELETE` on the same path and revoke it at the source.

## Reach the vendor or owner
Owning internal team: `@platform-core`, on-call `platform-core-oncall`.
The tenant runs this server; contact the tenant administrator who saved the connection.

## Replay dead letters and inbox items
Not applicable: no events, inbox or dead-letter queue.
