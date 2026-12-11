# ADR-004: Immutability Enforced in the Database by Triggers and `REVOKE`

- **Status:** Accepted (`2026-12-11`)
- **Register:** `P0-02`, `DC-65`, `DC-21`
- **Reversibility:** Costly

- **Context:**
  An attacker with database access ran `UPDATE audit_logs SET user_id = 'innocent'` to frame a colleague. Application code cannot prevent this; the guard must sit at the data layer and not depend on the caller.
- **Alternatives Considered:**
  1. Application-level checks only — **Rejected:** bypassed by any direct SQL session.
  2. `REVOKE` only — **Rejected:** a superuser or table owner is unaffected.
  3. Triggers plus `REVOKE` plus row-level security without update or delete policies — **Accepted** (defence in depth).
- **Decision:**
  1. Function `audit_events_reject_mutation()` raises an exception. Triggers `audit_events_no_update` and `audit_events_no_delete` (`BEFORE ... FOR EACH ROW`) and `audit_events_no_truncate` (`BEFORE TRUNCATE ... FOR EACH STATEMENT`) call it.
  2. `REVOKE UPDATE, DELETE, TRUNCATE` on `audit_events` from `PUBLIC` and `svc_platform_audit_trail`; only `SELECT` and `INSERT` are granted.
  3. `audit_events` has `ENABLE` and `FORCE` row-level security with `SELECT` and `INSERT` policies only.
  4. `audit_outbox` carries its own guards: update allowed only for `published_at` NULL to non-NULL, `DELETE` and `TRUNCATE` rejected.
  5. The guard error is mapped in the constraint-error map (`DC-105`/`T-11`) so callers see a typed `ErrAppendOnly`.
  6. `context.yml` cites the trigger names in `enforced_by`. Migrations never use `ON DELETE CASCADE` (`DC-18`).
- **Consequences:**
  - The table owner or a superuser can still drop the triggers. That residual risk is closed by the Merkle roots in WORM storage (ADR-005), which make tampering detectable.
  - Erasure of personal data cannot use `DELETE`. Retained personal fields use per-subject-key crypto-shredding (Phase 1).
  - Outbox cleanup is blocked by its own `DELETE` guard until an archive path is decided (Q5).
