# OpenAPI Changelog

## [Unreleased]
### Removed
- identity-integration (breaking): `GET /api/v1/identity/oidc/callback`.
### Changed
- identity-integration (breaking): `POST /api/v1/identity/oidc/callback` no longer accepts `expectedNonce` or `rawIdToken`; the response adds `idToken` and the operation adds 422.
### Added
- deployment-orchestrator: `GET /api/v1/deployment-approvals`, `POST /api/v1/deployments/{id}/approve` and `/reject`; application deployment status adds `AWAITING_APPROVAL` and `REJECTED`. Environments with `requiresApproval` now accept a deploy (202) instead of refusing it with `APPROVAL_UNAVAILABLE`.
- mesh: `/clusters/{clusterId}/mesh` overview, status, version, capabilities, control plane, namespaces, workloads, services, topology, namespace validate/enroll/unenroll and per-service reads (20 operations).
- routing: gateways, virtual services, destination rules, service entries, egress gateways, app traffic policy, per-cluster `delivery-settings` and `/network-changes` (59 operations), plus PlatformAdmin `/routing/platform-settings` and `/routing/git-hosts` (5 operations).
- service-catalog: `/domains` with verify, DNS records, gateway attachment and certificate status (13 operations).
- service-catalog: `/domains` responses carry an optional `verification` object (the TXT record to publish).
- service-catalog: added GET and PUT /api/v1/dns-settings, and the DNS record state PENDING_CONFIRMATION.
- deployment-strategies: `/apps/{appId}/rollouts` with status, metrics, events, traffic and lifecycle actions (12 operations).
- centralized-observability: `/clusters/{clusterId}/mesh/observability/*` and `/mesh/services/{id}/metrics|traces|logs` (14 operations).
- deployment-orchestrator: optional `network` block on `POST /apps/{appId}/deployments`.
- infrastructure-as-code: `GET /api/v1/cloud-connections/trust-setup`; cloud connections accept providers `AZURE` and `HTTP` and report 422 when the provider refuses a validation.
- infrastructure-as-code: approvals (`GET /api/v1/cloud-connection-approvals`, `POST /api/v1/cloud-connections/{connectionId}/approve`) and allowed hosts (`/api/v1/cloud-connector-hosts`). Connections add `createdBy`, `changedBy`, `approvedBy`, `approvedAt`, `allowedPrivateCidr`; trust setup adds `httpAllowedPrivateCidrs`, `secretPathPrefix`. AWS, GCP and AZURE connections are unusable until approved; `externalIdReference` can no longer be patched.
### Changed
- infrastructure-as-code (breaking): new AWS connections use `WEB_IDENTITY_FEDERATION`; `ASSUME_ROLE` rows stay readable but cannot be validated. Connection status values are documented as `CONNECTED` and `INVALID`.

## [1.4.0] - 2026-12-16
### Added
- kubernetes-workload-provisioning: `GET|PUT|DELETE /docker/settings` (per-tenant Docker overrides of request/pull timeout, log tail and label keys within server ceilings; effective values with source; allow-lists stay server-only).
- Docker application deployment and management API (100 operations, all under `/api/v1`, additive; also mirrored in `v1.yaml`). One runtime-agnostic `ApplicationDeployment` model with a discriminated `deploymentTarget` (`DOCKER` | `KUBERNETES`) and a discriminated `strategy`; secret values are write-only and never returned; volumes are never deleted without an explicit `volumeDeletionApprovalId`; long-running actions return 202 with an `AsyncOperation`.
- kubernetes-workload-provisioning: `/docker/hosts` (register, connect, info, version, stats, events), `/docker/hosts/{hostId}/containers|networks|volumes|images` (lifecycle, logs, stats, top, inspect, pull, remove).
- image-security: `/registries` (CRUD, test) and `/images`.
- deployment-orchestrator: `/apps` (register, overview, activity, configuration, storage, environments), `/apps/{appId}/builds` and `/builds/{buildId}` (logs, cancel, retry, artifacts), `/apps/{appId}/deployments` and `/deployments/{id}/status|logs|events|diff|cancel`, `/compose/projects` (deploy, up, down, restart, validate, services, logs, config).
- environment-management: `/apps/{appId}/environments/{environment}/variables` (replace, delete, rotate) and `/config`.
- service-catalog: `/apps/{appId}/domains` (CRUD, verify, SSL issue, read, renew).
- centralized-observability: `/apps/{appId}/health|metrics|logs|alerts` and `/docker/hosts/{hostId}/metrics`.
- incident-management: `/apps/{appId}/incidents`.
- Reused, not redefined: `GET /api/v1/deployments/{id}` and `POST /api/v1/deployments/{id}/rollback` (same `drun_` id; the rollback description now states it restores the image and runtime configuration but not database migrations), `/api/v1/source-control/...` for repository, branch, commit and Dockerfile data, `/api/v1/incidents`, `/api/v1/audit/events`, `/api/v1/image-security/scans:*`.
- Data contracts: `json-schema/common`, and one schema bundle per feature (`application-deployment`, `compose`, `registry-image`, `app-configuration`, `docker-runtime`, `app-domain`, `app-observability`, `app-incident`). Events: 26 channels registered in `asyncapi/v1.yaml`.

## [1.3.0] - 2026-11-29
### Added
- `POST /api/v1/cost-allocation/runs`, `GET /api/v1/cost-allocation/runs/{id}`, `POST /api/v1/cost-allocation/runs/{id}:replay`, `POST /api/v1/cost-allocation/runs/{id}:publish`: replayable cost allocation runs and gated statement publication (CA-01..CA-15). Money is integer minor units as strings.

## [1.2.0] - 2026-11-28
### Added
- `POST /api/v1/autoscaling/plans:evaluate`: Evaluates a scaling plan against autoscaling invariants AS-INV-01..15 and returns every violation. 64-bit quantities are string-serialized; tenant comes from `x-tenant-id` only. Covers AS-INV-01..23 (adds scale-to-zero safety and ingestion signal/dead-letter rules; surge and canary pods count toward the ceilings chain; tier floors apply only in production) including database connection ceiling, governed DB scaling, storage bounds, Kafka partition capping, Pub/Sub consumer floor and transaction-pooler compatibility.

## [1.1.0] - 2026-11-23
### Added
- `POST /api/v1/regimes`: Endpoint to register and activate tenant compliance regime policies covering B-1 (Jurisdiction, Retention >= 30, Data Residency, KMS Key Custody), B-2 (RTO/RPO limits), B-3 (GKE Standard/Autopilot cluster mode and region fleet counts), and B-4 (Tenancy isolation mode).
- `GET /api/v1/regimes/active`: Endpoint to fetch the active platform regime policy for a given tenant ID with platform fallback.

