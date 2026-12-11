# ADR-005: Hash Chain Computed in the Single-Writer Relay (Phase 1), Merkle Roots Published to WORM

- **Status:** Accepted (`2026-12-11`) for Phase 1; nothing in Phase 0 computes a hash
- **Register:** `P0-02`, Q6
- **Reversibility:** Costly (the canonical serialisation cannot change once roots are published)

- **Context:**
  The roadmap wants `H_n = SHA256(H_{n-1} || canonical(event_n) || nonce)` per tenant and a Merkle root every 60 seconds in write-once storage, so an auditor can prove no row was altered.
- **Alternatives Considered:**
  1. Compute the hash in the producer's transaction — **Rejected:** every mutation of a tenant would lock the previous-hash row.
  2. Hash in the relay, which is the only writer to `audit_events` — **Accepted.**
  3. Add `prev_hash`, `event_hash`, `chain_seq` columns now — **Rejected:** nullable columns can be added later without breaking callers (expand-contract).
- **Decision:**
  1. The relay (`db.Exclusive`, per-tenant ordered) assigns `chain_seq`, `prev_hash` and `event_hash` while moving rows from `audit_outbox` to `audit_events`. `UNIQUE (tenant_id, chain_seq)` makes a gap or fork a constraint failure.
  2. Redaction runs **before** hashing, so the hash covers the redacted bytes.
  3. A `merkle_roots` table (append-only) stores one root per 60-second batch; a WORM lifecycle publishes each root to S3 Object Lock (compliance mode) or GCS Bucket Lock through a resilient client under `src/infra/clients/<vendor>` (`I-146`), with endpoint in `config/endpoints.yaml`.
  4. A verification job recomputes the chain and compares roots; a mismatch raises a tamper-detected alert.
  5. Phase 0 leaves the three columns out. Phase 1 adds them nullable, backfills and validates.
- **Consequences:**
  - Chain order within a tenant equals relay order, not producer commit order (`FC-AT-06`).
  - A single relay writer is a throughput ceiling and a single point of delay; per-tenant sharding is the upgrade path.
  - WORM publication failure never blocks ingestion; it raises a gap alert and retries (`FC-AT-05`).
  - The nonce source and canonical serialisation need a written spec before Phase 1 starts.
