# `disaster-recovery`

Tenant-scoped disaster recovery control plane covering failover orchestration, backup/restore workflows, and DR fencing guards.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/disaster-recovery/context.yml`) |
| **Schema / RLS** | `disaster_recovery` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 8 (`src/features/disaster-recovery/database/migrations/`) |
| **OpenAPI paths** | 20 (`src/api/contracts/openapi/disaster-recovery/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `deployment__dr.bridge.go`, `orchestrator__governance.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/disaster-recovery/`) |

## Docs

- [`overview.md`](overview.md) — DR architecture overview and decision trees
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations
- [`developer-configuration-guide.md`](developer-configuration-guide.md) — control-plane developer configuration guide

## Source

- Backend: `src/features/disaster-recovery/` (19 Go files, 7 tests; roles: `svc_disaster_recovery`, `svc_outbox_relay`)
