# ADR-001: Two-Stage Flow, `audit_outbox` -> Relay -> Append-Only `audit_events`

- **Status:** Accepted (`2026-12-11`)
- **Register:** Q3 (spec), invariants `P0-01`, `P0-02`
- **Reversibility:** Costly

- **Context:**
  `business-logic.md` P0-01 says the Tier-0 audit record is written to `audit_outbox` in the same transaction as the mutation and "relayed" afterwards. P0-02 says the ledger `audit_events` rejects every `UPDATE` and `DELETE`. One table cannot be both: a pending-delivery flag needs one allowed update, an immutable ledger allows none.
- **Alternatives Considered:**
  1. Write `audit_events` directly in the caller transaction — **Rejected:** the hash chain (ADR-005) would lock one hot row per tenant on every mutation, and the ledger would need a mutable flag for SIEM delivery.
  2. `audit_outbox` as the only store — **Rejected:** a table whose rows get a `published_at` update cannot be made append-only.
  3. Two stages: mutable-by-one-column outbox, then append-only ledger — **Accepted.**
- **Decision:**
  1. Stage 1: the producer writes one `audit_outbox` row inside its own transaction (ADR-003). The only permitted update is `published_at` NULL to non-NULL; `DELETE` and `TRUNCATE` are rejected in Phase 0.
  2. Stage 2: `OutboxRelayLifecycle` runs one tick under `db.Exclusive`. In one transaction it claims a batch (`FOR UPDATE SKIP LOCKED`), inserts into `audit_events` with `ON CONFLICT (tenant_id, event_id) DO NOTHING`, and sets `published_at`.
  3. `audit_events` is the ledger of record. SIEM and WORM delivery read from it, never from the outbox.
- **Consequences:**
  - A relay crash after insert and before mark is harmless: the replay hits the conflict clause and yields one ledger row (`FC-AT-02`).
  - The ledger lags the mutation by one relay interval. The lag (age of the oldest unpublished row) is a compliance metric and an alert (`FC-AT-03`).
  - Relay interval and batch size are configuration with no defaults; values need an owner decision (Q5).
  - Outbox row retention is undecided because the `DELETE` guard blocks cleanup (Q5).
