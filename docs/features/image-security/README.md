# `image-security`

Container image vulnerability scanning, waiver/VEX management, quarantine controls, OCI registry tracking, and admission verdict checks.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/image-security/context.yml`) |
| **Schema / RLS** | `image_security` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 6 (`src/features/image-security/database/migrations/`) |
| **OpenAPI paths** | 15 (`src/api/contracts/openapi/image-security/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `env__imagesecurity`, `imagesecurity__secrets`, `orchestrator__imagesecurity`, `workload__imagesecurity` |
| **UI module** | `yes` (`typescript-modules/src/features/image-security/`) |

## Docs

- [`overview.md`](overview.md) — image security architecture and resolved decisions
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations
- [`gap-register.md`](gap-register.md) — contract adoption and gap register (`v1.0`)

## Source

- Backend: `src/features/image-security/` (28 Go files, 10 tests; roles: `svc_image_security`, `svc_platform_worker`)

## Key Caveat / Drift Note

`context.yml` omits a top-level `persistence:` block (schema appears under `entities:`), although migrations create `image_security` with forced RLS. See `gap-register.md` for pending cron, telemetry, and live drill items.
