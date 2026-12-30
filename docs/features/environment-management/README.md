# Environment Management (`environment-management`)

Provisions, adopts, audits, promotes, and retires GCP environments, ephemeral PR previews, cross-environment VPC-SC flows, and app environment variables/config.
Runs fail-closed on PostgreSQL (`environment_management` schema, role `svc_environment_management`), with Cloud Control Plane, Git host, and Cloud Build HTTP adapters.

## Wired Status

- **Module:** `environmentmanagement.BuildModule` wired in `src/app/compose.go:356` (`EnvironmentMgmtModule`), mounted by `EnvironmentManagementRouter`.
- **Authz & Idempotency:** Asks `authz` capability (fail-closed); `middleware.RequireTenantScope` wraps registry routes (`environment-management.router.go:90-102`); unsafe methods require `Idempotency-Key`.
- **Bridges:** `EnvCostBridge` (`env__cost.bridge.go`), `EnvImageSecurityBridge` (`env__imagesecurity.bridge.go`), `EnvAppSecretsBridge` (`env__secrets.bridge.go`), and post-build `OrchestratorAppLookupBridge` (`compose.go:413`). Exposes `EnvironmentBridgeProvider.CountTenantProjects`.
- **Lifecycles:** `preview-reaper` (60s ticker + `drift_interval_seconds`, `db.Exclusive` lock) and `messaging.NewOutboxRelay` with `adapters.OutboxSink` (`environment-management.module.go:383`).
- **Tables (17 in `environment_management`):** `tenant_projects`, `project_onboarding_transitions`, `env_classes`, `env_types`, `environments`, `ephemeral_previews`, `cross_env_flows`, `promotions`, `access_requests`, `retired_project_ids`, `operation_ledger`, `outbox`, `processed_events`, `cidr_allocations`, `edge_settings`, `app_env_states`, `app_env_variables` (plus `platform.idempotency_record` in `platform`).
- **Key Routes:** `/api/v1/projects{,:initialize}`, `/v1/{env-classes,env-types,environments,environments:plan,environments/bootstrap:gcp,previews,flows,promotions,preview-edge-settings}`, and `/api/v1/apps/{appId}/environments/{environment}/{variables,variables/{key},variables/rotate,config}`.

## Which Doc to Read

| Goal | Read | Notes |
| --- | --- | --- |
| Code-verified architecture, sequences, state machines, ER | [diagrams-code-verified.md](./diagrams-code-verified.md) | **Canonical diagram set** (Sections 12–20) |
| Earlier conceptual & PR-hardening diagrams (`#128`–`#150`) | [diagrams.md](./diagrams.md) | **Archival / pre-audit** (Sections 1–11); see banner |
| Failure codes, recovery runbooks, audit gaps (`FC-EM-01..26`) | [failure-cases.md](./failure-cases.md) | Includes updated open vs closed status |
| REST API surface & GCP curl reference | [api-reference.md](./api-reference.md) | Includes addendum for app-env & edge-settings routes |
| ADRs (`ADR-001`..`ADR-014`) | [adr.md](./adr.md) | Consolidation + `2026-12-09` addendum |
| Product design, open doubts, lifecycle overview | [overview.md](./overview.md) | Long-form design baseline (`2026-11-28`) |
| Invariants (`EM-*`) & edge cases (`EC-E*`) | [invariants-and-edge-cases.md](./invariants-and-edge-cases.md) | Normative rules & edge scenarios |
| Terraform integration & IAM permissions | [iac-and-permissions.md](./iac-and-permissions.md) | Least-privilege roles & backend setup |
| SLIs, alerts, drift/stuck runbooks, go-live gates | [production-runbook.md](./production-runbook.md) | Operational checklist |

## Top Verified Caveats & Open Gaps

- **Unused SLA config keys (`FC-EM-23`):** `env_ready_static_seconds`, `env_ready_preview_seconds`, `adopt_sla_seconds`, and `env_stuck_seconds` are parsed (`config.go:372-375`) but have zero runtime consumers.
- **Unwired kill switches (`FC-EM-20`):** `SetDisabled` exists on `ControlPlaneHTTPAdapter`, `GCPHTTPProvisionerAdapter`, `EnvCostBridge`, and `EnvImageSecurityBridge`, with zero production callers in `src/`.
- **Caller-asserted rollout status (`FC-EM-22`):** `ExecutePromotionRollout` still takes `req.Failed` directly from the request body (`environment-management.registry.handler.go:768`).
- **Event name drift (`FC-EM-25`):** `context.yml:30` declares `environment-management.drift.detected.v1`, while code emits `environment-management.terraform.drift_detected.v1` (`environment-management.registry.service.go:1942`).
- **Resolved since `2026-12-09`:** Strict RLS + GUC alignment (`20261209140000`, `20261221101500`), `RequireTenantScope` middleware, `BindPrincipalActor`, `handleListEnvironments` tenant scoping, and `messaging.NewOutboxRelay` / `OutboxSink`.
