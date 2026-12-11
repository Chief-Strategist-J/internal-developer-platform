# ADR-003: Tier-0 Audit Write Joins the Caller's Transaction and Fails Closed

- **Status:** Accepted (`2026-12-11`)
- **Register:** `P0-01`, `DM-102`, `DM-EC-70`
- **Reversibility:** Costly

- **Context:**
  A production database was dropped while the audit service was offline and no record of the actor existed. A Tier-0 action (auth denial, secret access, break-glass, deletion) must therefore be atomic with its audit record.
- **Alternatives Considered:**
  1. Fire-and-forget call to the audit service after the mutation — **Rejected:** the incident above.
  2. Open a separate transaction for the audit row — **Rejected:** a crash between the two commits loses the record or leaves an unaudited mutation.
  3. Caller supplies its transaction; the audit append joins it — **Accepted.**
- **Decision:**
  1. `AuditOutboxPort.Append(ctx, event)` takes the transaction from the context (`TxFromContext`), the same way the RBAC postgres adapter does.
  2. If the event is Tier-0 and the context carries no transaction, `Append` returns an error. It never writes in a silent separate transaction.
  3. If the audit insert fails, the caller's transaction rolls back and the mutation is aborted. No unrecorded change is allowed.
  4. Tier classification is pure data in `platform-audit-trail.rules.go`: Tier-0 is auth denial, secret access, break-glass and deletion; everything else is Tier-1.
  5. Every database call is wrapped in `observability.WithSpan`; the outbox append stores `traceparent` in the row `headers` column.
- **Consequences:**
  - A producer outage of the audit tables blocks Tier-0 mutations. This is intended and must be stated in each producer's runbook (`FC-AT-04`).
  - Callers must own a transaction; read-only Tier-0 events (secret read) need one too.
  - Tenant context is set per transaction with `set_config('app.current_tenant_id', $1, true)`; `FORCE` row-level security fails closed when it is missing (`FC-AT-09`).
  - Tier-1 events do not use this path. Their transport is deferred (ADR-006).
