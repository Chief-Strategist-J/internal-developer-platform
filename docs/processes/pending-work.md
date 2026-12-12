# Pending work (stopped 2026-12-12, usage limit)

Branch `feat/secrets-management-api-local-dev`. PR #200 holds commit `db7aba9` (open).
Everything below is **uncommitted** and **not confirmed to compile or pass tests**.

## Written, needs verification
- incident-management Phase 0 (webhook, dedup, PagerDuty/Opsgenie, list/ack/resolve)
- secrets-management Phase 1 (Postgres dynamic credentials and leases; migrations applied in a scratch DB only)
- platform-audit-trail `GET /api/v1/audit/events` (closed schema, cursor-not-found, error mapping and OpenAPI parity tests added; Postgres variants skip without DATABASE_URL and have not been run against a DB)
- `scripts/check/dev-api-smoke.sh` (written by the checking agent, never run against a backend)

The checking agent was stopped mid `go test -race`; it may have edited files without reporting.

## Partly written
- centralized-observability: Go feature (Loki/Tempo query stores, no Postgres tables), OpenAPI, tests, `deploy/k8s/base/observability/centralized-observability/`.
  Incomplete and **not wired** into `src/app/compose.go`, config, constants, authz, `endpoints.yaml`, `integrations.yml`.

## Done
- Merged centralized-logs, centralized-metrics, distributed-tracing into `centralized-observability` (docs, README, TODO, portal `flows.ts`)
- Removed empty `.gitkeep` scaffold folders
- `developer-portal` folders are deleted in the tree (not by the agents; confirm before commit)
- Untracked `typescript-modules/src/features/*` folders: origin unknown, check before commit

## Next, in order
1. `gofmt`, `go vet`, `go test -race`, `bash scripts/check/check-all-contracts.sh`, typescript typecheck and tests
2. `scripts/run/backend-dev.sh` (needs `SECRETS_ALLOWED_DATABASE_HOSTS=127.0.0.1` for leases), then `secrets-smoke.sh` and `dev-api-smoke.sh`; check rows in Postgres, restart, re-check
3. Contract review of the three items above (checklists were written for observability only and lived in a temporary folder)
4. Finish and wire centralized-observability
5. incident-management Phases 1-3, secrets Phases 2-3 (MySQL/Mongo need drivers), rest of audit trail

## Needs an owner decision
- Approve a rule register for centralized-observability (agents may not write it)
- Raw metric retention: docs say both 48h and 15d
- Confirm defaults: incident dedup 300s, escalation 5m (sev1) / 15m (sev2); lease TTL 1h default, 24h max

## Known gaps
- Post-mortem tracking stores due dates only; no incident audit events; provider-side ack does not stop escalation
- Any `secrets:write` holder can issue database leases (no workload identity binding)
- The checker may have left a scratch database or temporary roles on the dev Postgres
