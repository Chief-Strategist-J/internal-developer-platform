# `platform-regime`

Tenant-scoped regulatory, data-residency, and KMS key-custody policy store and compliance gate for workload provisioning and deployments.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/platform-regime/context.yml`) |
| **Schema / RLS** | `platform_regime` (RLS enabled + `FORCE` via shared migration*) |
| **Migrations (`.up.sql`)** | 3 (`src/features/platform-regime/database/migrations/`) |
| **OpenAPI paths** | 2 (`src/api/contracts/openapi/platform-regime/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `orchestrator__governance.bridge.go`, `workload__regime.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/platform-regime/`) |

## Docs

- [`overview.md`](overview.md) — jurisdiction and regulatory compliance gate overview
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/platform-regime/` (12 Go files, 4 tests; roles: `svc_platform_regime`, `svc_outbox_relay`)

## Key Caveat / Drift Note

*Feature-local migrations create the schema and tables without RLS; `ENABLE`/`FORCE ROW LEVEL SECURITY` on `platform_regime.platform_regime_policies` is applied in shared `database/migrations/20261221102500_create_idp_shared_platform_rls_hardening.up.sql`.
