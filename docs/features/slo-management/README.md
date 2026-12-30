# `slo-management`

Tenant-scoped SLI/SLO definitions, Prometheus burn-rate evaluation, deployment error-budget freeze gates, overrides, and monthly scorecards.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/slo-management/context.yml`) |
| **Schema / RLS** | `slo_management` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 2 (`src/features/slo-management/database/migrations/`) |
| **OpenAPI paths** | 10 (`src/api/contracts/openapi/slo-management/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `orchestrator__governance.bridge.go`, `orchestrator__slo.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/slo-management/`) |

## Docs

- [`overview.md`](overview.md) — SLI measurement and error-budget governance decision trees
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/slo-management/` (29 Go files, 10 tests; 7 produced events; roles: `svc_slo_management`, `cdc_slo_management`)
