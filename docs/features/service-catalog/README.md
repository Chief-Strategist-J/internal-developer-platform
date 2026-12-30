# `service-catalog`

Tenant-scoped service descriptor registry plus application domain, DNS record, TLS certificate, and DNS settings management.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/service-catalog/context.yml`) |
| **Schema / RLS** | `service_catalog` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 12 (`src/features/service-catalog/database/migrations/`) |
| **OpenAPI paths** | 15 (`src/api/contracts/openapi/service-catalog/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`, `compose_network.go`, `compose_server_deployment.go`; 6 bridges (`catalog__cloudconnection`, `catalog__routing`, `cost__catalog`, `orchestrator__governance`, `orchestrator__network`, `server_deployment`) |
| **UI module** | `yes` (`typescript-modules/src/features/service-catalog/`) |

## Docs

- [`overview.md`](overview.md) — service catalog discovery and registration decision trees
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/service-catalog/` (41 Go files, 5 tests; 10 produced events; roles: `svc_service_catalog`, `svc_outbox_relay`, `svc_platform_worker`)
