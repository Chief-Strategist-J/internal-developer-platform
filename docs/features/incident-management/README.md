# `incident-management`

Tenant-scoped incident detection, triage, paging integration, and lifecycle tracking with transactional outbox events.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/incident-management/context.yml`) |
| **Schema / RLS** | `incident_management` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 3 (`src/features/incident-management/database/migrations/`) |
| **OpenAPI paths** | 5 (`src/api/contracts/openapi/incident-management/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go` (`BuildModule`, `SetAppLookupBridge`, routes) |
| **UI module** | `no` (referenced only in `typescript-modules/src/app/{flows.ts,sources.ts}`) |

## Docs

- [`overview.md`](overview.md) — alert ingestion, triage, and incident response decision trees
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/incident-management/` (20 Go files, 7 tests; roles: `svc_incident_management`, `svc_incident_management_worker`, `svc_platform_worker`)

## Key Caveat / Drift Note

`src/features/incident-management/context.yml` declares `mode: stateless_hexagonal`, which contradicts its own `persistence:` block (`schema: incident_management`), 3 `.up.sql` migrations, and forced RLS.
