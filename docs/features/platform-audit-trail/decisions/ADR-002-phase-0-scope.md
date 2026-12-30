# ADR-002: Phase 0 Scope Is the Feature's Own Schema and a Capability Contract; Other Features Follow Through the Outbox-Event Path

> **Current Code Update:** The Phase 0 module (`src/features/platform-audit-trail/platform-audit-trail.module.go`), REST v1 query handler, hash-chain / `audit_chain_roots` schema (`20261212100300`), and the `H-85` event consumer + `processed_events` inbox (`20261214150000`, `auditEvents` filter `*.audit.*.*` in `src/app/compose_messaging.go:120-163`) now exist in the repository. Historical Phase 0 decision text follows unchanged.

- **Status:** Accepted (`2026-12-11`), Option C of Q1, then Option A
- **Register:** Q1 (blocking), Q2, Q11
- **Reversibility:** Reversible

- **Context:**
  The roadmap deliverable "zero unrecorded mutations" suggests instrumenting every feature in Phase 0. Three contract rules block a literal reading. `X-09` forbids a transaction spanning two features' schemas, `G-08`/`D-01` forbid cross-schema writes, and `H-85` routes state-changing audit records through the **producer's own outbox** as event `<feature>.audit.<verb_past>.v<n>`. No cross-feature event consumer or broker relay exists in the repo today.
- **Alternatives Considered:**
  1. Kernel capability whose adapter inserts into `platform_audit_trail.audit_outbox` using the caller's transaction (Option B) — **Rejected for now:** needs an `INSERT` grant for every `svc_<feature>` on the audit schema and a recorded waiver of `X-09`/`G-08`.
  2. Each producer writes its own outbox event; audit-trail ingests it with an inbox (Option A) — **Accepted as the next step:** contract-compliant, but needs a cross-feature consumer that does not exist.
  3. Phase 0 builds only audit-trail's own schema, relay and recorder contract (Option C) — **Accepted for Phase 0.**
- **Decision:**
  1. Phase 0 delivers: schema `platform_audit_trail`, tables `audit_outbox` and `audit_events` with guards and grants, `AuditService.RecordTier0` / `RelayPending`, the relay lifecycle, the repository ports with postgres and memory adapters, and the tests.
  2. Phase 0 adds **no** REST endpoint, state machine, workflow or broker topic. The query API belongs to Phase 2.
  3. Instrumenting existing features (RBAC `rbac_audit_outbox`, deployment-orchestrator, secrets) is a later phase over the `H-85` event path. Until then the deliverable "zero unrecorded mutations" is **not** met for those features.
- **Consequences:**
  - The Phase 0 code can be proven correct in isolation: atomicity, immutability, replay and tenant isolation are all testable without another feature.
  - The `H-85` consumer is a prerequisite for every later instrumentation PR and is tracked as an open dependency.
  - Open items that need an owner answer before code lands: tenant GUC name and type (Q7), platform-scope events without a tenant (Q8), role and schema naming plus `schema.lock` regeneration (Q9), the scaffold key `mode: stateless_hexagonal` (Q10).
