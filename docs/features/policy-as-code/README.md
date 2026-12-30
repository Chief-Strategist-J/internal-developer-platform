# `policy-as-code`

Tenant-scoped policy definitions, violation tracking, time-bounded exceptions, and Terraform plan (TFP) enforcement gates.

## Quick Facts

| Field | Value |
|---|---|
| **Status** | `active` (`src/features/policy-as-code/context.yml`) |
| **Schema / RLS** | `policy_as_code` (RLS enabled + `FORCE`) |
| **Migrations (`.up.sql`)** | 7 (`src/features/policy-as-code/database/migrations/`) |
| **OpenAPI paths** | 10 (`src/api/contracts/openapi/policy-as-code/v1/openapi.yaml`) |
| **Bridges / Wiring** | `src/app/compose.go`; `iac__policy.bridge.go`, `orchestrator__policy.bridge.go`, `workload__policy.bridge.go` |
| **UI module** | `yes` (`typescript-modules/src/features/policy-as-code/`) |

## Docs

- [`overview.md`](overview.md) — policy engine overview, decision trees, and open decisions
- [`adr.md`](adr.md) — architectural decision records
- [`diagrams.md`](diagrams.md) — architecture and flow diagrams
- [`failure-cases.md`](failure-cases.md) — failure modes and mitigations

## Source

- Backend: `src/features/policy-as-code/` (20 Go files, 8 tests; roles: `svc_policy_as_code`, `svc_outbox_relay`, `svc_platform_worker`)

## Key Caveat / Drift Note

`overview.md` opens with draft commentary noting two unresolved decisions (`ENG` Policy Controller vs Kyverno licensing, `B-1` retention jurisdiction); treat those as design notes rather than missing backend wiring.
