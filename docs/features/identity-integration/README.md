# `identity-integration`

Tenant-scoped identity federation covering OIDC issuers, SCIM directory sync, GCP Workload Identity Federation, JWKS, and CI trust records.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/identity-integration/context.yml`) |
| **Schema / RLS** | `identity_integration` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 6 (`src/features/identity-integration/database/migrations/`) |
| **OpenAPI paths** | 27 (`src/api/contracts/openapi/identity-integration/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `orchestrator__identity.bridge.go`, `workload__identity.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/identity-integration/`) |

## Docs

- [`overview.md`](overview.md) — people, CI, workload, and platform identity overview
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations
- [`api-reference.md`](api-reference.md) — API and REST call reference
- [`iac-and-permissions.md`](iac-and-permissions.md) — permissions and Terraform integration
- [`invariants-and-edge-cases.md`](invariants-and-edge-cases.md) — invariants, edge cases, and failure points
- [`production-runbook.md`](production-runbook.md) — production handling and go-live gates

## Source

- Backend: `src/features/identity-integration/` (13 Go files, 10 tests; 2 produced events; role: `svc_identity_integration`)

## Key Caveat / Drift Note

`context.yml` omits a top-level `persistence:` block (schema appears under `entities:`), although migrations create `identity_integration` with forced RLS.
