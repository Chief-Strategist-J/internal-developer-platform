# ADR-D3: Phase 0a Scope Is Static Secrets CRUD/Versioning Plus Kill-Switch; Dynamic Secrets Are Phase 1

- **Status:** Accepted (`2026-12-11`), Q7 and Q12 of the Phase 0 spec
- **Register:** Q7, Q12, roadmap section 4
- **Reversibility:** Reversible

- **Context:**
  The `business-logic.md` decision tree tags tier 2 dynamic secrets and tier 4 lease tiers as `P0`. The roadmap (section 4) places dynamic secrets and leases in Phase 1 and rotation in Phase 2. The two conflict. Tier 5 "invalidate caches across all cluster PDPs" and "rolling restart" need cross-process mechanisms (broker, PDP) that do not exist in this repo.
- **Alternatives Considered:**
  1. Follow the decision tree and build leases in Phase 0 — **Rejected:** needs upstream database engine clients and a sweeper, and contradicts the roadmap.
  2. Follow the roadmap — **Accepted.** The roadmap wins; the decision-tree `P0` tag on dynamic secrets and lease tiers is recorded here as superseded.
- **Decision:**
  1. **Phase 0a** (backend, no ingress): schema and migrations, real KMS client, domain rules and machine, service, postgres and memory adapters, outbox and relay, module, config, tests. Static secrets create, versioning and a kill-switch: state `REVOKED` (terminal) plus an outbox event. No routes.
  2. **Phase 0b:** REST (contract-first OpenAPI PR first) and workload fetch, including workload authentication.
  3. **Phase 0c:** CSI provider and `tmpfs` delivery, and the Case 02 node cleanup daemon.
  4. **Phase 1:** dynamic credentials, `leases`, renewal, sweeper, DLQ for failed upstream revoke. **Phase 2:** rotation, dual-active grace, reload coordination.
  5. Kill-switch in 0a does not invalidate caches across replicas or restart workloads; no cache exists in 0a.
- **Consequences:**
  - `business-logic.md` phase labels differ from this scope until that file is updated.
  - Cross-replica invalidation and rolling restart stay open until a mechanism exists.
