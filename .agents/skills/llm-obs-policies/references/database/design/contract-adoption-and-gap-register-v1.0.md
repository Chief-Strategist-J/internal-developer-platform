# Contract Adoption and Gap Register v1.0

Nov 30, 2026 · @Chief

## Header and How to Use This Register

This register lists everything the four contracts require that is not a rule: the tools that enforce rules, the measurements that feed parameters, the drills that produce evidence, the decisions that need owners, and the processes that keep it all running. It is the work between "we have contracts" and "our systems obey them".

```yaml
---
document: "Contract Adoption and Gap Register"
version: "1.0.0"
covers:
  - "Package & Feature Structure Contract 3.0.0"
  - "Integration Contract 1.0.0"
  - "Integration Measurement Contract 1.0.0"
  - "Data Contract 2.0.0"
scope: "Every project that references the contracts"
---
```

### Status scale

Every item has a status per project. Nothing in this register assumes what a project already has: every item starts as **Unknown** and becomes something else only with evidence.

| Status | Meaning | Evidence required to set it |
| --- | --- | --- |
| Unknown | Not yet assessed | None (default) |
| Missing | Assessed; does not exist | Name of the assessor and date |
| Partial | Exists but does not meet the acceptance test | Link to the gap found |
| Have | Exists and passes its acceptance test | Link to the passing run, report or record |
| Not applicable | The rule it serves does not apply to this project | Link to the rule and the reason, approved by the architecture owner |

### How to use it

1. Copy the register per project, or add one status column per project.
2. Assess every item against its acceptance test. Never mark Have from memory or from a description of the system.
3. Order the work by the roadmap in Part VI. Its phases are gated by evidence, not by dates.
4. Re-assess after any MAJOR contract change and at the interval from Measurement M-142.

## Part 0: The Core Gap

The contracts define what must hold; they do not make it hold. A rule protects production only when a check enforces it, a measurement sets its numbers, a drill proves it works, and a stored record proves all three happened.

### 0.1 From rule to protection

```text
RULE           written in a contract (MUST)
│
├── CHECK      automated gate that fails merge, deploy, migration or move  ── Part I
├── NUMBERS    parameters measured and derived with sources               ── Part II
├── DRILL      the failure the rule prevents is rehearsed                 ── Part III
├── OWNER      a named person decides the DECLARED inputs                 ── Parts IV, V
└── EVIDENCE   stored proof of the check, numbers and drill, per release  ── Part VII

A rule missing any branch is ADVISORY in practice, whatever the contract says.
```

### 0.2 Maturity levels per rule

| Level | State | What it protects against |
| --- | --- | --- |
| L0 Written | In the contract only | Nothing; it depends on every engineer remembering it |
| L1 Checked | A CI or deploy gate enforces it | New violations |
| L2 Measured | Its parameters are derived from measurements | Wrong limits (timeouts, pools, TTLs, thresholds) |
| L3 Drilled | Its failure mode has been rehearsed | Untested recovery paths |
| L4 Evidenced | Every release stores proof of L1 to L3 | Audit findings; slow regressions; disputed claims |

The target is L4 for critical tables, provisioning flows, tenancy, security and recovery; L1 is enough for low-risk internal services (Part VIII).

### 0.3 Why this order matters

Writing more rules before checks exist makes the gap wider, not narrower. Each phase of the roadmap (Part VI) therefore adds enforcement for rules already written before any new rule is adopted.

## Part I: Enforcement Tooling

Twenty-six tools turn the contracts' MUST rules into gates. Each has an acceptance test; a tool that exists but fails its test is Partial.

### I.1 Code and structure gates

| ID | Capability | Enforces | Acceptance test | Status |
| --- | --- | --- | --- | --- |
| T-01 | `check` command (local and CI) running every non-infrastructure check | Structure XI.2, Integration XIV, Data XV | A seeded violation of each category fails the run with the rule ID | Unknown |
| T-02 | Import-boundary lint per language | Structure G-01, G-02, L-01; Integration I-03 | A feature importing another feature, or a vendor SDK outside its adapter, fails CI | Unknown |
| T-03 | Closed-file-set and `context.yml` consistency check | Structure F-04, S-01 | An undeclared file, adapter or lifecycle fails CI | Unknown |
| T-04 | Forbidden-symbol lint (env access, timers in constructors, retries outside adapters, direct broker produce in services) | Structure G-07, G-11, R-01, G-09 | One seeded case per symbol fails CI | Unknown |
| T-05 | Contract compatibility gate (schema diff, consumer contract verification, deploy gate) | Integration I-08, I-31, I-32 | A breaking change to a published contract blocks merge and deploy | Unknown |
| T-06 | Ratchet with `violations.todo.yml` | Structure XII.2 | A new violation fails; a fixed violation still listed fails | Unknown |

### I.2 Database gates

| ID | Capability | Enforces | Acceptance test | Status |
| --- | --- | --- | --- | --- |
| T-07 | Field-contract code generator (migration skeleton, types, ingress schema, error map, check stubs, negative tests) | Data DC-10 to DC-13 | Regeneration on a clean tree produces no diff | Unknown |
| T-08 | Catalog checker | Data DC-50 to DC-56, DC-72, DC-80 | Detects an auto-named constraint, an unindexed foreign key, a cross-schema foreign key, a tenant table without forced RLS, a unique key missing the shard key | Unknown |
| T-09 | Migration linter | Data DC-113, DC-117, DC-118 | Rejects a migration without timeouts, a non-concurrent index build, a validated constraint added in one step, a type change on a populated table | Unknown |
| T-10 | Migration runner | Data DC-119 | Refuses concurrent runs, edited applied files, seeds in production; detects an invalid index after a concurrent build | Unknown |
| T-11 | Constraint error-map coverage check | Data DC-105 | A constraint with no map entry fails CI | Unknown |
| T-12 | Grants and drift checker | Data DC-171, DC-176 | A grant made by hand in a test database is reported as drift | Unknown |
| T-13 | Production-shaped snapshot pipeline with masking | Data XI.9, DC-177 | Snapshot preserves row counts and distributions within declared tolerance and contains no value from a personal column | Unknown |
| T-14 | Factory generator from field contracts | Data XI.9 | Generated entities pass every constraint; invalid variants each fail exactly one | Unknown |

### I.3 Runtime libraries

| ID | Capability | Enforces | Acceptance test | Status |
| --- | --- | --- | --- | --- |
| T-15 | Data layer that sets tenant context per transaction | Data DC-73 | A transaction without context fails; connection reuse never leaks context | Unknown |
| T-16 | Outbox writer and relay; inbox deduplication | Structure G-09, G-10, D-03, D-04 | Killing the process between commit and publish loses no event; redelivery produces one effect | Unknown |
| T-17 | Idempotency middleware with payload binding | Structure M-01 step 10; Data C-15 | Same key with a different payload is rejected; same key and payload replays the stored response | Unknown |
| T-18 | Resilience decorators with enforced order | Structure R-01 | A composition test fails if the order differs or a timeout is missing | Unknown |
| T-19 | Cache client enforcing tenant keys and version tombstones | Data DC-152, DC-153 | A key without a tenant is rejected; a stale fill after invalidation is refused | Unknown |
| T-20 | Placement map, directory and router | Data DC-77, DC-84, DC-28 | Routing works with a stale cache by re-reading on rejection; no hash-modulo routing | Unknown |
| T-21 | Tenant move orchestrator | Data DC-88 | Rehearsal of all nine steps passes; forced verify failure leaves the source authoritative | Unknown |

### I.4 Registries and operations

| ID | Capability | Enforces | Acceptance test | Status |
| --- | --- | --- | --- | --- |
| T-22 | Parameter registry validator | Integration 0.6, Measurement M-R1 to M-R6 | A parameter without a source or a measurement record fails CI | Unknown |
| T-23 | Measurement pipeline | Measurement M-S2 | Recomputes a parameter from its record and opens a PR; CI rejects a value that does not match its record | Unknown |
| T-24 | `integrations.yml` validator with generated egress, secrets and alerts | Integration XIII | An unregistered host is blocked; an unregistered secret fails the audit | Unknown |
| T-25 | Integrity-check scheduler with primary confirmation | Data DC-120 to DC-123 | A violation seen only on a lagging replica is not alerted; a real one is | Unknown |
| T-26 | Evidence store linked to releases | Integration I-188 | A release without its check, test and review evidence is blocked | Unknown |

## Part II: Measurements and Instrumentation

Every parameter is blocked until its inputs are measured (Integration Contract 0.6). These are the measurements the formulas need, the instrumentation that produces them, and the formulas they unlock.

### II.1 Request path

| ID | Measurement | Instrumentation needed | Unlocks | Status |
| --- | --- | --- | --- | --- |
| N-01 | Latency histogram per adapter, per route and per hop, with bucket bounds meeting the declared precision | Client-side histograms at every adapter (Measurement Part 0.4) | M-41, M-42, M-43, E-07, E-11 | Unknown |
| N-02 | Peak arrival rate per route and per dependency | Request counters at fixed intervals; peak quantile per business cycle | M-58, M-72, E-03, E-65 | Unknown |
| N-03 | Error rate by kind per dependency | Error counters labelled by kind (Integration XII.1) | M-10, M-23, M-61 | Unknown |
| N-04 | Transient-failure episode durations | Episode detection from error streams | M-56, M-62 | Unknown |
| N-05 | In-flight concurrency per dependency | In-flight gauges | M-65, E-01 | Unknown |
| N-06 | Load-test latency versus load curve, open loop | Load generator recording intended send time | M-71, E-10 | Unknown |

### II.2 Database

| ID | Measurement | Instrumentation needed | Unlocks | Status |
| --- | --- | --- | --- | --- |
| N-07 | Connection hold time per operation | Pool metrics | M-67, E-12 | Unknown |
| N-08 | Query statistics: rows examined versus returned, planning time | Database statement statistics | E-17, E-54 | Unknown |
| N-09 | Buffer hit ratio and working-set size | Database and table I/O statistics | E-18, E-19 | Unknown |
| N-10 | Dead rows, vacuum progress, oldest transaction age, transaction-ID consumption rate | Vacuum and transaction statistics | E-20, E-21 | Unknown |
| N-11 | Log generation rate, archive throughput, replication slot lag | WAL and archiver metrics | E-24, E-26 | Unknown |
| N-12 | Replication lag and replay throughput per replica | Replica lag metrics in seconds and bytes | M-121, M-168, E-22, E-25 | Unknown |
| N-13 | Synchronous commit latency per standby | Commit timing with standby acknowledgements | E-23 | Unknown |
| N-14 | Maintenance time per partition size | Timed maintenance on production-shaped data | M-163, E-51 | Unknown |
| N-15 | Per-tenant usage vector (storage, write rate, read rate, connections, replication volume) | Usage attribution by tenant | M-160 to M-165 | Unknown |

### II.3 Async, cache and recovery

| ID | Measurement | Instrumentation needed | Unlocks | Status |
| --- | --- | --- | --- | --- |
| N-16 | Outbox age, inbox depth and age, consumer lag as age | Age metrics on outbox and inbox tables; event timestamps | M-100, M-101, E-34 | Unknown |
| N-17 | Cache hit ratio per key family, invalidation lag, stale-sample rate, eviction rate | Cache client metrics; sampler (DC-161) | E-65 to E-70 | Unknown |
| N-18 | Miss-ratio curve per cache | Sampled key trace with simulated sizes | E-68 | Unknown |
| N-19 | Restore throughput, replay throughput, restore duration | Restore drills (Part III) | E-28, E-29 | Unknown |
| N-20 | Failover phase durations | Failover drills | E-46, M-123 | Unknown |
| N-21 | Vendor quota usage and cost per tenant | Adapter metrics with tenant attribution | M-90 to M-96 | Unknown |
| N-22 | Clock drift on every host | Time-sync monitoring | M-113 | Unknown |

Each measurement is stored with a record (Measurement Part XIV). A dashboard number without a stored query, window and sample size does not count as a measurement.

## Part III: Drills, Rehearsals and Evidence

Recovery paths that have never run are assumptions. Each drill below proves one failure mode and produces a stored artifact; the interval comes from Measurement M-142, plus a rerun after any change to the path it tests.

| ID | Drill | Proves | Pass criteria | Evidence artifact | Status |
| --- | --- | --- | --- | --- | --- |
| D-01 | Full restore from backup to a chosen point in time | Backups are usable; restore time is known | Restored data passes row counts and `FLOW_CHECK_*`; time recorded (E-28) | Restore report with timings and checks | Unknown |
| D-02 | Primary failover | Single writer through failover; reconnect works | Old primary fenced before promotion; no write accepted twice; RPO and RTO recorded (E-22, E-29) | Failover report with phase timings | Unknown |
| D-03 | Reconciliation after restore or failover | External state matches ours before effects resume | Every integration with external state reconciled; discrepancies resolved (Integration XVII.3) | Reconciliation report per integration | Unknown |
| D-04 | Tenant move rehearsal, including forced verify failure | Moves are safe and reversible | Nine steps complete; forced failure leaves source authoritative (DC-88) | Move report with freeze time (E-50) | Unknown |
| D-05 | Cache loss | Database survives or degrades as declared | E-77 holds, or the declared degraded mode engages; warm-up stays within E-73 | Load report during cache outage | Unknown |
| D-06 | Dependency outage game day per critical integration | Declared degradation mode works | Mode engages; alerts fire within E-45; recovery ramps without overload | Game-day report | Unknown |
| D-07 | Erasure and tenant offboarding rehearsal | Every copy is reached | Every registered copy returns proof; an unregistered copy is detected (DC-144) | Erasure report with per-copy proof | Unknown |
| D-08 | Migration on a production-shaped snapshot | Migrations are safe at real size | Lock time, replica lag and duration within bounds (XI.2) | Migration bundle evidence | Unknown |
| D-09 | Collation or OS image change rehearsal | Index order survives platform upgrades | Index integrity checks pass after the change; unique constraints still reject duplicates (P-07) | Integrity check report | Unknown |
| D-10 | Break-glass rehearsal | Elevated access is controlled and audited | Access granted only with an incident; audit record complete; access revoked on time | Audit extract | Unknown |

A drill that fails is a success of the drill: it found a gap. It opens an incident-grade ticket and is rerun after the fix.

## Part IV: Declared Decisions

The contracts compute everything except a small set of choices that only the business, security or architecture owners can make. Each needs an ADR (decision record) with owner and date before the parameters that depend on it can be derived.

| ID | Decision | Decided by | Unlocks | Status |
| --- | --- | --- | --- | --- |
| A-01 | SLO targets per route (availability and latency) and SLO period | Product and business owner | Error budgets, alerts, budgets per hop (E-42 to E-45, M-41) | Unknown |
| A-02 | Unavailability budget split across dependencies | Architecture owner | Required availability per dependency (M-16a) | Unknown |
| A-03 | Durability class and RPO, RTO per data class | Business and compliance owners | Synchronous replication, backup design, drills (DC-95, E-22 to E-29) | Unknown |
| A-04 | Retention periods and erasure deadlines with legal sources | Compliance owner | Retention jobs, backup retention (DC-131, M-170) | Unknown |
| A-05 | Maximum staleness per data type (including permission revocation time) | Product and security owners | Cache TTLs, replica reads, projections (E-69, M-118, M-120) | Unknown |
| A-06 | Tenant isolation tiers and their triggers (s\_max, I\_max, k\_max) | Architecture and commercial owners | Tier placement, moves, rebalancing (DC-70, M-161 to M-165) | Unknown |
| A-07 | Accepted risks: α, false-trip and false-close risks, collision probability, stale-cache rate | Architecture owner | Statistical gates (M-02, M-61, M-63, M-125, DC-161) | Unknown |
| A-08 | Shadow and canary promotion limits | Architecture and product owners | Change gates (M-130 to M-135) | Unknown |
| A-09 | Waiver limits and break-glass procedure | Architecture and security owners | Exceptions (Integration 0.5, M-144, M-145) | Unknown |
| A-10 | Critical-table classification per project | Data owner and architecture owner | Part I-A rules (DC-15 to DC-19) | Unknown |
| A-11 | Planning horizon and growth assumptions, with the trend they come from | Architecture owner | Capacity, partitions, shards (M-72, E-52, E-56) | Unknown |
| A-12 | Maximum tolerated undetected time per control | Risk owner | Review, verification and reconciliation intervals (M-140, E-32, M-111) | Unknown |

A decision recorded without its reason and source is treated as missing (Measurement M-R2).

## Part V: Ownership, Process and People

Tools and numbers decay without people who own them. These are the roles and routines the contracts assume exist.

| ID | Gap | What it requires | Acceptance test | Status |
| --- | --- | --- | --- | --- |
| O-01 | Contract owner | One named owner per contract who approves changes and versions | Every contract change in history has the owner's approval | Unknown |
| O-02 | Architecture reviewer pool | Reviewers for the two-person rule on boundary, data and security changes | No boundary change merged with a single reviewer | Unknown |
| O-03 | Feature and integration ownership | `CODEOWNERS` for every feature, integration and critical table; on-call route per owner | Ownership check passes (Integration I-189) | Unknown |
| O-04 | Data owner per critical table | A person who signs Part I-A reviews and classifications | Every critical table has a named owner | Unknown |
| O-05 | Incident and break-glass process | Incident levels S1 to S3, break-glass approval path, follow-up deadline | D-10 drill passes | Unknown |
| O-06 | Waiver process | Register, approval by two owners, expiry, renewal limits | An expired waiver blocks deploys in a test | Unknown |
| O-07 | Review cadence | Scheduled reviews of integrations, permissions, waivers, parameters, drills | Review records exist at the intervals from M-142 | Unknown |
| O-08 | Onboarding and training | Engineers and agents know where rules live and how checks report them | New engineers pass a short exercise: fix a seeded violation from its CI message | Unknown |
| O-09 | Agent instructions | AI agents load the contracts and refuse boundary work without registry entries | An agent asked to bypass a rule stops and asks | Unknown |
| O-10 | Metrics of adoption | Maturity level per rule (Part 0.2) tracked over time | A dashboard of rule counts per level exists and is reviewed | Unknown |

## Part VI: Adoption Roadmap

Six phases, each entered only when the previous phase's exit evidence exists. No phase has a date in this document; durations depend on what the assessment finds.

```text
PHASE 0  ASSESS        every register item has a status with evidence
   │
PHASE 1  STOP NEW HARM  the cheapest gates that block new violations of the highest-risk rules
   │
PHASE 2  CRITICAL DATA  critical tables, tenancy and security reach L1, then L3
   │
PHASE 3  BOUNDARIES     outbox, idempotency, integrations registry, contract compatibility
   │
PHASE 4  NUMBERS        measured parameters replace every declared-but-unmeasured value
   │
PHASE 5  SCALE          partitioning, sharding, tenant moves, cache tiers: only when a measured trigger fires
```

| Phase | Work (register IDs) | Exit evidence |
| --- | --- | --- |
| 0 Assess | Every T-, N-, D-, A- and O- item assessed; critical tables classified (A-10) | Register complete with evidence links; owners named (O-01 to O-04) |
| 1 Stop new harm | T-06 ratchet, T-09 migration linter, T-08 catalog checker for named constraints and forced RLS, T-11 error-map coverage, T-12 drift checker, T-15 tenant-context data layer | Every new merge passes these gates; seeded violations fail; existing violations listed in the ratchet file |
| 2 Critical data | Part I-A applied to critical tables; T-07, T-10, T-13, T-14; drills D-01, D-02, D-08; decisions A-01, A-03, A-04 | Critical tables at L3; restore and failover timings recorded; production-shaped migrations passing |
| 3 Boundaries | T-02 to T-05, T-16 to T-18, T-24; drills D-03, D-06, D-07; decisions A-05, A-09 | No unregistered integration; no event lost in kill tests; erasure rehearsal passes |
| 4 Numbers | N-01 to N-22; T-22, T-23, T-25, T-26; decisions A-02, A-07, A-08, A-11, A-12 | Every parameter in use has a measurement record; CI recomputes them; evidence attached to releases |
| 5 Scale | T-19 to T-21; drills D-04, D-05, D-09; decision A-06; Data Parts VIII, IX-A | Entered per project only when M-161, M-163, M-165, E-66 or E-77 shows the need; exit is the passing rehearsal |

### Why this order

- Phase 1 comes first because each of its gates is small and stops the incidents that are hardest to undo: locked tables, cross-tenant writes, unmapped errors, privilege drift.
- Critical data comes before boundaries because a correct boundary in front of an unprotected table still loses data.
- Numbers come after enforcement because measuring is wasted if nothing enforces the values.
- Scale comes last and only on evidence, because sharding and tenant moves are the most complex capabilities and the easiest to build too early.

## Part VII: Evidence Pack and Competitor Comparison

The contracts become a competitive advantage only when they produce evidence a buyer or auditor can check. This part maps typical assurance questions to the artifacts that answer them, and gives a comparison template that accepts only sourced claims.

### VII.1 Assurance questions and the evidence that answers them

| Buyer or auditor question | Evidence artifact | Produced by |
| --- | --- | --- |
| How is one customer's data kept from another's? | Catalog check results (forced RLS on every tenant table), tenancy test results, cross-tenant test logs | T-08, T-15, DC-141 |
| How fast can you recover, and how much data can you lose? | Restore and failover drill reports with measured RTO and RPO | D-01, D-02, E-22, E-29 |
| Are backups actually restorable? | Restore test history sized by E-31 | D-01 |
| Who can access production data, and how is that controlled? | Role model, grants drift reports, break-glass audit extracts | T-12, D-10, Data XIII-A |
| How are logs and records retained, and how is personal data erased? | Retention declarations with legal sources, erasure rehearsal reports | A-04, D-07 |
| How do you change the system without outages? | Migration evidence on production-shaped data, wave rollout records | D-08, T-09, T-10 |
| How do you handle third-party failures? | Game-day reports, degradation mode declarations, integration registry | D-06, T-24 |
| How do you know the numbers you promise are real? | Measurement records with queries, windows and sample sizes | T-23, Part II |
| How do you prove all of this per release? | Evidence store entries linked to releases | T-26 |

### VII.2 Competitor comparison template

Comparisons are only as good as their sources. A competitor claim enters this table only with a public source (contract terms, certifications, published documentation, incident reports, procurement responses you are entitled to see), and "not stated" is a valid entry. Our own column takes only evidence from VII.1.

| Capability | Our evidence (link) | Our maturity (L0 to L4) | Competitor A claim | Source | Competitor B claim | Source |
| --- | --- | --- | --- | --- | --- | --- |
| Tenant isolation enforced by the database |  |  |  |  |  |  |
| Measured RPO and RTO from drills |  |  |  |  |  |  |
| Tested backup restores |  |  |  |  |  |  |
| Least-privilege access with audited break-glass |  |  |  |  |  |  |
| Retention and erasure with proof |  |  |  |  |  |  |
| Zero-downtime schema changes |  |  |  |  |  |  |
| Third-party failure handling |  |  |  |  |  |  |
| Certifications and audits held |  |  |  |  |  |  |
| Delivery speed (time from request to production) |  |  |  |  |  |  |
| Price model |  |  |  |  |  |  |

The last two rows are deliberate: if competitors win on delivery speed or price, rigor alone will not close the gap, and the roadmap's scoping (Part VIII) must protect delivery speed.

### VII.3 Rules for using the pack

- Never claim a capability below L3 to a buyer; a claim without a drill is a promise, not evidence.
- Evidence older than its drill interval (M-142) is refreshed before it is shown.
- Personal data, secrets and internal hostnames are removed from any artifact shared externally (Data DC-177).

## Part VIII: Adoption Risks, Scoping and Scorecard

The contracts can fail by being ignored or by being applied so uniformly that delivery stalls. Scoping by risk keeps full rigor where it pays and a light touch elsewhere.

### VIII.1 Adoption risks

| Risk | How it shows | Mitigation |
| --- | --- | --- |
| Rules without gates | Contracts cited in reviews but violated in code | Phase 1 before any new rule; maturity dashboard (O-10) |
| Everything blocked by unmeasured parameters | Teams cannot ship because no value has a source | Measure only the parameters on the paths being changed (Phase 4 is incremental); declared values with ADRs bridge until measured |
| Uniform rigor on low-risk services | Velocity drops; teams route around the process | Scoping tiers (VIII.2) |
| Tool sprawl | Many partial tools, none passing acceptance | One `check` entry point (T-01); acceptance tests per tool |
| Ownership gaps | Alerts and waivers go unanswered | O-01 to O-04 before Phase 1 exits |
| Contract drift across projects | Projects pin different versions and diverge | Version pins in manifests; upgrade PRs tracked per project |
| False confidence from documents | Claims made to buyers without drills | VII.3: nothing below L3 is claimed |

### VIII.2 Scoping tiers

| Tier | Applies to | Required maturity |
| --- | --- | --- |
| Critical | Critical tables (DC-15), tenancy, security, provisioning flows, audit, recovery paths | L4 for every applicable rule |
| Standard | Customer-facing services and data not classified critical | L1 for every rule; L2 for parameters on user paths; L3 for recovery |
| Light | Internal tools, prototypes, batch jobs without external effects | L1 for structure, security and migration rules only |

A service moves up a tier as soon as it gains critical data, external effects or customer traffic; it never moves down without the architecture owner's approval.

### VIII.3 Scorecard

Fill one per project at each assessment. Each line is answered with a status and an evidence link.

- [ ] Register assessed; owners named (Phase 0)
- [ ] Ratchet, migration linter, catalog checker, error-map coverage and drift checker gating every merge (Phase 1)
- [ ] Tenant context set per transaction; cross-tenant tests passing
- [ ] Critical tables classified and at L3
- [ ] Restore and failover drills passed, with measured RPO and RTO
- [ ] Outbox and idempotency on every effectful operation; kill tests passing
- [ ] Every integration registered; unregistered egress blocked
- [ ] Every parameter in use has a measurement record; CI recomputes it
- [ ] Evidence attached to every release
- [ ] Scale capabilities built only where a measured trigger fired
- [ ] Maturity dashboard reviewed at the declared interval

## Appendix: Traceability

Every register item exists because a contract rule needs it; removing an item means the rules it serves fall back to L0.

| Register items | Contract rules served |
| --- | --- |
| T-01 to T-06 | Structure Contract G-01 to G-13, F-04, S-01, XII; Integration Contract I-03, I-08, I-14, I-31, I-32 |
| T-07 to T-14 | Data Contract DC-10 to DC-19, DC-50 to DC-56, DC-105, DC-110 to DC-119a, DC-170 to DC-177 |
| T-15 to T-21 | Data Contract DC-28, DC-73, DC-77, DC-84, DC-88, DC-152, DC-153; Structure Contract D-03, D-04, R-01, M-01 |
| T-22 to T-26 | Integration Contract 0.6, XIII, XIV, I-188; Measurement Contract M-R1 to M-R6, M-S1 to M-S3; Data Contract DC-120 to DC-123 |
| N-01 to N-22 | Measurement Contract Parts I to XV; Data Contract Appendices A and B |
| D-01 to D-10 | Integration Contract I-114, XVII.3; Data Contract DC-88, DC-95, DC-96, DC-113, DC-144, DC-157, P-07; Integration Contract 0.5 |
| A-01 to A-12 | Measurement Contract Appendix A.2; Data Contract Appendix A.6; Integration Contract 0.5 and 0.6 |
| O-01 to O-10 | Integration Contract 0.5, I-11, I-124, I-189; Structure Contract Part 0 |
