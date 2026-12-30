# `autoscaling`

Stateless policy evaluator for pod, node, database, serverless, and ingestion scaling recommendations, authorized through `authz`.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/autoscaling/context.yml`) |
| **Schema / RLS** | None (stateless; no database schema or migrations) |
| **Migrations (`.up.sql`)** | 0 |
| **OpenAPI paths** | 1 (`src/api/contracts/openapi/autoscaling/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `src/app/bridges/orchestrator__governance.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/autoscaling/`) |

## Docs

- [`overview.md`](overview.md) — design overview, scaling tiers, and open selection notes
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/autoscaling/` (9 Go files, 5 tests; exposes evaluate endpoint only)

## Key Caveat / Drift Note

`overview.md` tracks 13 open design selections (`D-SPOT`, `D-POOL`, `D-INGEST`, `D-SERVERLESS`, etc.) and GKE-wide scaling scope; the current backend module is a stateless evaluator with 1 OpenAPI path and no persistence or events.
