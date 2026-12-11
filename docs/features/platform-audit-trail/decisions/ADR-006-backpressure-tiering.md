# ADR-006: Backpressure by Event Tier; Tier-0 Is Reserved, Noise Is Aggregated, Tier-1/2 Transport Deferred

- **Status:** Accepted (`2026-12-11`) for the tiering rule; Tier-1 and Tier-2 transport is **Proposed** (Q4)
- **Register:** Edge Case 01, Q4
- **Reversibility:** Reversible

- **Context:**
  A flood of unauthenticated requests filled the audit queue, exhausted memory and crashed the API gateway. Priority must decide what survives pressure. The repo has no broker, so the Kafka ring buffer in `business-logic.md` cannot be built yet.
- **Alternatives Considered:**
  1. One queue for all events — **Rejected:** noise starves privileged actions.
  2. Drop everything above a threshold — **Rejected:** loses Tier-0.
  3. Tier-0 on the ACID path, never throttled; lower tiers sampled and counted — **Accepted.**
- **Decision:**
  1. Tier-0 events always take the transactional outbox path (ADR-003). They are never dropped and never share a buffer with lower tiers.
  2. When a lower-tier buffer passes 80 percent of capacity, Tier-2 events (unauthenticated 404s, rate-limit hits) are aggregated into a counter metric and discrete records are dropped.
  3. Tier-1 events (informational reads) use an asynchronous transport. Phase 0 implements neither the transport nor the buffer; only the classification rule exists.
  4. Buffer capacity and the 80 percent threshold are configuration; values need an owner decision (Q5).
- **Consequences:**
  - Until the transport exists, Tier-1 reads are not audited. This gap is recorded in `FC-AT-10`.
  - Dropped Tier-2 volume is visible only as a counter, not as records.
  - Tier-0 volume still loads the database during an attack; per-tenant rate limits belong to the gateway.
