# `cost-allocation`

Tenant-scoped FinOps feature for showback, chargeback statements, budgets, and billing-account management.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/cost-allocation/context.yml`) |
| **Schema / RLS** | `cost_allocation` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 5 (`src/features/cost-allocation/database/migrations/`) |
| **OpenAPI paths** | 13 (`src/api/contracts/openapi/cost-allocation/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `cost__catalog.bridge.go`, `env__cost.bridge.go`, `orchestrator__governance.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/cost-allocation/`) |

## Docs

- [`overview.md`](overview.md) — showback, chargeback, and budget design overview
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/cost-allocation/` (23 Go files, 12 tests; roles: `svc_cost_allocation`, `svc_platform_worker`)

## Key Caveat / Drift Note

`context.yml` omits a top-level `persistence:` block (schema appears under `entities:`), though migrations create `cost_allocation` with forced RLS and `database/migrations/20261221102500_create_idp_shared_platform_rls_hardening.up.sql` hardens `allocation_runs`.
