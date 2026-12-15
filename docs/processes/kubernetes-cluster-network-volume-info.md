# Kubernetes cluster, network and volume information

Status: built, not compiled or run (no builds allowed during this change). Every config value below is a proposal awaiting approval.

## Where it lives

Extends `kubernetes-workload-provisioning` (it already owns the cluster client, the namespace and quota creation, and the workload rows). New files carry `.cluster-info.` in their name. No new feature, no migration, no cross-feature import. The existing inventory endpoint `GET /api/v1/deployments/workloads` (deployment-orchestrator, read only here) stays as is.

| Layer | File |
| --- | --- |
| types, constants, parameters | `internal/contracts/...cluster-info.types.go` |
| ports | `internal/infrastructure/ports/...cluster-info.port.go` (`ClusterReadPort`, `ClusterWritePort`, `ClusterAuditPort`) |
| adapters | `internal/infrastructure/adapters/...cluster-info.{core,cluster,network,volume,workload,create,audit}.adapter.go` |
| rules (pure) | `internal/domain/rules/...cluster-info.rules.go` |
| service | `internal/service/...cluster-info.service.go`, `...cluster-info.create.service.go` |
| REST | `internal/api/rest/v1/...cluster-info.{rest.handler,create.rest.handler,router}.go` |
| wiring | `kubernetes-workload-provisioning.cluster-info.wiring.go` |

The adapter uses the existing `KubernetesClient` (`Clientset()` plus the resilience executor), the same pattern as the deployment-orchestrator inventory adapter, so no new infra client methods were added.

## Endpoints

All under `/api/v1/cluster`, GET unless noted, RBAC `infrastructure:read` (POST needs `infrastructure:write` and `Idempotency-Key`). Cursor pagination, `ETag`, `Cache-Control: no-store`, Problem Details.

overview, nodes, namespaces (GET, POST), network/services, network/ingresses, network/policies, volumes/claims (GET, POST), volumes/persistent-volumes, volumes/storage-classes, workloads (`kind`), pods, autoscalers, events, apps/footprint (`runId` or `service`, optional `namespace`).

## Tenancy and security

- Tenant comes from the verified principal only. A namespace belongs to a tenant when it carries the label `kubernetes.cluster_info.tenant_label_key` (default `app.kubernetes.io/part-of`, the label `kubernetes-workload-provisioning` already stamps) equal to the tenant id. The label is selected server side; unlabelled namespaces are never shown (fail closed). Namespaces created only by deployment-orchestrator carry no such label today and stay invisible until labelled.
- A namespace outside the tenant set is answered 404. Persistent volumes are shown only when their claim is in a visible namespace. Nodes and storage classes are cluster wide platform facts and are shown to any caller with read permission.
- Never read: secrets and configmaps (only the NAMES of mounted ones, from pod specs). TLS secret name only. Event messages are redacted for secret-like text and cut to `event_message_max_len`; label values are cut to `label_value_max_len`, at most 20 labels.
- Cluster credentials: kubeconfig or in-cluster service account. Needs get/list on nodes, namespaces, services, endpointslices, ingresses, networkpolicies, persistentvolumeclaims, persistentvolumes, storageclasses, pods, events, deployments, statefulsets, daemonsets, jobs, cronjobs, horizontalpodautoscalers, resourcequotas, limitranges; create on namespaces, resourcequotas, persistentvolumeclaims, delete on namespaces (rollback of a failed quota create). No access to secrets or configmaps is needed.

## Bounds, cache, degradation

`max_items` per list call and per response, `timeout_seconds` per call, in-memory cache per tenant and view with `cache_ttl_seconds` (cleared for the tenant after a create), `cache_max_entries`. Kill switch `kubernetes.cluster_info.enabled`; when off or the cluster cannot be read the answer is 503 `DEPENDENCY_UNAVAILABLE`. A list where only some namespaces failed returns `partial: true`; `truncated: true` when a bound was hit. Overview returns `identity.reachable=false, partial=true` (HTTP 200) instead of failing.

## Where is my app

`GET /api/v1/cluster/apps/footprint?runId=...` matches workloads whose annotation `kubernetes.cluster_info.deploy_run_annotation` equals the run id; `?service=...&namespace=...` matches the label `app.kubernetes.io/name`. Pods are matched by owner name prefix, services by selector subset of the workload labels, claims by the workload's PVC volumes, ingresses by backend service, autoscalers by target, warning events by object name. No cross-feature call was needed, so no bridge exists: the link to the deploy run is data (an annotation) written by deployment-orchestrator.

The rollout stamps today: labels `app.kubernetes.io/name`, `app.kubernetes.io/managed-by`, `idp.platform/tenant`, `idp.platform/environment`; annotations `idp.platform/repository-id`, `idp.platform/ref`, `idp.platform/commit-sha`. Missing and required by deployment-orchestrator for run-id lookup: annotation `idp.platform/deploy-run-id` on the Deployment (and its pod template). Also the namespace it deploys into must carry the tenant label above.

## Create operations

POST namespace (`name`, optional `quotaPreset` from `quota_presets`) and POST claim (`namespace`, `name`, `size`, `storageClass` from the cluster's storage classes, `accessMode` from `access_modes`, size at most `pvc_max_gi`). Flow: validate, server-side dry run, apply, audit log line, cache cleared. `?dryRun=true` stops after the dry run and answers 200. A quota failure after the namespace was created deletes that namespace again.

## Not built

Node usage (needs metrics API client), Gateway API routes and certificate expiry (clients exist under `src/infra/clients/gateway` and `certificates` but are not wired to reads), volume snapshots, create service/ingress/network policy, audit through `platform-audit-trail` (log adapter only), unified `openapi/v1.yaml` entries (per-feature spec done).
