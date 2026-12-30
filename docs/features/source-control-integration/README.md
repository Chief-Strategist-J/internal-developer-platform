# `source-control-integration`

Tenant-scoped registry for Git host connections, repositories, branches/commits, webhooks, CI bindings, workflow runs, and local Git execution.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/source-control-integration/context.yml`) |
| **Schema / RLS** | `source_control_integration` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 5 (`src/features/source-control-integration/database/migrations/`) |
| **OpenAPI paths** | 55 (`src/api/contracts/openapi/source-control-integration/v1/openapi.yaml`) |
| **Bridges / Wiring** | `compose.go`, `compose_messaging.go`, `compose_server_deployment.go`, `compose_source_control.go`; 5 bridges (`iac__source_control`, `orchestrator__docker`, `orchestrator__sourcebuild`, `server_deployment`, `source_control__secrets`) |
| **UI module** | `yes` (`typescript-modules/src/features/source-control-integration/`) |

## Docs

- [`overview.md`](overview.md) — problem statement and design overview (status header updated from stale `PROPOSED`)
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations
- [`business-logic.md`](business-logic.md) — portal frontend behavior and contract rules

## Source

- Backend: `src/features/source-control-integration/` (61 Go files, 24 tests; 26 produced events; roles: `svc_source_control_integration`, `svc_source_control_integration_relay`)
