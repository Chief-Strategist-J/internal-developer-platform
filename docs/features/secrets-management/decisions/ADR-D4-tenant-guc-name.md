# ADR-D4: Tenant GUC `app.current_tenant_id` (varchar), Following `platform-audit-trail`; Flagged Against `DC-73`

- **Status:** Accepted for Phase 0 (`2026-12-11`); cross-feature item **Open**
- **Register:** Q13, `DC-73`
- **Reversibility:** Costly once migrations ship

- **Context:**
  Row-level security needs a session setting holding the tenant. `DC-73` names `app.tenant_id` of type `uuid`. `platform-audit-trail` already uses `app.current_tenant_id` as `varchar`. The same conflict is unresolved there.
- **Alternatives Considered:**
  1. `app.tenant_id` uuid per `DC-73` — **Rejected for now:** would diverge from the platform-audit-trail precedent and from the shared tenant plumbing already in use.
  2. `app.current_tenant_id` varchar per the audit-trail precedent — **Accepted for Phase 0.**
- **Decision:**
  1. `secrets-management` RLS policies read `app.current_tenant_id` as `varchar`, with `FORCE` row level security. A transaction without a tenant fails.
  2. The mismatch with `DC-73` is an open cross-feature item for the owner to settle for all features together, not decided here.
  3. Platform-scope secrets (no tenant) are not handled in Phase 0.
- **Consequences:**
  - If `DC-73` is enforced later, migrations of both features change together.
