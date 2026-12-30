# `centralized-observability`

Stateless hexagonal read plane over external Loki, Tempo, and Prometheus stores for logs, traces, metrics, alerts, and Docker/mesh observability.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `in-development` (`src/features/centralized-observability/context.yml`) |
| **Schema / RLS** | None (`persistence: none`; backed by Loki, Tempo, Prometheus) |
| **Migrations (`.up.sql`)** | 0 |
| **OpenAPI paths** | 21 (`src/api/contracts/openapi/centralized-observability/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose_observability.go`, `src/app/compose.go`, `src/app/compose_network.go`; `observability__mesh.bridge.go`, `orchestrator__docker.bridge.go` |
| **UI module** | `no` (referenced only in `typescript-modules/src/app/{flows.ts,sources.ts}`) |

## Docs

- [`overview.md`](overview.md) — logs, metrics, and tracing design overview and decision trees
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/centralized-observability/` (36 Go files, 7 tests; 0 events)
- Telemetry plane manifests: `deploy/k8s/base/observability/centralized-observability`

## Key Caveat / Drift Note

`context.yml` marks `status: in-development`, yet the module is actively constructed in `compose_observability.go`, mounts routes in `compose.go`, and feeds `NewRoutingTrafficHealth` in `compose_network.go` (36 Go files, 21 OpenAPI paths).
