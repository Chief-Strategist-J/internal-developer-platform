# ADR-D2: Auditing Through the Feature's Own Outbox Event and Relay, in the Same Transaction

> **Current Code Update:** The `platform-audit-trail` consumer (`EventConsumerLifecycle` + `platform_audit_trail.processed_events` inbox, subscribing to `*.audit.*.*` via `auditEvents` in `src/app/compose_messaging.go:120-163`) now exists in the repository when `messaging.url` is configured and the audit store is enabled. Historical decision text follows unchanged.

- **Status:** Accepted (`2026-12-11`), Q3 of the Phase 0 spec
- **Register:** Q3, `X-09`, `G-08`, `H-85`, `DM-102`
- **Reversibility:** Reversible

- **Context:**
  "Persist the change and emit an audit event" must be atomic (`DM-102`). The `platform-audit-trail` recorder takes a `*sql.Tx`; using it here would span two features' schemas, which `X-09` and `G-08` forbid. `H-85` routes state-changing audit records through the **producer's own outbox** as `<feature>.audit.<verb_past>.v<n>`.
- **Alternatives Considered:**
  1. Call the audit-trail recorder inside the secrets transaction — **Rejected:** `X-09`/`G-08` violation and an `INSERT` grant on a foreign schema.
  2. Best-effort publish after commit — **Rejected:** loses events on a crash, breaks fail-closed auditing.
  3. Own outbox in the feature's schema, written in the same transaction, drained by an own relay — **Accepted.**
- **Decision:**
  1. Each state change writes an outbox row `secrets-management.audit.<verb_past>.v1` (`secret_created`, `secret_accessed`, `secret_revoked`) in the same transaction, visibility `integration`.
  2. An own relay lifecycle publishes the rows. No cross-feature call and no foreign transaction.
  3. If the outbox insert fails, the mutation rolls back (audit before plaintext, fail closed).
  4. The consumer (an `platform-audit-trail` inbox) is added later; it does not exist in the repo today.
- **Consequences:**
  - Until the consumer exists, events accumulate in the feature's outbox and are not yet in the audit ledger. This is an accepted Phase 0 gap, the same as audit-trail ADR-002.
  - Outbox age (oldest unpublished row) is a metric and alert.
  - Event schemas are contract-first under `src/api/contracts/asyncapi/secrets-management/v1`.
