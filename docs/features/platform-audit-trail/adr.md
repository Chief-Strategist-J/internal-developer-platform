# Architecture Decision Records (ADRs) — `platform-audit-trail`

> **Revision Scope (`2026-12-11`):** Records the Phase 0 design decisions for `platform-audit-trail` taken from `overview.md` and the Phase 0 implementation spec. Each ADR is a separate file in [decisions/](decisions/). Open items that still need an owner answer are listed at the end and keep their provisional defaults.

| ADR | Title | Decision register | Status | Reversibility |
|---|---|---|---|---|
| [**ADR-001**](decisions/ADR-001-two-stage-outbox-relay-ledger.md) | Two-stage flow: `audit_outbox` -> relay -> append-only `audit_events` | Q3, `P0-01`, `P0-02` | Accepted | Costly |
| [**ADR-002**](decisions/ADR-002-phase-0-scope.md) | Phase 0 scope is own schema + capability contract; other features follow via the outbox-event path | Q1, Q2, Q11 | Accepted | Reversible |
| [**ADR-003**](decisions/ADR-003-tier-0-acid-write-caller-tx.md) | Tier-0 write joins the caller's transaction and fails closed | `P0-01`, `DM-102`, `DM-EC-70` | Accepted | Costly |
| [**ADR-004**](decisions/ADR-004-database-level-immutability.md) | Immutability by DB triggers, `REVOKE` and row-level security | `P0-02`, `DC-65`, `DC-21` | Accepted | Costly |
| [**ADR-005**](decisions/ADR-005-hash-chain-in-relay-merkle-to-worm.md) | Hash chain in the single-writer relay (Phase 1); Merkle roots to WORM | `P0-02`, Q6 | Accepted for Phase 1 | Costly |
| [**ADR-006**](decisions/ADR-006-backpressure-tiering.md) | Backpressure by event tier; Tier-1/2 transport deferred | Edge Case 01, Q4 | Accepted (transport **Proposed**) | Reversible |
| [**ADR-007**](decisions/ADR-007-list-api-closed-schema-and-cursor.md) | `GET /api/v1/audit/events` is a closed schema with signed `(occurred_at,id)` cursors; invalid cursor is 400, unexpected error is 500 | `AP-06`, `AP-50`, `API-EC-25..28` | Accepted | Reversible |

---

## Decision Summary

- **ADR-001:** Two tables because one cannot be both mutable-by-flag and immutable. The outbox row is written with the mutation; the relay copies it into the ledger idempotently (`ON CONFLICT DO NOTHING`).
- **ADR-002:** Phase 0 builds only the feature's own schema, relay and recorder contract. `X-09`, `G-08` and `H-85` forbid writing into this schema from another feature's transaction, so other features join later by publishing `<feature>.audit.<verb_past>.v<n>` events from their own outbox. Until then "zero unrecorded mutations" is not met for existing features.
- **ADR-003:** `Append` reads the transaction from the context; Tier-0 without one is an error. An audit insert failure rolls back the mutation.
- **ADR-004:** `audit_events_no_update`, `audit_events_no_delete`, `audit_events_no_truncate`, plus `REVOKE` and `FORCE` row-level security with no update or delete policy.
- **ADR-005:** Hash, `chain_seq` and `prev_hash` are assigned in the relay, not the producer, to avoid a hot-row lock. A Merkle root per 60 seconds goes to S3 Object Lock or GCS Bucket Lock. Phase 0 adds no hash columns.
- **ADR-006:** Tier-0 is never throttled. Tier-2 noise is aggregated above 80 percent buffer fill. Tier-1 transport waits for a broker.
- **ADR-007:** Only `limit` and `cursor` are accepted, once each. No silent cap: over-max `limit` is 400. Cursors sign sort key `occurred_at,id`, and a cursor whose event is missing is `CURSOR_INVALID` in memory and Postgres. Unexpected errors are 500, dependency failures 503 with `Retry-After`, deadlines 504.

---

## Phase 0 runtime rules

- The caller supplies the event id (UUIDv7) and reuses it on retry; an empty id is rejected, so a retry cannot create a second audit row.
- A row that fails to relay is rolled back alone, its `relay_attempts` is incremented and it is claimed after rows with fewer attempts. It is never dropped; the relay logs an error each time it is retried.
- Published outbox rows older than `outbox_retention_days` are pruned on each relay tick.
- Kill switch `platform_audit_trail.enable_platform_audit_trail_store: false` makes `Record` fail closed and pauses relay and prune. It is read at startup.
- Each audit database statement is bounded by `request_timeout_seconds`.

---

## Open Items (provisional defaults, not decided here)

| ID | Question | Provisional default |
|---|---|---|
| Q4 | Defer Tier-1 and Tier-2 backpressure to a later phase? | Defer |
| Q5 | Relay interval, batch size, max payload bytes, outbox retention, hot retention days | No default; each needs an owner value and a `decision:` entry in `integrations.yml` |
| Q6 | Hash columns in Phase 0 or Phase 1? | Phase 1, nullable |
| Q7 | Tenant GUC name (`app.current_tenant_id` vs `app.tenant_id` vs `app.current_tenant`) and `tenant_id` type | `app.current_tenant_id`, `VARCHAR(128)` (repo majority) |
| Q8 | Events with no tenant (operator, break-glass) | Reserved platform tenant id via `db.WithPlatformScope` |
| Q9 | Role and schema naming, who regenerates `schema.lock`, hard-listing in checker `sql_guards` | `svc_platform_audit_trail`; hand-edit `schema.lock` after SQL is final |
| Q10 | Scaffold key `mode: stateless_hexagonal` | Replace with the `type: backend` header other features use |
| Q11 | Any REST endpoint in Phase 0? | None; query API is Phase 2 |
