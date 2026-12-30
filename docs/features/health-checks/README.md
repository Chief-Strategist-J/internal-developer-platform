# `health-checks`

Platform liveness and readiness probe endpoints backed by database and Redis dependency checks.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/health-checks/context.yml`) |
| **Schema / RLS** | None (probes database and Redis; no owned schema) |
| **Migrations (`.up.sql`)** | 0 |
| **OpenAPI paths** | 2 (`src/api/contracts/openapi/health-checks/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go` (public + admin routes); `orchestrator__governance.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/health-checks/`) |

## Docs

- [`overview.md`](overview.md) — multi-tier probing and traffic-gating overview
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/health-checks/` (9 Go files, 1 test; Redis cache adapter + DB probe repository)

## Key Caveat / Drift Note

The UI folder uses an older module layout (`api/`, `contracts/`, `infrastructure/`, `service/`, `health-checks.module.ts`) instead of the standard `adapter/`, `ui/`, `tests/` structure.
