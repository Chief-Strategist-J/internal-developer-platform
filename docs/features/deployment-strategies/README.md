# `deployment-strategies`

Progressive delivery, canary rollouts, rollout plans, and mesh traffic-shifting governance for platform workloads.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/deployment-strategies/context.yml`) |
| **Schema / RLS** | `deployment_strategies` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 13 (`src/features/deployment-strategies/database/migrations/`) |
| **OpenAPI paths** | 15 (`src/api/contracts/openapi/deployment-strategies/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`, `src/app/compose_network.go`; `deployment__dr`, `orchestrator__deployrun`, `orchestrator__governance`, `routing__strategies`, `strategies__orchestrator` |
| **UI module** | `yes` (`typescript-modules/src/features/deployment-strategies/`) |

## Docs

- [`overview.md`](overview.md) — progressive delivery design overview
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations
- [`invariants-and-edge-cases.md`](invariants-and-edge-cases.md) — invariants, edge cases, and failure points
- [`production-runbook.md`](production-runbook.md) — production handling and go-live gates

## Source

- Backend: `src/features/deployment-strategies/` (42 Go files, 9 tests; role: `svc_deployment_strategies`)

## Key Caveat / Drift Note

`overview.md` opens with raw review prose addressing an earlier template rather than a summary header; use this README and `invariants-and-edge-cases.md` as entry points. `context.yml` places `schema:` at top level instead of under `persistence:`.
