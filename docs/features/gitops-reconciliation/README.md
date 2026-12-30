# `gitops-reconciliation`

Tenant-scoped GitOps application reconciliation over Argo CD with transactional outbox events, webhook inbox, and task leases.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/gitops-reconciliation/context.yml`) |
| **Schema / RLS** | `gitops_reconciliation` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 6 (`src/features/gitops-reconciliation/database/migrations/`) |
| **OpenAPI paths** | 7 (`src/api/contracts/openapi/gitops-reconciliation/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`, `src/app/compose_messaging.go`; `gitops__rbac.bridge.go`, `orchestrator__governance.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/gitops-reconciliation/`) |

## Docs

- [`overview.md`](overview.md) — GitOps reconciliation overview and decision trees
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/gitops-reconciliation/` (21 Go files, 20 tests; 3 produced events; roles: `svc_gitops_reconciliation`, `svc_outbox_relay`, `svc_platform_worker`)

## Key Caveat / Drift Note

`overview.md` opens with raw review commentary comparing an earlier template (including open `D-SEC` secret-handling notes); treat this README as the quick-read index.
