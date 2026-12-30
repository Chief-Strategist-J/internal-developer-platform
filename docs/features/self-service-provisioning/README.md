# `self-service-provisioning`

Tenant-scoped cloud resource provisioning, reservations, approvals, governance checks, GCP connections, and cluster registry APIs.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/self-service-provisioning/context.yml`) |
| **Schema / RLS** | `self_service_provisioning` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 9 (`src/features/self-service-provisioning/database/migrations/`) |
| **OpenAPI paths** | 45 (`src/api/contracts/openapi/self-service-provisioning/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `orchestrator__governance.bridge.go`, `workload__cluster.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/self-service-provisioning/`) |

## Docs

- [`overview.md`](overview.md) — provisioning overview, invariants, and edge cases
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/self-service-provisioning/` (41 Go files, 9 tests; role: `svc_self_service_provisioning`)

## Key Caveat / Drift Note

`context.yml` places `schema: self_service_provisioning` at top level instead of under `persistence:`. `overview.md` opens with historical review prose on idempotent resource acquisition.
