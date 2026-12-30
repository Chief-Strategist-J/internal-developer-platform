# Platform Audit Trail: Failure Modes & Recovery Catalog

Catalog of failure modes, invariants (`P0-01`, `P0-02`), edge cases (`Case 01`, `Case 02`) and operator recovery procedures derived from [overview.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/platform-audit-trail/overview.md) and [adr.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/platform-audit-trail/adr.md). The Go module (`src/features/platform-audit-trail/platform-audit-trail.module.go`) implements the `audit_outbox` / `audit_events` schema, `OutboxRelayLifecycle`, REST v1 router/handler, hash-chain and `audit_chain_roots` migration (`20261212100300`), and the `processed_events` inbox / `EventConsumerLifecycle` (`20261214150000`, subscribing to `*.audit.*.*` when `messaging.url` is configured). Rows marked **Planned** still depend on later phases (such as external WORM upload anchoring and Tier-1/2 transport).

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| `P0-01 / FC-AT-01` | Critical action with no audit record | Audit service offline or separate-transaction write (real incident: production database dropped, actor unknown) | No evidence of who initiated a destructive action | Tier-0 `Append` joins the caller's transaction and errors without one (`ADR-003`); producer aborts the mutation. | Critical |
| `FC-AT-02` | Relay crash between ledger insert and `published_at` mark | Process kill, lease loss, deploy | Outbox row looks unpublished; replay would duplicate | Insert and mark run in one transaction; `ON CONFLICT (tenant_id, event_id) DO NOTHING` makes a replay produce one ledger row (`ADR-001`). Restart the relay; no manual repair. | Medium |
| `FC-AT-03` | Outbox backlog grows | Relay stopped, slow batch, `db.Exclusive` lock held by a dead holder, ledger insert failing | Ledger lags the mutations; SIEM and WORM see stale data; mutations still succeed | Alert on age of oldest unpublished row (compliance metric). Check relay `Ready()`, lease holder and the failing insert; scale batch size or interval via config (Q5). Never delete outbox rows. | High |
| `FC-AT-04 / DM-EC-70` | DB commit or audit insert fails for a Tier-0 action | Constraint violation, RLS missing tenant, disk full, connection loss | The mutation is rolled back with the audit row; user sees an error | Intended fail-closed behaviour: no unrecorded change. Producer returns a typed error; retry with the same idempotency key once the database is healthy. | High |
| `FC-AT-05` | WORM publish of a Merkle root fails (**Planned**) | Object store outage, credential expiry, Object Lock misconfiguration | Roots not anchored; tampering in the gap would go undetected | Never block ingestion. Retry with backoff, alert on unpublished roots older than the batch window, republish missed roots in order; verify bucket retention mode is `COMPLIANCE`. | High |
| `FC-AT-06` | Clock skew or out-of-order UUIDv7 | Producer host clock behind or ahead; two producers commit out of time order | Event time order differs from chain order | `occurred_at` is the producer claim, `recorded_at` is the database time, `chain_seq` is relay order (**Planned**). Uniqueness uses `(tenant_id, event_id)` not time. Reject events beyond a configured skew bound; verify by `chain_seq`, never by `id` order. | Medium |
| `Case 02 / FC-AT-07` | Redaction failure exposes card data or secrets (**Planned**, Phase 1) | Scanner miss, new field format, redaction step error (real incident: raw card payloads in an error string indexed in an unencrypted cluster) | Sensitive data persisted in an immutable ledger that cannot be deleted | Fail closed: if the scanner errors, the event is rejected or quarantined, never stored raw. Redaction runs before hashing. Flag matches for DLP alert. Retained personal fields use per-subject crypto-shredding. Phase 0 classifies fields in `context.yml` `data_classes` only. | Critical |
| `P0-02 / FC-AT-08` | Direct tampering with ledger rows | Attacker with database access runs `UPDATE audit_events` (real incident: colleague framed) | Forged history | Triggers and `REVOKE` reject the write (`ADR-004`). Owner-level trigger removal is detected by Merkle verification against WORM (**Planned**). | Critical |
| `FC-AT-09` | Tenant context missing or cross-tenant read | `app.current_tenant_id` unset, wrong GUC name (Q7), tenant-less events (Q8) | Query returns nothing or insert fails; data never leaks | `FORCE` row-level security fails closed; inserts without tenant fail the `CHECK`. Platform-scope events use a reserved tenant id (Q8). | High |
| `Case 01 / FC-AT-10` | Ingestion backpressure under flood | DDoS or unauthenticated request storm | Memory exhaustion in gateway or audit buffer | Tier-0 on the ACID path, never throttled; Tier-2 aggregated to a counter above 80 percent fill (`ADR-006`). **Gap:** Tier-1 transport and the buffer are not built in Phase 0, so Tier-1 reads are unaudited until then. | High |
| `FC-AT-11` | Chain gap or fork (**Planned**) | Two relays writing one tenant, lost batch | Verification fails | `UNIQUE (tenant_id, chain_seq)` plus single writer under `db.Exclusive`; verification job names the first broken `chain_seq`; investigate, do not rewrite rows. | High |
| `FC-AT-12` | Outbox rows cannot be cleaned up | `DELETE` guard on `audit_outbox` | Table grows without bound | Decision pending (Q5): archive-then-partition-drop under a privileged role with an audit entry, or retain. Monitor table size. | Medium |

---

## Edge-Case Decision Trees

```
EDGE CASE: RELAY CRASH / REPLAY (FC-AT-02)
Trigger: relay process dies mid-tick
├── Case A: died before INSERT      ──> tx rolled back, rows stay pending, next tick claims them
├── Case B: died after INSERT, before mark ──> tx rolled back as a whole (same tx), next tick re-inserts
└── Case C: replay of an already-inserted event_id ──> ON CONFLICT DO NOTHING, exactly one ledger row

EDGE CASE: AUDIT WRITE FAILS FOR TIER-0 (FC-AT-04)
Trigger: audit_outbox INSERT errors inside caller tx
├── Service returns error ──> caller ROLLBACK ──> mutation never visible
└── Caller returns typed error to user ──> retry safe (idempotent by event_id)

EDGE CASE: WORM PUBLISH FAILURE (FC-AT-05, Planned)
Trigger: root upload fails
├── Ingestion continues, root marked unpublished
├── Retry with backoff; alert after one batch window
└── Republish in root order; verification treats an unanchored window as "unproven", not "valid"

EDGE CASE: REDACTION FAILURE (FC-AT-07, Planned)
Trigger: scanner error or unknown pattern class
├── Scanner errors ──> reject/quarantine event, never persist raw
├── Pattern matched ──> mask as [REDACTED_PII] + DLP alert, then hash
└── Missed pattern found later ──> cannot edit ledger; shred the subject key, add pattern, raise incident

EDGE CASE: LIST CURSOR NOT FOUND OR INVALID (FC-AT-11)
Trigger: cursor tampered, from another tenant, filter or sort order, or its event no longer exists
├── Bad MAC / malformed / other tenant / other filter / other sort key ──> 400 CURSOR_INVALID
├── Valid MAC but event id absent for the tenant (memory and Postgres) ──> 400 CURSOR_INVALID, never an empty page
└── Client restarts paging from the first page

EDGE CASE: ROWS INSERTED WHILE PAGING (FC-AT-12)
Trigger: relay appends events between two page requests
├── Order and cursor are (occurred_at, id) with a UUIDv7 tiebreaker ──> no row returned twice
├── Rows that existed when paging began ──> each returned exactly once
└── Rows inserted before the cursor position during the walk ──> not returned in that walk (new data), visible on the next walk

EDGE CASE: LIST QUERY ABUSE (FC-AT-13)
Trigger: unknown parameter, repeated limit or cursor, limit 0, -1, abc or above api.page.max_limit
├── Closed schema (AP-06) ──> 400 VALIDATION_FAILED, errors[].pointer /query/<name>
└── Over-max limit ──> 400, never capped (API-EC-28)

EDGE CASE: LIST DEPENDENCY AND UNEXPECTED FAILURES (FC-AT-14)
Trigger: store unavailable, kill switch on, DB timeout, request deadline, or any other error
├── Store unavailable / kill switch / DB timeout ──> 503 DEPENDENCY_UNAVAILABLE + Retry-After (fail closed, no partial page)
├── Request deadline passed ──> 504 DEADLINE_EXCEEDED
├── Unexpected error ──> 500 INTERNAL_ERROR with a fixed message; the cause is only in logs and traces
└── Missing RBAC middleware at wiring time ──> route answers 503 (fail closed, AP98 test)
```
