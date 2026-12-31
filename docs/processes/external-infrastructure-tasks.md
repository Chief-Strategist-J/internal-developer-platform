# External infrastructure: tracker

Spec: `external-infrastructure-spec.md`. Requester decision: build all of it, inside the existing server flow (`server-deployment` registration, SSH trust and secrets), not as a second server registry.

Status: `[ ]` not started, `[~]` written but not proven, `[x]` verified. Rows are not yet checked against existing routes.

Endpoints listed in the spec tables: 203.

## A. External server management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | POST | `/external-servers` | Register a server → `POST /api/v1/server-deployment/servers (existing)` |
| [~] | GET | `/external-servers` | List registered servers → `GET /api/v1/server-deployment/servers (existing)` |
| [~] | GET | `/external-servers/{serverId}` | Server details → `GET /api/v1/server-deployment/servers/{id}` |
| [~] | PATCH | `/external-servers/{serverId}` | Update metadata → `PATCH /api/v1/server-deployment/servers/{id}` |
| [~] | DELETE | `/external-servers/{serverId}` | Remove registration → `DELETE /api/v1/server-deployment/servers/{id} (existing)` |
| [~] | POST | `/external-servers/{serverId}/connect` | Test connection → `POST /api/v1/server-deployment/servers/{id}/test (existing)` |
| [~] | GET | `/external-servers/{serverId}/connection` | Connection status → `GET /api/v1/server-deployment/servers/{id}/status (existing)` |
| [~] | POST | `/external-servers/{serverId}/disconnect` | Disconnect session → `POST /api/v1/server-deployment/servers/{id}/disconnect` (revokes host key trust; no session is kept) |
| [~] | POST | `/external-servers/{serverId}/credentials/rotate` | Rotate credentials → `POST /api/v1/server-deployment/servers/{id}/credentials/rotate` |
| [~] | GET | `/external-servers/{serverId}/activity` | Server activity history → `GET /api/v1/server-deployment/servers/{id}/activity` |

## B. Connection management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | POST | `/connections/ssh/test` | Test SSH connectivity → `POST /api/v1/server-deployment/connections/ssh/test` |
| [~] | POST | `/connections/ssh/validate-host-key` | Verify host identity → `POST /api/v1/server-deployment/connections/ssh/validate-host-key` |
| [~] | POST | `/connections/agents/register` | Register an existing agent → `POST /api/v1/server-deployment/connections/agents/register` |
| [~] | GET | `/connections/{connectionId}` | Connection details → `GET /api/v1/server-deployment/connections/{id}` |
| [~] | GET | `/connections/{connectionId}/health` | Connection health → `GET /api/v1/server-deployment/connections/{id}/health` |
| [~] | POST | `/connections/{connectionId}/reconnect` | Reconnect → `POST /api/v1/server-deployment/connections/{id}/reconnect` |
| [~] | DELETE | `/connections/{connectionId}` | Revoke connection → `DELETE /api/v1/server-deployment/connections/{id}` |
| [~] | GET | `/connections/{connectionId}/permissions` | Inspect granted capabilities → `GET /api/v1/server-deployment/connections/{id}/permissions` |

## C. Discovery engine

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | POST | `/discovery` | Start full discovery → `POST /api/v1/server-deployment/servers/{id}/discovery` |
| [~] | GET | `/discovery` | List discovery jobs → `GET /api/v1/server-deployment/servers/{id}/discovery` |
| [~] | GET | `/discovery/{jobId}` | Discovery job details → `GET /api/v1/server-deployment/servers/{id}/discovery/{jobId}` |
| [~] | GET | `/discovery/{jobId}/status` | Job progress → `same job route` |
| [~] | GET | `/discovery/{jobId}/results` | Full discovery results → `same job route` |
| [~] | POST | `/discovery/{jobId}/retry` | Retry failed discovery → `POST /api/v1/server-deployment/servers/{id}/discovery/{jobId}/retry` |
| [~] | POST | `/discovery/{jobId}/cancel` | Cancel discovery → `POST /api/v1/server-deployment/servers/{id}/discovery/{jobId}/cancel` |
| [~] | GET | `/discovery/{jobId}/capabilities` | Detected server capabilities → `GET /api/v1/server-deployment/servers/{id}/discovery/{jobId}/capabilities` |
| [~] | GET | `/discovery/{jobId}/permissions` | Permission assessment → `GET /api/v1/server-deployment/servers/{id}/discovery/{jobId}/permissions` |
| [~] | GET | `/discovery/{jobId}/warnings` | Discovery limitations → `GET /api/v1/server-deployment/servers/{id}/discovery/{jobId}/warnings` |

## D. Operating system and host inventory

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/inventory/hosts/{serverId}` | Host information → `inventory` |
| [~] | GET | `/inventory/hosts/{serverId}/cpu` | CPU inventory → `inventory/cpu` |
| [~] | GET | `/inventory/hosts/{serverId}/memory` | Memory inventory → `inventory/memory` |
| [~] | GET | `/inventory/hosts/{serverId}/disks` | Disk inventory → `inventory/disks` |
| [~] | GET | `/inventory/hosts/{serverId}/filesystems` | Filesystem inventory → `inventory/filesystems` |
| [~] | GET | `/inventory/hosts/{serverId}/interfaces` | Network interfaces → `inventory/interfaces` |
| [~] | GET | `/inventory/hosts/{serverId}/routes` | Network routes → `inventory/routes` |
| [~] | GET | `/inventory/hosts/{serverId}/ports` | Listening ports → `inventory/ports` |
| [~] | GET | `/inventory/hosts/{serverId}/processes` | Process inventory → `inventory/processes` |
| [~] | GET | `/inventory/hosts/{serverId}/services` | Systemd services → `inventory/services` |
| [~] | GET | `/inventory/hosts/{serverId}/packages` | Installed packages → `inventory/packages` |

## E. Runtime and container discovery

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/inventory/runtimes` | Detected runtimes → `GET /api/v1/server-deployment/servers/{id}/inventory/runtimes` |
| [~] | GET | `/inventory/runtimes/{serverId}` | Runtime details → `GET /api/v1/server-deployment/servers/{id}/inventory/runtimes` |
| [~] | GET | `/inventory/runtimes/{serverId}/docker` | Docker information → `inventory/containers` |
| [~] | GET | `/inventory/runtimes/{serverId}/containers` | Container inventory → `inventory/containers` |
| [~] | GET | `/inventory/runtimes/{serverId}/images` | Image inventory → `inventory/images` |
| [~] | GET | `/inventory/runtimes/{serverId}/networks` | Docker network inventory → `inventory/docker-networks` |
| [~] | GET | `/inventory/runtimes/{serverId}/volumes` | Docker volume inventory → `inventory/volumes` |
| [~] | GET | `/inventory/runtimes/{serverId}/containerd` | containerd information → `inventory/containerd` |
| [~] | GET | `/inventory/runtimes/{serverId}/podman` | Podman information → `inventory/podman` |

## F. Kubernetes discovery

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/inventory/kubernetes/clusters` | Discovered clusters → `GET /api/v1/server-deployment/servers/{id}/inventory/kubernetes-cluster (one per server)` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}` | Cluster information → `GET /api/v1/server-deployment/servers/{id}/inventory/kubernetes-cluster` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/nodes` | Nodes → `inventory/kubernetes-nodes` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/namespaces` | Namespaces → `inventory/kubernetes-namespaces` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/pods` | Pods → `inventory/kubernetes-pods` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/deployments` | Deployments → `inventory/kubernetes-deployments` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/services` | Services → `inventory/kubernetes-services` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/ingresses` | Ingresses → `inventory/kubernetes-ingresses` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/events` | Kubernetes events → `inventory/kubernetes-events` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/storage` | Storage resources → `inventory/kubernetes-storage` |
| [~] | GET | `/inventory/kubernetes/clusters/{clusterId}/network-policies` | Network policies → `inventory/kubernetes-network-policies` |

## G. Application and service discovery

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/inventory/applications` | Discovered applications → `GET /api/v1/server-deployment/servers/{id}/applications` |
| [~] | GET | `/inventory/applications/{applicationId}` | Application details → `GET /api/v1/server-deployment/servers/{id}/applications/{appId}` |
| [~] | GET | `/inventory/applications/{applicationId}/processes` | Application processes → `GET /api/v1/server-deployment/servers/{id}/applications/{appId}/processes` |
| [~] | GET | `/inventory/applications/{applicationId}/dependencies` | Detected dependencies → `GET /api/v1/server-deployment/servers/{id}/applications/{appId}/dependencies` (from the `connections` discovery section) |
| [~] | GET | `/inventory/applications/{applicationId}/ports` | Application ports → `GET /api/v1/server-deployment/servers/{id}/applications/{appId}/ports` |
| [~] | GET | `/inventory/applications/{applicationId}/log-sources` | Discovered log sources → `GET /api/v1/server-deployment/servers/{id}/applications/{appId}/log-sources` |
| [~] | GET | `/inventory/applications/{applicationId}/health-checks` | Available health checks |
| [~] | POST | `/inventory/applications/{applicationId}/health-checks` | Configure health check |
| [~] | GET | `/inventory/applications/{applicationId}/technology` | Runtime and framework detection → `GET /api/v1/server-deployment/servers/{id}/applications/{appId}/technology` |

## H. Monitoring plan management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | POST | `/monitoring-plans/generate` | Generate plan from discovery → `POST /api/v1/server-deployment/monitoring-plans/generate` |
| [~] | GET | `/monitoring-plans` | List plans → `GET /api/v1/server-deployment/monitoring-plans` |
| [~] | GET | `/monitoring-plans/{planId}` | Plan details → `GET /api/v1/server-deployment/monitoring-plans/{id}` |
| [~] | PATCH | `/monitoring-plans/{planId}` | Modify plan → `PATCH /api/v1/server-deployment/monitoring-plans/{id}` |
| [~] | POST | `/monitoring-plans/{planId}/validate` | Validate requirements → `POST /api/v1/server-deployment/monitoring-plans/{id}/validate` |
| [~] | POST | `/monitoring-plans/{planId}/approve` | Approve installation → `POST /api/v1/server-deployment/monitoring-plans/{id}/approve` |
| [~] | POST | `/monitoring-plans/{planId}/reject` | Reject plan → `POST /api/v1/server-deployment/monitoring-plans/{id}/reject` |
| [~] | POST | `/monitoring-plans/{planId}/execute` | Execute approved plan → `POST /api/v1/server-deployment/monitoring-plans/{id}/execute` |
| [~] | GET | `/monitoring-plans/{planId}/execution` | Installation progress → `GET /api/v1/server-deployment/monitoring-plans/{id}/execution` |
| [~] | POST | `/monitoring-plans/{planId}/rollback` | Revert managed changes → `POST /api/v1/server-deployment/monitoring-plans/{id}/rollback` |

## I. Agent management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/agents` | List agents → `GET /api/v1/server-deployment/agents` |
| [~] | GET | `/agents/{agentId}` | Agent details → `GET /api/v1/server-deployment/agents/{id}` |
| [~] | POST | `/agents/enrollment-tokens` | Generate enrollment token → `POST /api/v1/server-deployment/agents/enrollment-tokens` |
| [~] | POST | `/agents/register` | Agent registration → `POST /api/v1/server-deployment/agents/register` |
| [~] | GET | `/agents/{agentId}/health` | Agent health → `GET /api/v1/server-deployment/agents/{id}/health` |
| [~] | GET | `/agents/{agentId}/version` | Agent version → `GET /api/v1/server-deployment/agents/{id}/version` |
| [~] | POST | `/agents/{agentId}/upgrade` | Upgrade agent → `POST /api/v1/server-deployment/agents/{id}/upgrade` |
| [~] | POST | `/agents/{agentId}/restart` | Restart agent → `POST /api/v1/server-deployment/agents/{id}/restart` |
| [~] | POST | `/agents/{agentId}/config` | Update agent configuration → `POST /api/v1/server-deployment/agents/{id}/config` |
| [~] | GET | `/agents/{agentId}/config` | Read agent configuration → `GET /api/v1/server-deployment/agents/{id}/config` |
| [~] | POST | `/agents/{agentId}/uninstall` | Uninstall agent → `POST /api/v1/server-deployment/agents/{id}/uninstall` |
| [~] | POST | `/agents/{agentId}/revoke` | Revoke agent identity → `POST /api/v1/server-deployment/agents/{id}/revoke` |

## J. Collector management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/collectors` | List collectors → `GET /api/v1/server-deployment/collectors` |
| [~] | GET | `/collectors/{collectorId}` | Collector details → `GET /api/v1/server-deployment/collectors/{id}` |
| [~] | POST | `/collectors` | Register collector → `POST /api/v1/server-deployment/collectors` |
| [~] | GET | `/collectors/{collectorId}/status` | Collection status → `GET /api/v1/server-deployment/collectors/{id}/status` |
| [~] | POST | `/collectors/{collectorId}/configure` | Configure collection → `POST /api/v1/server-deployment/collectors/{id}/configure` |
| [~] | GET | `/collectors/{collectorId}/config` | Get collection configuration → `GET /api/v1/server-deployment/collectors/{id}/config` |
| [~] | POST | `/collectors/{collectorId}/validate` | Validate configuration → `POST /api/v1/server-deployment/collectors/{id}/validate` |
| [~] | POST | `/collectors/{collectorId}/restart` | Restart collector → `POST /api/v1/server-deployment/collectors/{id}/restart` |
| [~] | GET | `/collectors/{collectorId}/targets` | Monitored targets → `GET /api/v1/server-deployment/collectors/{id}/targets` |
| [~] | GET | `/collectors/{collectorId}/errors` | Collector errors → `GET /api/v1/server-deployment/collectors/{id}/errors` |

## K. Log management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/observability/logs` | Search logs → `GET /api/v1/observability/logs` |
| [~] | POST | `/observability/logs/query` | Advanced log query → `GET /api/v1/monitoring/sources/loki/query` |
| [~] | GET | `/observability/logs/tail` | Live log stream |
| [~] | GET | `/observability/logs/sources` | Log source inventory → `GET /api/v1/monitoring/sources/loki/series` |
| [~] | GET | `/observability/logs/sources/{sourceId}` | Log source details |
| [~] | POST | `/observability/logs/sources` | Register log source |
| [~] | PATCH | `/observability/logs/sources/{sourceId}` | Update source |
| [~] | DELETE | `/observability/logs/sources/{sourceId}` | Remove source |
| [~] | GET | `/observability/logs/labels` | Available labels → `GET /api/v1/monitoring/sources/loki/labels` |
| [~] | GET | `/observability/logs/fields` | Discover log fields → `GET /api/v1/observability/logs/fields` (new, needs wiring) |
| [~] | GET | `/observability/logs/errors` | Error log search → `GET /api/v1/observability/logs?level=ERROR` |

## L. Metrics management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/observability/metrics/catalog` | Available metrics → `GET /api/v1/observability/metrics/catalog` (new, needs wiring) |
| [~] | GET | `/observability/metrics/query` | Instant metric query → `POST /api/v1/monitoring/query` (named metrics only) |
| [~] | POST | `/observability/metrics/query` | Complex metric query → `POST /api/v1/monitoring/query` (named metrics only) |
| [~] | POST | `/observability/metrics/query-range` | Historical metrics → `POST /api/v1/monitoring/query` (named metrics only) |
| [~] | GET | `/observability/metrics/targets` | Scrape targets → `GET /api/v1/monitoring/targets` |
| [~] | GET | `/observability/metrics/targets/{targetId}` | Target details → `GET /api/v1/observability/metrics/targets/{targetId}` (new) |
| [~] | GET | `/observability/metrics/health` | Metrics collection health → `GET /api/v1/monitoring/integrations/prometheus/health` |
| [~] | GET | `/observability/metrics/coverage` | Monitoring coverage |
| [~] | GET | `/observability/metrics/recording-rules` | Recording rules → `GET /api/v1/observability/metrics/recording-rules` (new, needs wiring) |
| [~] | GET | `/observability/metrics/available-labels` | Metric labels → `GET /api/v1/observability/metrics/available-labels` (new, needs wiring) |

## M. Network monitoring

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/observability/network/interfaces` | Interface inventory → `GET /api/v1/monitoring/networks` |
| [~] | GET | `/observability/network/interfaces/{id}/metrics` | Interface traffic → `GET /api/v1/monitoring/networks/{id}/metrics` |
| [~] | GET | `/observability/network/connections` | Connection inventory |
| [~] | GET | `/observability/network/ports` | Listening ports → `server-deployment inventory/ports` |
| [~] | GET | `/observability/network/dns` | DNS checks → `GET /api/v1/observability/network/dns` (new, needs wiring) |
| [~] | GET | `/observability/network/probes` | Connectivity probes → `GET /api/v1/observability/network/probes` (new, needs wiring) |
| [~] | POST | `/observability/network/probes` | Create probe → `POST /api/v1/observability/network/probes` (saved as a health check; the GET list reads Prometheus and does not show it) |
| [ ] | GET | `/observability/network/flows` | Network flow data (blocked: Hubble Relay is gRPC; needs github.com/cilium/cilium/api/v1/observer, and adding it needs go commands) |
| [~] | GET | `/observability/network/errors` | Network errors and drops → `GET /api/v1/observability/network/errors` (new, needs wiring) |
| [~] | GET | `/observability/network/latency` | Network latency → `GET /api/v1/observability/network/latency` (new, needs wiring) |
| [~] | GET | `/observability/network/routes` | Route information → `server-deployment inventory/routes` |

## N. Health and availability

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/health-monitoring/overview` | Overall infrastructure health → `GET /api/v1/monitoring/overview` |
| [~] | GET | `/health-monitoring/servers/{id}` | Server health |
| [~] | GET | `/health-monitoring/services/{id}` | Application health |
| [~] | GET | `/health-monitoring/containers/{id}` | Container health → `GET /api/v1/docker/hosts/{hostId}/containers/{id}` |
| [~] | GET | `/health-monitoring/clusters/{id}` | Cluster health → `GET /api/v1/clusters/{clusterId}/health` |
| [~] | GET | `/health-monitoring/dependencies/{id}` | Dependency health |
| [~] | GET | `/health-monitoring/checks` | Health check inventory |
| [~] | POST | `/health-monitoring/checks` | Create health check |
| [~] | PATCH | `/health-monitoring/checks/{id}` | Update health check |
| [~] | GET | `/health-monitoring/checks/{id}/results` | Check history |

## O. Alerts and incidents

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/alerts` | List alerts → `GET /api/v1/monitoring/alerts` |
| [~] | GET | `/alerts/{alertId}` | Alert details → `GET /api/v1/monitoring/alerts/{id}` |
| [~] | GET | `/alerts/rules` | Alert rules → `GET /api/v1/alerts/rules` (new, needs wiring) |
| [~] | POST | `/alerts/rules` | Create rule |
| [~] | PATCH | `/alerts/rules/{ruleId}` | Update rule |
| [~] | DELETE | `/alerts/rules/{ruleId}` | Delete rule |
| [~] | POST | `/alerts/{alertId}/acknowledge` | Acknowledge → `POST /api/v1/monitoring/alerts/{id}/acknowledge` |
| [~] | POST | `/alerts/{alertId}/silence` | Silence → `POST /api/v1/monitoring/alerts/{id}/silence` |
| [~] | GET | `/incidents` | List incidents → `GET /api/v1/incidents` |
| [~] | GET | `/incidents/{incidentId}` | Incident details → `GET /api/v1/incidents/{incidentId}` (new) |
| [~] | POST | `/incidents` | Create incident |
| [~] | PATCH | `/incidents/{incidentId}` | Update incident |
| [~] | POST | `/incidents/{incidentId}/resolve` | Resolve incident → `POST /api/v1/incidents:resolve` |
| [~] | GET | `/incidents/{incidentId}/timeline` | Incident timeline → `GET /api/v1/incidents/{incidentId}/timeline` (new) |

## P. Diagnostic and troubleshooting engine

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | POST | `/diagnostics/investigate` | Start investigation |
| [~] | GET | `/diagnostics/investigations` | List investigations |
| [~] | GET | `/diagnostics/investigations/{id}` | Investigation results |
| [~] | GET | `/diagnostics/investigations/{id}/evidence` | Supporting evidence |
| [~] | GET | `/diagnostics/investigations/{id}/timeline` | Correlated events |
| [~] | GET | `/diagnostics/investigations/{id}/recommendations` | Suggested actions |
| [~] | POST | `/diagnostics/investigations/{id}/feedback` | Record developer feedback |
| [~] | POST | `/diagnostics/investigations/{id}/recheck` | Re-run checks |
| [~] | GET | `/diagnostics/root-causes` | Root-cause findings |
| [~] | GET | `/diagnostics/dependencies/{id}/impact` | Dependency impact |

## Q. Monitoring integrations and coverage

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/monitoring/integrations` | Available integrations → `GET /api/v1/monitoring/integrations` |
| [~] | GET | `/monitoring/integrations/{id}` | Integration details → `GET /api/v1/monitoring/connections/{source}` |
| [~] | GET | `/monitoring/integrations/{id}/status` | Integration health → `GET /api/v1/monitoring/integrations/{id}/health` |
| [~] | GET | `/monitoring/coverage` | Overall coverage |
| [~] | GET | `/monitoring/coverage/{serverId}` | Server coverage |
| [~] | GET | `/monitoring/recommendations` | Missing integrations |
| [~] | GET | `/monitoring/data-retention` | Retention policies → `GET /api/v1/monitoring/data-retention` (new, Prometheus only) |
| [~] | PATCH | `/monitoring/data-retention` | Update retention |

## R. Audit and operational history

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/audit/external-servers/{serverId}` | Server audit history → `GET /api/v1/server-deployment/servers/{id}/activity` |
| [~] | GET | `/audit/discovery/{jobId}` | Discovery audit → `GET /api/v1/server-deployment/servers/{id}/discovery/jobs/{jobId}/audit` |
| [~] | GET | `/audit/agent-actions/{agentId}` | Agent activity → `GET /api/v1/server-deployment/agents/{id}/audit` |
| [~] | GET | `/audit/collector-actions/{collectorId}` | Collector activity → `GET /api/v1/server-deployment/collectors/{id}/audit` |
| [~] | GET | `/audit/remote-commands` | Remote command history → `GET /api/v1/server-deployment/audit/remote-commands` |
| [~] | GET | `/audit/monitoring-changes` | Configuration changes → `GET /api/v1/server-deployment/audit/monitoring-changes` |

## Distributed tracing

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/observability/traces` | Search traces → `GET /api/v1/observability/traces` (new, needs wiring) |
| [~] | GET | `/observability/traces/{traceId}` | Trace details → `GET /api/v1/observability/traces/{traceId}` |
| [~] | GET | `/observability/traces/{traceId}/spans` | Trace spans → `GET /api/v1/observability/traces/{traceId}` |
| [~] | GET | `/observability/traces/services` | Services seen in traces → `GET /api/v1/observability/traces/services` (new, needs wiring) |
| [~] | GET | `/observability/traces/dependencies` | Trace-derived dependencies → `GET /api/v1/clusters/{clusterId}/mesh/observability/topology` (mesh only) |

## Dashboards

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/dashboards` | List dashboards → `GET /api/v1/monitoring/dashboards` |
| [~] | POST | `/dashboards` | Create dashboard |
| [~] | GET | `/dashboards/{id}` | Dashboard details → `GET /api/v1/dashboards/{id}` (new, needs wiring) |
| [~] | PATCH | `/dashboards/{id}` | Update dashboard |
| [~] | DELETE | `/dashboards/{id}` | Delete dashboard |
| [~] | POST | `/dashboards/{id}/duplicate` | Duplicate dashboard |

## SLO management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/slos` | List SLOs → `GET /api/v1/slo-management/slos` |
| [~] | POST | `/slos` | Create SLO → `POST /api/v1/slo-management/slos` |
| [~] | GET | `/slos/{id}` | SLO details → `GET /api/v1/slo-management/slos/{sloId}` |
| [~] | PATCH | `/slos/{id}` | Update SLO |
| [~] | GET | `/slos/{id}/history` | Historical performance → `GET /api/v1/slo-management/slos/{sloId}/history` (new) |
| [~] | GET | `/slos/{id}/error-budget` | Error budget status → `GET /api/v1/slo-management/slos/{sloId}/error-budget` (new) |

## Background job management

| Status | Method | Endpoint | Purpose |
|---|---|---|---|
| [~] | GET | `/jobs` | List background jobs → `GET /api/v1/server-deployment/jobs` |
| [~] | GET | `/jobs/{id}` | Job details → `GET /api/v1/server-deployment/jobs/{id}` |
| [~] | GET | `/jobs/{id}/events` | Execution events → `GET /api/v1/server-deployment/jobs/{id}/events` |
| [~] | GET | `/jobs/{id}/logs` | Job execution logs → `GET /api/v1/server-deployment/jobs/{id}/logs` |
| [~] | POST | `/jobs/{id}/cancel` | Cancel job → `POST /api/v1/server-deployment/jobs/{id}/cancel` |
| [~] | POST | `/jobs/{id}/retry` | Retry job → `POST /api/v1/server-deployment/jobs/{id}/retry` |
