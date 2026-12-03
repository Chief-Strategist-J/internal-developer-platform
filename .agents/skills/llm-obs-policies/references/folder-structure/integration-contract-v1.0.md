# Integration Contract v1.0

Nov 28, 2026 · @Chief

## Header and Scope

This contract governs every place where code crosses a boundary it does not own: another feature, another package or service, a third-party platform, or infrastructure control planes. Its goal is that any integration can be added, changed or removed without breaking existing consumers.

```yaml
---
agent_role: "Integration Architect & Boundary Compliance Enforcer"
trigger: "ON_REFERENCE | ON_INTEGRATION_CREATION | ON_CONTRACT_CHANGE | ON_DEPENDENCY_CHANGE"
scope: "Cross-feature, cross-package, third-party, inbound partner, infrastructure control-plane and data integrations"
mode: "Zero-compromise. MUST blocks merge and deploy; MAY informs; no SHOULD rules (Part 0.5)"
contract_version: "1.0.0"
companion: "Package & Feature Structure Contract 3.0.0"
source_of_truth: "integrations.yml (package) + context.yml (feature)"
---
```

**Relation to the Structure Contract.** The Structure Contract 3.0 decides *where code lives*. This contract decides *how code behaves at a boundary*. Rule levels, precedence, waivers and the ratchet from Structure Contract Part 0 apply here unchanged. Where both contracts speak, the stricter rule wins.

### The seven integration classes

Every integration belongs to exactly one class. The class decides which Part applies.

| Class | Example | Who controls the other side | Breaks you by | Part |
| --- | --- | --- | --- | --- |
| 1. Cross-feature | GitOps reconciliation asks RBAC to authorize | Your team, same deploy | Interface change, shared data | II |
| 2. Cross-package / internal service | Workload API calls Cluster API | Your org, separate deploy | Version skew, partial rollout | III |
| 3. Outbound third-party | Payment, email, LLM, identity provider, SIEM | A vendor | Outage, quota, silent API change, deprecation | IV |
| 4. Inbound integration | Webhooks, partner calls, callbacks | A vendor or partner | Forged, replayed, out-of-order, bursty requests | V |
| 5. Infrastructure control plane | Kubernetes API, cloud provider APIs, Argo CD, Terraform | Platform team or cloud provider | Drift, ownership conflict, rate limits, blast radius | VI |
| 6. Data integration | CDC, shared topics, exports to warehouse, backfills | Mixed | Schema drift, duplicates, PII leakage | VII |
| 7. Runtime infrastructure | Databases, brokers, caches, object storage | Platform team | Failover, saturation, version upgrade | VI, IX |

**How to read this contract.** Parts 0, I, VIII–XIV apply to every class. Parts II–VII are class-specific. Every rule has an ID prefixed `I-` and maps to an enforcement check in Part XIV.

### Diagram and placeholder conventions

Every ASCII diagram and tree in this contract uses the same notation. Nothing in a diagram is an example value; every name in braces is declared by you in the registry.

```text
NOTATION
├── {name}        placeholder: a value you declare in integrations.yml or integration-policy.yml
├── `param.key`   a declared parameter from Part 0.6; this contract supplies no default
├── [ext]         language file extension (Structure Contract 3.0, Appendix A)
├── (Rnn)         Structure Contract 3.0 role number, e.g. (R11) adapter, (R16) lifecycle
├── ◄ GEN         generated from the registry; hand edits fail CI
├── ──►           synchronous call or control flow
├── ══►           asynchronous message or event
├── ✓  / ✗        required / forbidden
└── STOP          the flow ends; nothing is built or sent
```

## Part 0: Classifying an Integration Before Building It

Before any code is written, an integration is classified, placed in a trust zone, given exactly one owning feature, and registered; an unregistered integration fails CI.

### 0.1 The design questions (I-00, MUST)

Answer these in the integration's registry entry (Part XIII) before implementation:

1. **Class.** Which of the seven classes (Header table)?
2. **Direction.** Outbound (we call), inbound (they call), or bidirectional (two registry entries).
3. **Channel.** ASK (synchronous), TELL (event), SHARE (copy of data), or RECONCILE (declarative desired state, Part VI).
4. **Criticality.** What happens to our users when the other side is down for 5 minutes, 1 hour, 1 day? The answers decide the degradation mode (Part IX).
5. **Data.** Which data classes cross the boundary (public, internal, personal, secret)? In which region does the other side store them?
6. **Contract.** Where is the contract, who owns it, how is it versioned, and how will we learn about changes?
7. **Identity.** How does each side prove who it is, and with what minimum privilege?
8. **Exit.** How would we remove or replace this integration? If the answer is "rewrite many features", the adapter boundary is wrong.

### 0.2 Trust zones (I-01, MUST)

| Zone | Who is on the other side | What we trust | What we never trust |
| --- | --- | --- | --- |
| Z0 In-process | Another feature in the same deployment | Types, kernel contracts | Its data model or tables |
| Z1 Internal | Another package or platform service in our organization | Authenticated workload identity | Payload validity, availability, version |
| Z2 Partner | Contracted third party with credentials we issued or received | Authenticated identity after signature or token check | Payload content, ordering, uniqueness, rate |
| Z3 Public | Internet, unauthenticated callers, vendor content we cannot verify | Nothing | Everything |

- Data entering from a lower-trust zone MUST pass an anti-corruption adapter that validates and maps it into our types before any service sees it.
- Data leaving to a lower-trust zone MUST pass an egress mapping that removes fields the receiver is not entitled to.
- A zone is a property of the connection, not of the vendor: the same vendor can be Z2 for a signed webhook and Z3 for content inside it (user-provided text, URLs, files).

&#91;embedded content: trust zones · Z3 to Z0, one adapter per crossing\]

Trust narrows toward the core: whatever zone data comes from, it reaches a feature service only through the owning adapter, and leaves only through the same adapter's egress filter.

### 0.3 Ownership (I-02, MUST)

- Every integration has exactly one owning feature. The adapter, its ports, its credentials reference, its tests and its runbook live in or are referenced from that feature.
- If several features need the same third-party system, the owning feature exposes it through a kernel capability or events (Structure Contract Part IV). Other features never hold their own client to the same vendor account.
- Every integration has an owning team in `CODEOWNERS` and an on-call route. "Shared" or ownerless integrations are forbidden.

### 0.4 The decision flow

```text
START: the change reads, writes, calls or configures something this feature does not own
│
├── Q1  Same package, another feature?
│       └── yes ──► CLASS 1    Part II    kernel capability │ port + bridge │ event │ projection
├── Q2  Another package or service in our organization?
│       └── yes ──► CLASS 2    Part III   published contract + generated client
├── Q3  We call a vendor or partner API?
│       └── yes ──► CLASS 3    Part IV    capability port + vendor adapter + idempotency key
├── Q4  A vendor or partner calls us?
│       └── yes ──► CLASS 4    Part V     verify ──► store ──► acknowledge ══► process
├── Q5  We change infrastructure or platform state?
│       └── yes ──► CLASS 5/7  Part VI    declarative desired state + one writer per field
├── Q6  We move bulk data or streams?
│       └── yes ──► CLASS 6    Part VII   data contract + throttled, replay-marked flows
├── several yes ──► one registry entry per matching class
└── none match  ──► STOP: classify with the architecture owner first

THEN, FOR EVERY CLASS, IN ORDER
│
├── 1  Part 0.1    design questions answered
├── 2  Part 0.6    parameters declared with sources; integrations.yml entry = proposed
├── 3  Part VIII   identity, secrets, network
├── 4  Part IX     degradation mode + deadline budget
├── 5  Part X      change phase + rollback safety
├── 6  Part XI     tests at all five layers
├── 7  Part XII    signals, SLO, runbook
├── 8  Part XVII   lifecycle-level risks
└── any step incomplete ──► STOP: nothing is merged (Part 0.5)
```

### 0.5 Zero-compromise enforcement policy (I-19, MUST)

This contract is written for systems people pay to depend on. Its default is refusal: whatever is not declared, verified and owned does not ship.

**1. Levels.** Every rule in Parts I–XVII is MUST unless it is explicitly labelled MAY. There are no SHOULD rules in this contract.

**2. Deny by default.** An endpoint, egress host, secret, credential scope, webhook route, topic, controller or cloud permission that is not declared in `integrations.yml` is blocked by policy, not merely flagged.

**3. Non-waivable rules.** No waiver, exception or deadline pressure can suspend these:

| Area | Non-waivable rules |
| --- | --- |
| Timeouts, retries, idempotency | I-04, I-05, I-14, I-43 |
| Input validation, data classes, region | I-07, I-12, I-140 to I-145 |
| Identity, secrets, transport | I-09, I-80, I-81, I-82, I-83, I-146 to I-149 |
| Inbound safety | I-51, I-56 |
| Infrastructure ownership and protection | I-61, I-63, I-162 to I-168 |
| Coordination, tenancy, time | I-150 to I-161 |
| Change safety | I-102, I-103 |
| Audit and evidence | I-85, I-188 |
| Lifecycle-level risks (Part XVII) | I-170 to I-187, I-189 |

**4. Other waivers.** Duration and renewals are bounded by policy.waiver.max\_duration and policy.waiver.max\_renewals (Part 0.6); approved by both the architecture owner and the security owner, recorded in the registry with a tracking issue. An expired waiver fails CI and blocks deploys of that package.

**5. Two-person rule.** Every change to a boundary (adapter, contract, registry entry, permission, controller ownership, migration on a shared contract) needs approval from the integration owner and from an architecture reviewer who is not the author.

**6. Gates are blocking.** CI checks in Part XIV run without `allow-failure`. A failed gate is never bypassed by re-running until green, by merging with admin rights, or by disabling a check in the same PR. The only bypass is break-glass (rule 8).

**7. No production traffic without the launch checklist.** An integration reaches production only when Appendix A.3 is complete and linked from its registry entry.

**8. Break-glass.** Bypassing any gate requires an open incident, a named approver from the on-call leadership rotation, an audit record, and a follow-up PR within policy.break\_glass.follow\_up\_deadline that either makes the change compliant or reverts it.

**9. Violation severity.**

| Severity | Examples | Consequence |
| --- | --- | --- |
| S1 | Missing signature verification, leaked secret, cross-tenant data path, unprotected deletion of stateful resource | Release blocked, incident opened, fix before any other work on the package |
| S2 | Missing timeout, retries in two layers, unregistered integration, no degradation mode | Merge blocked |
| S3 | Missing dashboard label, stale runbook link, review overdue | Merge blocked for that integration's changes; tracked |

**10. Agents.** AI agents MUST refuse to write boundary code for an integration without a registry entry, MUST NOT weaken, reword or delete any rule in this contract, and MUST stop and ask when a request conflicts with a rule.

### 0.6 Declared parameters: no assumed values (I-19a, MUST)

This contract fixes rules, never numbers. Every duration, threshold, size and interval it refers to is a named parameter that the organization or the integration MUST declare, with the source of the value. CI fails when a referenced parameter is missing or has no source.

**Where parameters live.**

```text
<repository root>/
├── integration-policy.yml       organization-wide parameters (owner: architecture + security)
└── <package>/
    └── integrations.yml         per-integration parameters; may tighten, never loosen, the policy
```

**Every value carries its source.** One of:

```text
source:
├── vendor_doc:   <URL of the vendor page the value is taken from>
├── regulation:   <law, standard or contract clause reference>
├── measured:     <link to the load test or production measurement>
└── decision:     <ADR link, with owner and date>
```

A value without a source is treated as missing. Values are never copied from another integration without re-establishing their source.

**Parameters referenced by this contract.**

| Parameter | Used by | Declared in |
| --- | --- | --- |
| `policy.waiver.max_duration`, `policy.waiver.max_renewals` | Part 0.5 rule 4 | policy |
| `policy.break_glass.follow_up_deadline` | Part 0.5 rule 8 | policy |
| `route.deadline`, `budget.{hop}` | I-04, Part IX.5 | registry |
| `timeout.connect`, `timeout.request` | I-04 | registry |
| `retry.max_attempts`, `retry.backoff`, `retry.budget_ratio` | I-14, Structure Contract R-01 | registry |
| `limits.rps`, `limits.burst`, `limits.tenant_share` | I-13, I-44, I-157 | registry, from vendor documentation |
| `quota.alert_thresholds`, `budget.alert_thresholds`, `budget.monthly` | I-44 | registry |
| `vendor.idempotency_key_lifetime` | I-43, XV.1 | registry, from vendor documentation |
| `vendor.sunset_alert_lead_time` | I-41 | policy |
| `webhook.timestamp_tolerance`, `webhook.vendor_ack_timeout` | I-51, I-52 | registry, from vendor documentation |
| `inbox.retention`, `dlq.retention` | D-04 (Structure Contract), I-154 | registry |
| `deprecation.zero_usage_period`, `deprecation.min_support_window` | I-33, I-105 | policy |
| `data.destructive_change_buffer` | I-74 | policy |
| `secret.rotation_interval`, `secret.rotation_overlap` | I-83, I-149 | registry |
| `certificate.expiry_alert_lead_times` | I-148 | policy |
| `clock.max_drift` | I-161 | policy |
| `saga.deadline`, `saga.step_deadline` | I-151 | registry |
| `shadow.promotion_criteria` | I-22 | registry, per change |
| `slo.success`, `slo.latency` | I-121 | registry |
| `review.integration_interval`, `review.permission_interval` | I-82, I-124 | policy |
| `gameday.interval` | I-114 | policy |
| `broker.max_message_bytes` | I-180 | read from broker configuration |
| `k8s.max_object_bytes` | I-166 | read from cluster configuration |
| `rpo`, `rto` | I-175 | registry |
| `cache.last_known_good_max_age` | I-172 | registry |
| `registry.retired_retention` | I-131 | policy |

Agents MUST NOT fill a missing parameter with a number from memory, from another project, or from a vendor's typical value. They stop and ask for the value and its source.

## Part I: Universal Integration Invariants

These sixteen invariants hold for every class; most production incidents at boundaries come from violating one of the first six.

| ID | Level | Invariant | Reason |
| --- | --- | --- | --- |
| I-03 | MUST | Every boundary crossing goes through one adapter that implements a port we own. Vendor SDK types, wire formats and error types never appear outside that adapter | Vendor changes stay inside one file; replacement is possible |
| I-04 | MUST | Every outbound call has a timeout derived from the caller's remaining deadline. No call waits forever | One slow dependency must not hold threads, connections and user requests |
| I-05 | MUST | Every operation that may be retried, redelivered or replayed is idempotent, by design or by idempotency key | Networks deliver at-least-once; "exactly once" exists only as idempotent effects |
| I-06 | MUST | Every integration declares its degradation mode: fail closed, fail open, serve stale, queue for later, or disable feature (Part IX) | Undeclared degradation becomes an outage or a security hole decided at 3 a.m. |
| I-07 | MUST | Inputs from any other zone are validated against a schema at the adapter before mapping into our types | Bad input is cheapest to reject at the edge |
| I-08 | MUST | Every contract is versioned and changes follow Part X compatibility rules | Unversioned contracts make every change a coordinated release |
| I-09 | MUST | Identities are per workload and least-privilege; credentials are short-lived or rotated and never in code, images or logs (Part VIII) | Boundary credentials are the most valuable thing to steal |
| I-10 | MUST | Every crossing propagates trace context and records a span with dependency name, operation, outcome and latency | You cannot debug what you cannot see across a boundary |
| I-11 | MUST | Every integration has a registry entry, an owner, an SLO or explicit "no SLO", alerts and a runbook (Parts XII, XIII) | Ownerless integrations rot until they fail |
| I-12 | MUST | Data crossing a boundary is classified; personal and secret data crosses only to destinations approved for that class and region | Compliance and residency are boundary properties |
| I-13 | MUST | Rate limits and quotas of the other side are known, encoded in the adapter (client-side limiting) and alerted on before they are hit | Hitting a vendor quota is an outage you scheduled yourself |
| I-14 | MUST NOT | Retries happen in more than one layer of a call path, or without backoff, jitter and a budget | Retry amplification turns a brownout into a full outage |
| I-15 | MUST | Every integration can be disabled at runtime by a kill switch without a deploy | The fastest mitigation for a misbehaving dependency is turning it off |
| I-16 | MUST | Changes that alter behaviour at a boundary ship behind a flag or a versioned path and can be rolled back independently of other changes | Boundary changes are the hardest to roll back after the fact |
| I-17 | MUST | Use asynchronous (TELL) across boundaries. Synchronous (ASK) is allowed only with a registry justification that the caller cannot proceed without the answer | Async decouples availability; sync multiplies it |
| I-18 | MUST | Infrastructure changes use declarative reconciliation (desired state + controller). Imperative sequences only under Part VI.1's exception, through an audited workflow | Reconciliation is self-healing and idempotent by construction |

### I.1 Availability arithmetic (why I-17 matters)

A synchronous chain is only as available as the product of its parts. A request that synchronously depends on five services that each achieve 99.9% has at most about 99.5% availability before counting its own failures. Each added ASK lowers your ceiling; each TELL removes a dependency from the request path.

```latex
A_{\text{chain}} = \prod_{i=1}^{n} A_i \qquad 0.999^{5} \approx 0.995
```

## Part II: Cross-Feature Integration (Class 1)

The compiler catches broken signatures between features, but not broken behaviour; this part makes behavioural changes safe through impact analysis, conformance suites, shadow mode and expand/contract.

Structure Contract Part IV defines the channels (ASK through kernel capabilities or consumer ports plus bridges, TELL through the outbox, SHARE through projections). This part defines how to change them.

### II.1 Impact analysis before any change (I-20, MUST)

- Before changing a kernel capability, a bridge-facing export, or an event, run `graph-scan` and list every consumer from `context.yml` (`asks:`, `events.consumes:`, `projections:`).
- The PR description includes that list. `CODEOWNERS` on `src/shared/kernel/capabilities/*` and `contracts/asyncapi/*` requires approval from each consuming feature's owner for breaking or behavioural changes.
- A change with zero listed consumers still needs the scan output attached, so reviewers can see it was checked.

### II.2 Capability conformance suites (I-21, MUST)

- Every kernel capability ships a conformance test suite in `src/shared/kernel/capabilities/{name}/conformance/` describing its behavioural contract: inputs, outputs, error kinds, idempotency, latency class.
- The providing feature runs that suite against its implementation. A second implementation (remote adapter after extraction, fake for tests) runs the same suite.
- Consumers write tests against the capability's fake, which also passes the suite. This is how in-process integrations stay honest after extraction.

### II.3 Kinds of change and how to ship them

| Change | Example | How to ship without breaking |
| --- | --- | --- |
| Additive signature | New optional field on a capability request | Direct; conformance suite gains a case |
| Breaking signature | Rename or remove a method | Expand/contract: add `CheckV2`, provider implements both, consumers migrate one by one, remove `Check` when the scan shows zero users |
| Behaviour tightening | Authorization starts denying a previously allowed action | Shadow mode first (II.4), then flag-gated enforcement per tenant, then default on |
| Behaviour loosening | Validation accepts more inputs | Check every consumer that relied on the rejection; ship behind a flag |
| Event schema | Covered by Structure Contract X-07 | New version, dual-publish window |
| Provider swap | Authorization moves to a new policy engine | Dual-run: both evaluate, old one decides, differences logged, then switch (II.5) |
| Feature removal | Retiring a capability provider | Structure Contract XIII.4; plus a replacement provider or an explicit removal from all consumers first |

### II.4 Shadow mode (I-22, MUST for every behaviour change at a boundary)

- New logic runs beside the old one on real traffic. The old result is returned; the new result is only compared and logged as a metric (`shadow.mismatch{capability,reason}`).
- Shadow mode MUST NOT cause side effects: no writes, no events, no outbound calls with effects.
- Promotion criteria are written before starting: declared in the registry as shadow.promotion\_criteria, with every mismatch class explained.

### II.5 Dual-run for provider swaps (I-23, MUST)

```text
                    ┌──────────────────────────────────────────────┐
  consumer ───────► │ bridge  (src/app/bridges/)                   │
                    │ owns: comparison, switch flag                │
                    └───────┬──────────────────────────────┬───────┘
                            │ ──► decides                  │ ──► shadow call
                            │     result IS returned       │     own timeout, no side effects
                            ▼                              ▼     result NOT returned
                    ┌───────────────┐              ┌───────────────┐
                    │ old provider  │              │ new provider  │
                    └───────┬───────┘              └───────┬───────┘
                            └──────────► compare ◄─────────┘
                                            │
                                            ▼
                          metric  shadow.mismatch{capability, reason}
                          switch  runtime flag on the bridge; reversible without a deploy
```

- The bridge owns the comparison. The new provider's latency is excluded from the request path (fire-and-forget with its own timeout, or replayed asynchronously from logs).
- The switch is a runtime flag on the bridge, reversible without a deploy.

### II.6 Things that look harmless and are not

- **Changing error kinds.** Turning `not_found` into `rejected` changes consumers' retry and degradation behaviour. Treat as a breaking behaviour change.
- **Changing latency class.** A capability that was in-memory becoming a remote call breaks consumers' deadline budgets. Declare `latency_class` in the capability and treat changes as breaking.
- **Adding a synchronous dependency inside a provider.** Feature B starting to ASK feature C makes every consumer of B depend on C. Structure Contract X-06 (depth ≤ 2) catches this; the PR must show the new graph.

## Part III: Cross-Package and Internal Service Integration (Class 2)

Two deployables never release at the same instant, so every change between them must work with the previous version of the other side in both directions; consumer-driven contract tests prove that before deploy.

### III.1 Contracts and clients (I-30, MUST)

- The provider package publishes its contract in `contracts/{format}/{feature}/v{n}/` (Structure Contract Part II).
- Consumers use a client generated from that contract into `src/infra/clients/{provider}/generated/`, pinned to a contract version in the consumer's lock file. Hand-written clients for internal APIs are forbidden.
- Generated clients contain transport only. Retries, caching, mapping to domain types and degradation live in the consumer's adapter (Structure Contract R-01), never in a shared client library.
- Shared libraries between packages MAY contain only pure code (types, validation, math) under semantic versioning. A shared library containing business logic or network clients creates a distributed monolith and is forbidden.

### III.2 Version skew (I-31, MUST)

During a rolling deploy, old and new versions of both sides run at once.

```text
                         CONSUMER VERSION
                 ┌────────────────┬────────────────┐
                 │      N-1       │       N        │
┌────────────────┼────────────────┼────────────────┤
│ PROVIDER  N-1  │  ✓ current     │  MUST work     │
│                │                │  (1)           │
├────────────────┼────────────────┼────────────────┤
│ PROVIDER  N    │  MUST work     │  ✓ target      │
│                │  (2)           │                │
└────────────────┴────────────────┴────────────────┘
(1) consumer N tolerates the old provider: new fields optional, new calls behind flags
(2) provider N serves old consumers: nothing removed, renamed or retyped
```

- A provider change MUST serve consumers built against the previous contract version.
- A consumer change MUST work against the provider's previous version (new fields optional, new endpoints feature-flagged until the provider is deployed).
- Requests and events MUST be accepted with unknown fields (ignore, never reject) and MUST NOT depend on field order.
- Enum additions are breaking for consumers that switch exhaustively. Consumers MUST handle unknown enum values with a default branch; providers announce enum additions as MINOR changes.

### III.3 Consumer-driven contract tests (I-32, MUST for synchronous APIs and events)

- Each consumer publishes the interactions it relies on (requests it sends, fields it reads) as a contract file to a broker or the provider's repository.
- Provider CI replays every consumer's contract against the new build. A failure blocks the provider's deploy.
- A deploy gate checks that the version about to be deployed is verified against the versions of its consumers currently deployed in that environment.
- This complements schema diffing: diffing catches syntactic breaks; consumer contracts catch semantic ones ("we read `status` and expect `ACTIVE`").

### III.4 API versioning and deprecation (I-33, MUST)

- Major versions live in the path or package (`/v1/`, `rbac.v1`). Nothing breaks within a major version.
- A deprecated version returns `Deprecation` and `Sunset` response headers with dates, and the provider emits a metric per calling workload identity.
- An old version is removed only when its usage metric has been zero for a declared period (deprecation.zero\_usage\_period) and every registered consumer has confirmed migration.
- Minimum support: the previous major version for at least deprecation.min\_support\_window after the new one is generally available.

### III.5 Synchronous calls between services (I-34, MUST)

- Addresses come from `deploy/topology/network_map.yaml` and environment config, never hard-coded hosts.
- Deadlines propagate on every hop; each hop subtracts its own expected processing time before passing the remainder on.
- Fan-out per request is bounded and declared. Unbounded fan-out (one call per item in a user-supplied list) is forbidden; use batch endpoints.
- Hedged requests (sending a second copy after a delay) MAY be used only for idempotent reads, with a hedging budget.
- Responses that can grow are paginated with opaque cursors. Payload size limits are part of the contract.

### III.6 Asynchronous integration between packages (I-35, MUST)

- The producing package owns its topics and schemas. Consumers in other packages subscribe with their own consumer group; consumer groups are never shared across packages.
- Cross-package event schemas are registered in the schema registry with a compatibility mode (default `FULL_TRANSITIVE` for retained topics).
- Producers MUST NOT emit internal domain events directly to other packages. They publish integration events: stable, versioned, minimal, documented. Internal events may change freely; integration events follow Part X.

### III.7 Distributed consistency (I-36, MUST NOT)

Two-phase commit and distributed transactions across packages are forbidden. Multi-package processes are sagas with compensations, idempotent steps, and an owning process manager in one package.

### III.8 Example: platform APIs calling each other

For a platform with separate cluster, cloud and workload APIs:

- Workload API needs cluster capacity to place a workload: **SHARE**, a cluster inventory projection built from Cluster API integration events, with declared staleness. A placement that must be exact re-validates with an **ASK** at commit time.
- Cluster API state changes (cluster degraded, node pool resized) are **TELL** integration events.
- Creating cloud resources for a workload is a **saga** owned by Workload API: request → Cloud API acknowledges → resource ready event → workload proceeds, with a compensation that releases resources on failure.

## Part IV: Outbound Third-Party Platforms (Class 3)

A vendor can change, throttle, fail or disappear without asking you, so every vendor sits behind a port named after the capability, every effectful call carries a deterministic idempotency key, and every vendor state you depend on is periodically reconciled.

### IV.1 Port and adapter naming (I-40, MUST)

- The port is named for **our capability**, not the vendor: `payments.gateway.port`, `notifications.email.port`, `assistant.llm.port`, `security.siem.port`.
- The adapter is named for the vendor: `{f}.{vendor}.{capability}.adapter` (for example `billing.stripe.gateway.adapter`).
- Vendor SDK types, enums, errors and pagination objects stay inside the adapter. Services see only our types.
- Do not design a lowest-common-denominator multi-vendor abstraction before a second vendor is real. The port describes what *we* need; a second adapter later fills the same port.

### IV.2 Pinning and change detection (I-41, MUST)

- Pin the vendor SDK version in the lock file and the vendor API version explicitly (header or URL) wherever the vendor supports it. The registry records both (Part XIII).
- SDK and API-version upgrades are separate PRs with the vendor changelog linked and the adapter's conformance tests green.
- Each vendor integration has an owner subscribed to the vendor's changelog, deprecation notices and status page. Announced sunset dates go into the registry with an alert at vendor.sunset\_alert\_lead\_time before.

### IV.3 Mapping vendor states (I-42, MUST)

- Every vendor status, error code and enum is mapped explicitly into our types in the adapter's ACL.
- Unknown vendor values map to a declared `unknown` state that is logged, counted and treated conservatively (for example a payment in an unknown state is neither "paid" nor "failed"; it is queued for reconciliation).
- Vendor error mapping: network errors, 5xx and timeouts become `unavailable` (retryable); 429 becomes `throttled` (slow down, honour `Retry-After`); 4xx validation errors become `rejected` (never retried); authentication errors become `credential_failure` (page the owner, never retried in a loop).

### IV.4 Idempotency with vendors (I-43, MUST)

- Every call with an effect (charge, send, create, provision) carries an idempotency key derived deterministically from our operation (for example `{tenant}:{operation_id}:{step}`), stored with the operation before the call.
- Retries and replays reuse the stored key. A new random key per attempt defeats the purpose and is forbidden.
- If the vendor has no idempotency support, the adapter implements check-then-act: look up by our reference (vendor metadata field, client reference ID) before creating, and the operation record tracks `requested → confirmed`.
- When a call times out, its outcome is **unknown**, not failed. The operation moves to `pending_confirmation` and is resolved by lookup or reconciliation, never by blindly calling again with a different key.

&#91;embedded content: vendor operation states · 7 states, timeout path highlighted\]

Every effectful vendor call is an operation record with these states. A timeout or 5xx moves it to Outcome unknown, which is resolved by lookup or reconciliation, never by a fresh call with a new key.

### IV.5 Quotas, rate limits and cost (I-44, MUST)

- The adapter enforces the vendor's documented limits client-side with a token bucket per vendor account. When several replicas share one account, the limiter is shared (central store) or the quota is partitioned per replica.
- `throttled` responses slow the caller down; they do not open the circuit breaker (a breaker treats throttling as health failure and makes recovery slower).
- Per-vendor quota usage and cost are exported as metrics, attributed per tenant where billing allows, with alerts at quota.alert\_thresholds and budget.alert\_thresholds.
- Calls that can loop (retries inside workflows, LLM agent loops, recursive webhooks) have a hard per-operation cap on vendor calls.

### IV.6 Asynchronous vendor operations (I-45, MUST)

- When a vendor completes work later (provisioning, payment settlement, document processing), our operation enters a `pending` state.
- Completion arrives by webhook (Part V) **and** by a polling fallback in a lifecycle. Webhook-only designs are forbidden: webhooks get lost, delayed and disabled.
- A periodic reconciliation job compares our records with the vendor's for the integration's critical objects (payments, subscriptions, provisioned resources) and raises discrepancies as events and alerts.

### IV.7 Data sent to vendors (I-46, MUST)

- Send the minimum fields required. The egress mapping in the adapter is an explicit allow-list, not "send the entity".
- Personal and secret data go only to vendors approved for that data class and region, recorded in the registry with the data-processing agreement reference.
- For vendors that retain inputs (logs, prompts, analytics), redact or tokenize personal data before sending, and record the vendor's retention period.
- Vendor responses that contain user-generated or model-generated content are Z3 data: validate, size-limit, and never execute or render them unescaped.

### IV.8 Environments and credentials (I-47, MUST)

- Development and CI use vendor sandboxes or fakes. Production credentials exist only in production secret stores.
- Each environment uses a separate vendor account or project where the vendor supports it, so a test cannot touch production data or quotas.
- Credentials are scoped to the integration's needs (restricted API keys, scoped OAuth tokens) and rotated (Part VIII).

### IV.9 Exit plan (I-48, MUST)

Every vendor integration records how we would leave: data export path, the minimum second-adapter work, and contractual notice periods. An integration whose exit requires changing several features signals a leaking port.

## Part V: Inbound Integrations (Class 4)

An inbound request from a vendor or partner is verified on its raw bytes, stored durably and deduplicated, acknowledged fast, and processed asynchronously; its payload is a hint, not the truth.

### V.1 Webhook pipeline (I-50, MUST)

```text
REQUEST PATH ─ synchronous; finishes within webhook.vendor_ack_timeout
│
{vendor} ──► POST /webhooks/{vendor}/v{n}
│
├── 1  verify signature over raw body bytes
│      └── fail ──────────────────────────► 401 · log · metric           STOP
├── 2  check signed timestamp within webhook.timestamp_tolerance
│      └── fail ──────────────────────────► 401 · log · metric           STOP
├── 3  INSERT {owner}.webhook_inbox
│      unique (tenant, vendor, vendor_event_id)
│      ├── duplicate key ─────────────────► 200 · skip                   STOP
│      └── storage error ─────────────────► 5xx · vendor retries         STOP
└── 4  return 2xx

WORKER PATH ─ asynchronous lifecycle (R16); bounded concurrency
│
{owner}.webhook_inbox ◄══ polling fallback lifecycle inserts here too (I-45)
│
├── 5  claim a row with a lease and a fencing token (I-150)
├── 6  critical object type?
│      └── yes ──► fetch the current object from {vendor} API (I-53)
│                  └── vendor unavailable ──► row stays pending; retried by policy
├── 7  map through the ACL; unknown values flagged, never dropped (I-42)
├── 8  service applies by object state or version, never by arrival order
└── 9  mark processed in the same transaction as the service's writes
       └── failure ──► retry by policy ──► DLQ after the last attempt ──► owner alerted
```

&#91;embedded content: webhook handling · request path and worker path\]

The request path does only verification and a durable store; all business work happens on the worker path, which also receives events found by polling, so a lost webhook is never a lost event.

### V.2 Verification (I-51, MUST)

- Verify the signature over the **raw request body** before any parsing or JSON normalization; compare with a constant-time function.
- Reject requests whose signed timestamp is outside a tolerance window (webhook.timestamp\_tolerance, taken from the vendor's documentation) to stop replays.
- Support two active secrets during rotation; the registry records rotation dates.
- IP allow-lists MAY be added as defence in depth; they never replace signature verification.
- Endpoints are per vendor and versioned (`/webhooks/{vendor}/v1`), isolated from the user API: separate rate limits, separate authentication path, no user session handling.

### V.3 Durable acknowledgement (I-52, MUST)

- Return 2xx only after the raw event is durably stored in the owning feature's inbox. Return 5xx only when storage failed, so the vendor retries.
- Never do business processing synchronously inside the webhook request. Vendor timeouts are short, and slow responses cause duplicate deliveries and eventually endpoint disablement.
- Unknown event types are stored and acknowledged with 2xx, counted, and ignored by processing. Failing them makes vendors disable the endpoint.

### V.4 Treat the payload as a hint (I-53, MUST for money, access and provisioning events)

- For critical object types, the processor fetches the current object from the vendor API before acting ("fetch before process"). The webhook only says *something changed*.
- Webhooks arrive out of order and duplicated. Processing decides by the fetched object's state or version, never by arrival order.
- If the vendor API is down during processing, the inbox row stays pending and is retried by the lifecycle; the webhook is not "lost".

### V.5 Bursts and recovery (I-54, MUST)

- After our outage, vendors retry everything at once. The inbox absorbs the burst; processing concurrency is bounded and independent of ingress rate.
- Inbox depth and age are monitored like outbox lag (Structure Contract VII.3).
- Polling fallback and reconciliation (Part IV.6) catch events the vendor gave up delivering.

### V.6 Partners calling our APIs (I-55, MUST)

- Partner-facing APIs are a separate product surface with their own versioned contract, independent of internal APIs, so internal refactors never leak to partners.
- Each partner has its own credentials (OAuth client credentials or mTLS certificate), its own scopes, its own quotas, and its own usage metrics.
- Partner requests pass the full middleware chain (Structure Contract VI.1) with partner identity as the principal; partner actions are audited.
- Partner-visible errors are stable Problem Details types; internal error detail never reaches partners.

### V.7 Callbacks to partner-supplied URLs (I-56, MUST)

When partners register URLs that we call (their webhooks, callback URLs):

- Validate the URL at registration and at call time: HTTPS only, domain allow-list per partner where possible, and block private, loopback, link-local and metadata address ranges after DNS resolution (SSRF protection). Pin the resolved address for the call.
- Sign our outbound callbacks so partners can verify them, with timestamps and event IDs, following the same rules we demand of vendors.
- Deliver through our outbox with retries, backoff and a per-partner DLQ; disable a partner endpoint after a declared failure threshold and notify the partner.

## Part VI: Infrastructure and Cloud Control Planes (Classes 5 and 7)

Infrastructure is changed by declaring desired state and reconciling toward it, every field has exactly one writer, and every change is rolled out in waves with a blast radius you chose in advance.

### VI.1 Declarative over imperative (I-60, MUST)

- Code that changes infrastructure (Kubernetes objects, cloud resources, DNS, IAM) writes desired state and lets a reconciler converge, instead of issuing call sequences ("create, then wait, then patch").
- Reconcilers are **level-triggered**: each run reads current state and desired state and acts on the difference, regardless of which event woke them. They never assume they saw every event.
- Every reconcile step is idempotent and safe to repeat after a crash at any point.
- Imperative calls are allowed only for operations that have no declarative form (for example a one-off database failover), and they go through a workflow with an operation record and an audit event.

### VI.2 One writer per field (I-61, MUST)

The most common cause of infrastructure flapping is two systems fighting over the same object.

- For each managed resource type, the registry declares the owner: GitOps (Argo CD), a platform API or controller, Terraform, a cloud-native controller, or a human runbook. Exactly one owner per field.
- Kubernetes writes use **server-side apply** with a distinct field manager per writer, so conflicts are detected instead of silently overwritten. Controllers that are the registered sole owner of their fields SHOULD force-apply those fields, as Kubernetes recommends for controllers. GitOps tools, CI pipelines and humans MUST NOT force conflicts; for them a conflict means two owners exist and must be resolved in the registry, or handled by a documented takeover procedure.
- Fields legitimately owned by another controller (for example replica counts owned by an autoscaler) are excluded from GitOps diffing (`ignoreDifferences`) rather than fought over.
- A platform API that generates workload manifests either commits them to the GitOps repository (GitOps owns the apply), or applies them itself with those resources excluded from GitOps. Never both.
- Terraform and in-cluster cloud controllers (Config Connector, Crossplane) MUST NOT manage the same resource.

&#91;embedded content: field ownership · one registered writer per field\]

The highlighted row is the classic fight: if Git also sets `spec.replicas`, GitOps and the autoscaler overwrite each other forever. Registering one owner per field and excluding that field from GitOps diffing ends it.

### VI.3 Ownership metadata (I-62, MUST)

- Every managed object carries labels for owner, managing system and tenant (for example `app.kubernetes.io/managed-by`, `platform.example/owner-feature`, `platform.example/tenant`).
- Child objects carry owner references so garbage collection follows ownership.
- Finalizers are used only when external cleanup is required, have a documented timeout, and emit an alert when stuck; a runbook exists for removing a stuck finalizer safely.

### VI.4 Blast radius and rollout (I-63, MUST)

- Changes roll out in waves: development, staging, one canary cluster or region, then the rest, with automated health gates between waves.
- Before apply: schema validation, policy checks (admission policies such as OPA Gatekeeper or Kyverno run in CI too), and a server-side dry-run or plan whose diff is reviewed.
- One state boundary per blast radius: one Terraform state per environment and per component class (network, cluster, data), never one state for everything.
- Stateful resources (databases, volumes, buckets, KMS keys) have deletion protection enabled and are excluded from automatic pruning. Their deletion is a two-step workflow: mark for deletion, then delete after a grace period with approval.

### VI.5 Control-plane rate limits and consistency (I-64, MUST)

- Controllers read through watches and informer caches, not polling `list` calls. Requeues use exponential backoff with jitter and a maximum.
- Client-side QPS and burst limits are set per controller and respect the API server's priority and fairness configuration; cloud API clients respect per-project and per-region quotas (Part IV.5 rules apply).
- Cloud APIs are eventually consistent: a resource just created may not be readable yet, and IAM grants take time to propagate. Read-after-write is retried with backoff and a deadline; it is never treated as "resource missing, create again".
- Long-running cloud operations are tracked by their operation resource and polled; the operation ID is stored before polling begins so a crash can resume.

### VI.6 Drift (I-65, MUST)

- Drift detection runs on a schedule for every declarative system (GitOps out-of-sync status, Terraform plan in check mode, cloud asset inventory diff) and alerts the owner.
- Manual console or `kubectl edit` changes in production are forbidden except in a declared break-glass procedure, which records who, why, and the follow-up commit that makes the change declarative or reverts it.

### VI.7 Multi-cluster and multi-account safety (I-66, MUST)

- Every call names its target cluster, project or account explicitly. Code never relies on a default kubeconfig context or default cloud project.
- Credentials are per target and least-privilege; a component that manages workloads in tenant clusters cannot modify the management cluster.
- Tenant isolation is enforced at the control plane (namespaces, RBAC, network policies, separate projects), not only in application code.

### VI.8 Runtime infrastructure clients (I-67, MUST)

- Database, broker and cache clients are configured centrally in `src/infra/` with explicit connect, read and write timeouts, pool limits and keep-alives.
- Clients survive failover: reconnect with backoff, respect DNS TTLs (no permanent caching of resolved addresses), and surface `unavailable` during the switch.
- Server version upgrades of databases and brokers follow Part X: client compatibility is verified against both versions before the upgrade, and the upgrade is rolled per environment.

## Part VII: Data Integrations (Class 6)

Bulk data leaves a feature only through a published data contract, never as a copy of its internal tables, and every backfill or replay is throttled, idempotent and visible to consumers as a replay.

### VII.1 Data contracts (I-70, MUST)

- Every dataset or stream consumed outside its owning feature has a data contract: schema, semantics of each field, primary key, freshness SLO, volume expectations, data classes, owner, and compatibility mode.
- Contracts live with the producer (`contracts/data/{feature}/v{n}/`) and change under Part X rules.
- Consumers MUST NOT depend on fields that are not in the contract, even if they are present in the data.

### VII.2 Change data capture (I-71, MUST)

- CDC on a feature's **outbox** table is the preferred way to publish integration events (Structure Contract VII.3).
- CDC on a feature's **internal domain tables** exposes its private schema to the world. It is allowed only into a transformation step owned by the producer that emits a contracted stream; downstream consumers never read raw table CDC.
- CDC connectors have their own database role with read access to the declared tables only, and replication slot lag is monitored (an abandoned slot can fill the database disk).

### VII.3 Exports to analytics and warehouses (I-72, MUST)

- Exports carry only contracted fields and respect data classes: personal data is pseudonymized or excluded unless the destination is approved for it.
- Each export records lineage: source feature, contract version, run ID, row counts.
- Data quality checks (row counts, null rates, key uniqueness, freshness) run on every load; failures stop downstream publication and alert the producer.

### VII.4 Backfills and replays (I-73, MUST)

- Backfills are workflows (Structure Contract role 09) run by a lifecycle, never ad-hoc scripts against production.
- They are throttled (declared rows or events per second) and pausable, and they checkpoint progress so they resume after a crash.
- Replayed events carry `replay: true` and the replay run ID in their envelope. Consumers decide whether side effects (emails, charges, external calls) are suppressed during replays; by default they are.
- Large replays go to a dedicated replay topic or a time-boxed window, so live traffic is not starved.

### VII.5 Schema evolution in data (I-74, MUST)

- Additive changes only within a contract version. Renames are add-new, dual-populate, migrate consumers, drop-old.
- Type widening (int to long, required to optional) is announced and tested against every registered consumer.
- Destructive changes (drop, narrow, change meaning) require a new version and a deprecation window of at least the longest registered consumer's release cycle plus data.destructive\_change\_buffer.

### VII.6 Retention and deletion across copies (I-75, MUST)

- Every copy of data (projection, cache, export, vendor) is listed in the registry with its retention.
- Deletion and erasure requests propagate to all listed copies through events, and completion is tracked per copy. A copy that cannot delete (immutable logs) uses crypto-shredding (Structure Contract VII.9).what is critic

## Part VIII: Identity, Secrets and Network Security Across Boundaries

Every boundary crossing is authenticated by workload identity, authorized with least privilege, carried over encrypted transport, and leaves an audit record; network location alone grants nothing.

### VIII.1 Workload identity (I-80, MUST)

- Services authenticate to each other with workload identities (mTLS certificates issued by the mesh or platform, or short-lived signed tokens), never with shared static API keys inside the organization.
- Cloud access uses identity federation (for example GKE Workload Identity). Long-lived service-account key files are forbidden; existing ones are inventoried and removed.
- Each integration uses its own identity, so access can be revoked and audited per integration.

### VIII.2 Propagating the end user (I-81, MUST)

- When a call acts on behalf of a user, the user's identity travels with it as a verifiable token (token exchange or signed internal token), alongside the workload identity. The receiver authorizes both: "may this service call me" and "may this user do this".
- A service MUST NOT accept a user ID in a plain header or body field as proof of identity.
- Tokens forwarded across boundaries are narrowed (audience, scope, lifetime) for the receiver; a user's full session token is never passed to a third party.

### VIII.3 Least privilege (I-82, MUST)

- Each integration's permissions are declared in the registry and granted exactly: specific APIs, specific resources, specific verbs.
- Wildcard roles (`*` verbs, project owner, cluster-admin) are forbidden for integrations. Exceptions require a waiver with expiry (Structure Contract Part 0.4).
- Permissions are reviewed when the integration changes and at the interval review.permission\_interval; unused permissions are removed based on access logs.

### VIII.4 Secrets (I-83, MUST)

- Secrets live in a secret manager and are injected at runtime. Never in code, images, Git, CI logs, error messages, spans or events.
- Every secret has an owner, a rotation interval and a rotation procedure that works without downtime (two active versions during rotation).
- Secret access is audited. A leaked secret is revoked first and investigated second.
- Secret scanning runs on every commit and on container images.

### VIII.5 Network (I-84, MUST)

- All traffic crossing a process boundary is encrypted (TLS 1.2+; mTLS inside the platform).
- Egress is deny-by-default: each package declares the external hosts it may reach, enforced by egress policy or proxy. A new vendor requires a registry entry and an egress rule.
- Ingress for partners and webhooks goes through a dedicated gateway with request size limits, rate limits and WAF rules.
- Outbound requests to URLs that come from data (user input, partner registration, vendor responses) pass SSRF protection (Part V.7).

### VIII.6 Audit (I-85, MUST)

- Every boundary crossing that changes state records: caller workload, end user if any, target, operation, outcome, trace ID, timestamp.
- Audit records go through the outbox to a retained, append-only sink whose retention meets the compliance requirement of the platform.
- Administrative and break-glass access to integrations is audited with the reason given.

## Part IX: Resilience Across Boundaries

Every integration declares how it fails before it is built; at runtime each dependency is isolated so its failure degrades one capability instead of taking down the platform.

### IX.1 Degradation modes (I-90, MUST, declared per integration)

| Mode | Behaviour when the other side fails | Use for | Never use for |
| --- | --- | --- | --- |
| Fail closed | Reject the request with 503 and a clear error | Authorization, authentication, payment authorization, policy checks | Optional enrichments |
| Fail open | Proceed without the dependency, record that it was skipped | Non-security enrichments, recommendations, analytics | Anything security- or money-related |
| Serve stale | Use the last known value within a declared maximum age | Configuration, catalogs, projections, feature flags | Balances, permissions after revocation |
| Queue for later | Accept the request, store intent in the outbox, complete when the dependency returns | Notifications, provisioning, exports, partner callbacks | Operations the user must see succeed now |
| Disable capability | Hide or refuse the dependent feature while the rest works | Large optional features tied to one vendor | Core flows |

The registry records the mode and the user-visible effect. A runbook says how to switch modes manually (kill switch, I-15).

### IX.2 Failure-mode checklist per integration (I-91, MUST)

Each integration documents its behaviour for each case below and has a test for the ones marked with an asterisk:

| Failure | Expected behaviour |
| --- | --- |
| Connection refused, DNS failure\* | `unavailable`, breaker counts it, degradation mode applies |
| Timeout\* | Outcome unknown for writes (Part IV.4), retry for idempotent reads |
| Slow responses (latency above the declared budget)\* | Bulkhead caps concurrency; callers fail fast after deadline |
| 429 / quota exhausted\* | `throttled`; slow down; no breaker trip |
| 5xx burst | Retry within budget, then breaker opens |
| Wrong but well-formed data | Schema validation rejects; alert; never propagate |
| Partial success (batch half applied) | Per-item results recorded; idempotent resubmission of failed items |
| Credential expired or revoked\* | `credential_failure`; page owner; no retry loop |
| Dependency returns after outage | Ramp traffic gradually (breaker half-open, limited concurrency); drain queued work at bounded rate |
| Duplicate or out-of-order delivery\* | Inbox and version checks absorb it |

### IX.3 Isolation (I-92, MUST)

- Each dependency has its own bulkhead (connection pool, concurrency limit, worker pool). A slow vendor must not consume the pool used by the database or another vendor.
- Queues per dependency: one stuck partner endpoint must not block deliveries to other partners.
- Critical and non-critical traffic to the same dependency are separated where volume justifies it (separate limiters or priority lanes).

### IX.4 Load shedding and backpressure (I-93, MUST)

- When saturated, a service sheds the least important work first (declared priority classes) and returns 503 with `Retry-After`, rather than slowing everything down.
- Consumers apply backpressure (pause partitions, bounded in-flight work) instead of buffering unboundedly in memory.
- Producers to a slow consumer are protected by the broker; producers to a slow synchronous API are protected by the bulkhead and deadline.

### IX.5 Deadline budgets across hops (I-94, MUST)

```text
route.deadline = D        declared per route in integrations.yml
│
├── budget.ingress        ingress middleware + authentication
├── budget.service        service logic
├── budget.ask            ASK {feature}; the callee receives budget.ask minus its own work
├── budget.vendor         {integration} = retry.max_attempts × timeout.request + backoff
└── budget.slack          response serialization + margin

INVARIANTS
├── budget.ingress + budget.service + budget.ask + budget.vendor + budget.slack ≤ D
├── retries live inside budget.vendor; they are never added after it
└── no attempt starts when the remaining deadline < the dependency's measured latency
                                                       (source: measured, Part 0.6)
```

- Budgets are written in the registry for each synchronous integration on a user path. The sum of a path's budgets stays below the route deadline.
- Retries are planned inside the budget, not added on top of it.

### IX.6 Recovery (I-95, MUST)

- After a dependency recovers, queued work drains at a bounded rate so the recovering system is not knocked down again.
- Caches warmed from a recovered dependency use request coalescing (one fetch per key) to prevent stampedes.
- Automated recovery actions (failover, restart, scale-out) are rate-limited and logged; they never loop.

## Part X: Change Management Without Breaking Existing Integrations

Every boundary change follows expand → migrate → contract across separate releases, readers ship before writers, and a change is only safe if the previous release can still run against what the new one writes.

### X.1 The universal pattern (I-100, MUST)

```text
              RELEASE 1               RELEASE 2               RELEASE 3
              EXPAND                  MIGRATE                 CONTRACT
        ┌────────────────────┐  ┌────────────────────┐  ┌────────────────────┐
        │ add the new shape  │  │ readers first,     │  │ remove the old     │
        │ beside the old;    │─►│ then writers;      │─►│ shape              │
        │ both work          │G1│ consumers move     │G2│                    │
        │                    │  │ behind flags       │  │                    │
        └────────────────────┘  └────────────────────┘  └────────────────────┘
old shape  ═══════════════════════════════════════════╡ removed after G2
new shape          ══════════════════════════════════════════════════════════►

G1    new shape deployed in every environment and region
G2    old-shape usage = 0 for deprecation.zero_usage_period
      AND every registered consumer has confirmed migration
RULE  no single release contains EXPAND and CONTRACT for the same boundary
```

&#91;embedded content: expand, migrate, contract · 3 releases, 2 gates\]

The overlap between the two bars is what makes rollback safe: at every point, the previous release can still read and serve what the current one writes.

No release combines EXPAND and CONTRACT for the same boundary. A change that cannot be split this way needs an architecture review and a written rollback plan.

### X.2 Compatibility by contract type (I-101, MUST)

| Change | Synchronous API | Event / stream | Database (shared via contract) | Infrastructure resource |
| --- | --- | --- | --- | --- |
| Add optional field | Safe | Safe | Safe (nullable column) | Safe |
| Add required field | Breaking: new version, or optional with default | Breaking: new version | Expand as nullable, backfill, then constrain | Breaking for existing objects: default it |
| Remove field | Breaking: deprecate, measure, remove in new major | Breaking: new version | Stop reading, stop writing, then drop | Remove from desired state only after no consumer reads it |
| Rename | Add new + dual-populate + remove old | Same | Same | Create new + migrate + delete old (never in-place for stateful) |
| Change type or meaning | Always a new field or version | Always a new version | New column | New resource |
| Add enum value | Minor, announced; consumers must default unknowns | Same | Same | Same |
| Tighten validation | Breaking for callers: shadow, then flag, then enforce | Breaking for producers | Constraint added as `NOT VALID`, validated later | Policy in audit mode first |
| Change error kind or latency class | Breaking behaviour (Part II.6) | — | — | — |

### X.3 Readers before writers (I-102, MUST)

- When a data format changes (event payload, stored document, cache entry, column meaning), release the code that can **read** both formats first, everywhere, then release the code that **writes** the new format.
- This keeps rollback safe: if the writer release is rolled back, readers still understand data already written.
- Caches and queues are drained or versioned (`cache key v2:`) when entry formats change.

### X.4 Rollback safety (I-103, MUST)

- Every boundary change states in its PR whether it is rollback-safe, and why. A change that is not rollback-safe requires a flag that can neutralize it, or approval from the integration owner and the on-call.
- Database migrations are never rolled back by running `down` in production once new data exists; they are rolled forward.
- Vendor-side changes that cannot be undone (deleted remote resources, sent messages) sit behind the queue-for-later mode during rollout so they can be paused.

### X.5 Flags and progressive delivery (I-104, MUST)

- Behaviour changes at a boundary ship behind a flag scoped by tenant, region or percentage. Flags have an owner and an expiry date; expired flags fail a CI check.
- Rollout order: internal tenants → canary tenants or one region → percentage ramp → all, with automated comparison of error rate, latency and business metrics at each step.
- Kill switches (I-15) are separate from rollout flags and are never removed.

### X.6 Deprecation procedure (I-105, MUST)

1. Announce: registry entry marked `deprecated` with a sunset date; consumers notified through their owners.
2. Signal: `Deprecation` / `Sunset` headers, event metadata, and log warnings for callers of the old shape.
3. Measure: usage per consumer identity, visible on the integration dashboard.
4. Migrate: consumers move; the owner tracks remaining callers.
5. Brownout (optional, for stragglers): scheduled short periods where the old shape returns errors, announced in advance.
6. Remove: after zero usage for the declared period; registry entry updated.

### X.7 Dependency and vendor upgrades (I-106, MUST)

- SDK, client library and infrastructure version upgrades come from automated update PRs, one integration per PR, with changelogs linked.
- Major upgrades run the integration's full contract and failure-mode test suite (Part XI) before merge, and roll out per environment like any other boundary change.
- Vendor-initiated changes (new API version, deprecations) are tracked in the registry with owner and deadline, not in someone's inbox.

## Part XI: Testing Integrations

Integrations are tested in five layers, from fast fakes that must behave like the real thing to production probes, and a fake that has not passed the real adapter's conformance suite is not allowed in tests.

### XI.1 The five layers (I-110, MUST)

| Layer | What it proves | Runs against | Runs when |
| --- | --- | --- | --- |
| 1. Port conformance | Every adapter of a port (real, fake, memory) behaves the same: outputs, error kinds, idempotency | Fake and memory adapters on every build; real adapter against sandbox | Every build / nightly |
| 2. Contract | Our expectations of a provider and a provider's obligations to us | Consumer contracts replayed against provider builds (Part III.3); schema diffs | Every contract or provider change |
| 3. Failure injection | The behaviours in Part IX.2 | Adapter wrapped in a fault proxy (latency, errors, resets, 429, malformed bodies) | Every build for marked cases |
| 4. Sandbox integration | Real network, real auth, real vendor semantics | Vendor sandbox or ephemeral internal environment | Nightly and before releases touching the integration |
| 5. Production probes | The integration works now | Synthetic transactions in production with test tenants | Continuously |

### XI.2 Fakes (I-111, MUST)

- Each third-party and cross-package port has one maintained fake in the owning feature's test support, which passes the port's conformance suite.
- Fakes model the unpleasant parts too: idempotency-key replays, throttling, eventual consistency delays, unknown enum values, pagination.
- Mocks that only return canned success responses are not acceptable as the only test of an integration.

### XI.3 Recorded fixtures (I-112, MUST)

- Real vendor responses recorded from the sandbox (with secrets and personal data scrubbed) are stored as fixtures and replayed in ACL mapping tests.
- Fixtures are refreshed when the vendor API version changes, and the diff is reviewed.

### XI.4 Infrastructure tests (I-113, MUST)

- Manifests and IaC are validated with schema checks, policy checks and a server-side dry-run or plan in CI.
- Controllers are tested against a real API server in an ephemeral environment (for example envtest or a kind cluster), including restart-mid-reconcile and conflicting-writer cases.
- Destructive paths (delete, prune, finalizer cleanup) have explicit tests that prove stateful resources are protected.

### XI.5 Game days (I-114, MUST)

Critical integrations run a scheduled exercise at the interval gameday.interval: the dependency is made unavailable in a staging or controlled production scope, and the team verifies the declared degradation mode, alerts, runbook and recovery ramp.

## Part XII: Observability, SLOs and Ownership

Each integration has its own dashboard, SLO, alerts and runbook, so the on-call can answer "is it us or them?" within minutes.

### XII.1 Standard signals per integration (I-120, MUST)

| Signal | Metric (labels: `integration`, `operation`, `outcome`) |
| --- | --- |
| Traffic | `integration_requests_total` |
| Errors by kind | \`integration\_errors\_total{kind=unavailable |
| Latency | `integration_duration_seconds` histogram |
| Circuit state | `integration_circuit_state` (closed, half-open, open) |
| Quota and cost | `integration_quota_used_ratio`, `integration_cost_total` |
| Async health | Outbox lag, inbox depth and age, DLQ depth, reconciliation discrepancies |
| Contract usage | Calls per contract version and per consumer identity (for deprecation) |
| Drift (infra) | Out-of-sync resources, failed reconciles, stuck finalizers |

Label names are identical across all integrations so one dashboard template serves them all.

### XII.2 SLOs (I-121, MUST)

- Each integration on a user path has an SLO on success rate and latency, measured at our adapter, not taken from the vendor's status page.
- Vendor SLAs are recorded beside our SLO. If our SLO is stricter than the vendor's SLA, the degradation mode must cover the gap.
- Alerts are on SLO burn rate (fast and slow windows), not on single errors.

### XII.3 "Us or them" in one view (I-122, MUST)

The integration dashboard shows, side by side: our request rate, the dependency's error rate by kind, latency at our adapter, circuit state, the vendor's public status, and recent changes on both sides (our deploys, flag flips, vendor API version). Most of the time to diagnose an integration incident goes into finding this information.

### XII.4 Runbooks (I-123, MUST)

Each integration's runbook, linked from its alerts, covers:

- How to confirm the problem is on the other side (dashboard, vendor status, a manual probe).
- How to switch degradation mode and use the kill switch.
- How to drain queued work safely after recovery.
- How to rotate or revoke its credentials.
- How to reach the vendor (support tier, account ID, escalation contact) or the owning internal team.
- How to replay DLQ and inbox items.

### XII.5 Ownership and review (I-124, MUST)

- The registry lists the owning team, the on-call rotation and the vendor relationship owner (commercial contact) for each integration.
- Integrations are reviewed at the interval review.integration\_interval: still needed, permissions still minimal, SLO met, vendor deprecations tracked, exit plan still valid. Unneeded integrations are retired (Appendix checklist).

## Part XIII: Integration Registry and Folder Placement

Every integration is one entry in the package's `integrations.yml`; CI generates egress rules, secret bindings, dashboards and alert routes from it, and fails when code and registry disagree.

### XIII.1 Registry schema (I-130, MUST)

```yaml
# integrations.yml (package root)
# Template only: every <...> is declared by the owner; every parameter value carries a source (Part 0.6).
integrations:
  - id: "{owner}-{vendor}-{capability}"
    class: <cross-feature | cross-package | outbound-third-party | inbound | control-plane | data | runtime-infra>
    status: <proposed | active | deprecated | retired>
    owner_feature: "{owner}"
    owner_team: <CODEOWNERS handle>
    oncall: <rotation name>

    vendor:                                   # classes 3 and 4 only
      name: "{vendor}"
      account_ref: <secret-manager reference, never the value>
      api_version: <pinned>                   # source: vendor_doc
      sdk_version: <pinned version + checksum> # I-183
      sla: <as contracted>                    # source: regulation | contract
      status_page: <URL>
      dpa_ref: <legal reference>
      maintenance_windows: <as published by the vendor>   # I-187
      sunset_dates: []

    direction: <outbound | inbound>
    channel: <ask | tell | share | reconcile>
    port: "{owner}.{capability}.port"
    adapters: ["{vendor}", fake]
    trust_zone: <Z0 | Z1 | Z2 | Z3>
    data_classes_sent: [<public | internal | personal | secret>]
    data_region: <declared>
    identity: <workload identity or scoped credential, listing exact scopes>
    secrets: [<secret-manager paths>]
    egress_hosts: [<exact hosts>]
    has_external_state: <true | false>        # true → post-restore and post-failover reconciliation (I-174, I-175)

    parameters:                               # Part 0.6: { value, source } for every key used
      timeout.connect:      { value: <declared>, source: <vendor_doc | measured | decision> }
      timeout.request:      { value: <declared>, source: <...> }
      retry.max_attempts:   { value: <declared>, source: <...> }
      retry.budget_ratio:   { value: <declared>, source: <...> }
      limits.rps:           { value: <declared>, source: vendor_doc }
      limits.tenant_share:  { value: <declared>, source: decision }
      slo.success:          { value: <declared>, source: decision }
      slo.latency:          { value: <declared>, source: measured }
      rpo:                  { value: <declared>, source: decision }
      rto:                  { value: <declared>, source: decision }

    idempotency: <key template built only from opaque identifiers, including tenant (I-158)>
    degradation: <fail-closed | fail-open | serve-stale | queue | disable>
    user_effect: <what the user sees in degraded mode>
    kill_switch: <flag key, readable from local fallback (I-172)>
    async_completion: { webhook: <integration id>, polling: <declared>, reconciliation: <declared> }
    budget_on_path: { route: <route>, budget: <parameter key> }
    runbook: <path>
    exit_plan: <path>
    review_due: <date>
```

Additional fields by class:

- **inbound:** `endpoint`, `signature_scheme`, `secret_versions`, `timestamp_tolerance`, `inbox_table`, `fetch_before_process`.
- **control-plane:** `targets` (clusters, projects), `managed_kinds`, `field_owner` / `field_manager`, `gitops_excluded`, `deletion_protection`, `rollout_waves`.
- **cross-package:** `contract`, `contract_version`, `consumer_contract_ref`, `min_supported_versions`.
- **data:** `data_contract`, `freshness_slo`, `lineage_sink`, `retention`.

### XIII.2 Where things live (Structure Contract 3.0 roles)

| Artifact | Location |
| --- | --- |
| Port for the capability we need | `features/{owner}/infrastructure/ports/{owner}.{capability}.port` |
| Vendor adapter | `features/{owner}/infrastructure/adapters/{owner}.{vendor}.{capability}.adapter` |
| Fake adapter (passes conformance) | `features/{owner}/infrastructure/adapters/{owner}.fake.{capability}.adapter` (Invariant A) |
| Vendor SDK client construction, HTTP client, shared limiter | `src/infra/clients/{vendor}/` |
| Generated internal clients | `src/infra/clients/{package}/generated/` |
| Webhook route and handler | `features/{owner}/api/webhooks/v1/{owner}.{vendor}.webhook.handler` (Invariant C) |
| Inbox processor, polling fallback, reconciliation job | `features/{owner}/infrastructure/lifecycle/` (role 16) running workflows in `domain/workflows/` |
| Inbox, outbox, operation tables | `features/{owner}/database/migrations/` |
| Kernel capability wrapping a vendor for many features | `src/shared/kernel/capabilities/{name}/` + provider = owning feature |
| Integration events published to other packages | `contracts/asyncapi/{owner}/v{n}/` |
| Egress policy, secret bindings, network rules | Generated into `deploy/` from `integrations.yml` |
| Runbook and exit plan | `docs/runbooks/`, `docs/exit/` (outside `src/`) |

### XIII.2a Package tree with integrations placed

The tree places every integration artifact in a Structure Contract 3.0 role. All names are placeholders from the Header conventions; nothing in it is an example of a real vendor or feature.

```text
<package>/
├── integrations.yml ............................... registry (Part XIII)
├── contracts/
│   ├── openapi/{owner}/v{n}/openapi.yaml .......... our published API, if declared
│   ├── asyncapi/{owner}/v{n}/{event}.json ......... integration events for other packages
│   └── data/{owner}/v{n}/{dataset}.contract.yaml .. data contracts (Part VII)
├── deploy/
│   ├── egress/ .................................... ◄ GEN egress allow-list (I-84)
│   ├── secrets/ ................................... ◄ GEN secret bindings (I-83)
│   └── alerts/ .................................... ◄ GEN dashboards + SLO alerts (Part XII)
├── docs/
│   ├── runbooks/{integration-id}.md ............... I-123
│   └── exit/{integration-id}.md ................... I-48
└── src/
    ├── infra/
    │   ├── clients/
    │   │   ├── {vendor}/
    │   │   │   ├── client.[ext] ................... transport only; no cross-host redirects (I-146)
    │   │   │   └── limiter.[ext] .................. account limit + tenant fair share (I-157)
    │   │   └── {pkg}/generated/ ................... ◄ GEN client for another package (I-30)
    │   ├── messaging/outbox-relay.[ext]
    │   └── middleware/
    ├── shared/kernel/capabilities/{capability}/ ... only when several features need it (Part II)
    │   ├── {capability}.capability.[ext]
    │   └── conformance/ ........................... suite every implementation passes (I-21)
    ├── app/bridges/{consumer}__{provider}.bridge.[ext]   translation only (Structure Contract IV.3)
    └── features/
        ├── {owner}/ ............................... OWNS the integration (Part 0.3)
        │   ├── context.yml
        │   ├── index.[ext] ........................ (R13)
        │   ├── {owner}.module.[ext] ............... (R15)
        │   ├── api/
        │   │   ├── rest/v{n}/{owner}.rest.handler.[ext] ................. (R02)
        │   │   └── webhooks/v{n}/{owner}.{vendor}.webhook.handler.[ext] . (R02) Part V
        │   ├── contracts/
        │   │   ├── {owner}.types.[ext] ............ (R04)
        │   │   └── {owner}.schema.[ext] ........... (R03) ACL in and out
        │   ├── service/{owner}.service.[ext] ...... (R06)
        │   ├── domain/
        │   │   ├── machines/{owner}.{entity}.machine.[ext] ... (R08) incl. reversal transitions
        │   │   └── workflows/
        │   │       ├── {owner}.{process}.workflow.[ext] ...... (R09) saga with deadlines (I-151)
        │   │       └── {owner}.reconcile.workflow.[ext] ...... (R09) vendor reconciliation (I-45)
        │   ├── infrastructure/
        │   │   ├── ports/{owner}.{capability}.port.[ext] ..... (R10) named for OUR need (I-40)
        │   │   ├── adapters/
        │   │   │   ├── {owner}.{vendor}.{capability}.adapter.[ext] .. (R11) ACL + idempotency
        │   │   │   └── {owner}.fake.{capability}.adapter.[ext] ...... (R11) passes conformance
        │   │   ├── queries/{owner}.sql.queries.[ext] ............... (R12)
        │   │   └── lifecycle/
        │   │       ├── {owner}.webhook-inbox.lifecycle.[ext] ........ (R16) worker path
        │   │       ├── {owner}.vendor-polling.lifecycle.[ext] ....... (R16) polling fallback
        │   │       └── {owner}.reconciliation.lifecycle.[ext] ....... (R16)
        │   ├── database/migrations/ ........................ (R17)
        │   │   ├── {seq}_operations.up.sql ................. operation records + idempotency keys
        │   │   ├── {seq}_external_id_map.up.sql ............ unique (integration, external_id) (I-143)
        │   │   ├── {seq}_webhook_inbox.up.sql .............. unique (tenant, vendor, vendor_event_id)
        │   │   └── {seq}_outbox.up.sql
        │   └── tests/
        │       ├── {owner}.port-conformance.test.[ext]
        │       ├── {owner}.failure-injection.test.[ext] .... Part IX.2 starred cases
        │       ├── {owner}.webhook.test.[ext] .............. bad signature, stale, duplicate, store failure
        │       ├── {owner}.tenant-isolation.test.[ext] ..... I-156
        │       └── {owner}.architecture.test.[ext]
        └── {consumer}/ ............................ CONSUMES another package
            └── infrastructure/
                ├── ports/{consumer}.{capability}.port.[ext]
                ├── adapters/{consumer}.{pkg}.{capability}.adapter.[ext]
                └── lifecycle/{consumer}.{projection}.lifecycle.[ext] ..... SHARE projection
```

### XIII.2b What never appears in the tree

```text
FORBIDDEN ─ CI fails on any match                          RULE    REASON
│
├── src/features/{f}/**  importing a {vendor} SDK           I-40    SDK types leak past the adapter
│     (outside infrastructure/adapters/{f}.{vendor}.*)
├── src/features/{other}/**/*.{vendor}.*.adapter.*          I-02    second client to a vendor another feature owns
├── src/shared/**  with network, retry or SDK imports        I-14    IO and retries outside adapters
├── src/**  retry libraries outside adapters and clients     I-14    retry amplification
├── deploy/egress/**  not generated from integrations.yml   0.5     unregistered egress
├── deploy/secrets/**  not generated from integrations.yml  0.5     unregistered secret
├── scripts/**  writing to production data stores           I-73    ad-hoc backfill
├── any file containing a secret value                      I-83    secrets live only in the secret manager
└── any boundary code without an integrations.yml entry     0.5     unregistered integration
```

### XIII.3 Registry rules (I-131, MUST)

- An outbound host not listed in any `egress_hosts` is blocked by egress policy.
- A secret not referenced by any registry entry fails the secrets audit; a referenced secret without a rotation interval fails CI.
- An adapter whose vendor or port is not registered fails the `check` command.
- `status: retired` entries stay in the file for registry.retired\_retention as history.

## Part XIV: Enforcement Matrix

Each MUST rule here maps to a check; rules marked REVIEW are enforced by the PR template and integration review because no reliable automatic check exists.

| Rule | Check | How | Runs |
| --- | --- | --- | --- |
| I-00, I-11, I-130, I-131 | Registry completeness and code ↔ registry consistency | `check` command: every adapter, webhook route, lifecycle and generated client maps to a registry entry with all required fields | Pre-commit, CI |
| I-03, I-40 | Vendor SDK imports only inside that integration's adapter and `src/infra/clients/{vendor}` | Import-boundary rules (Structure Contract XII.1 tooling) | CI |
| I-04, I-34 | No outbound call without timeout | Forbidden-construct lint (clients built without timeout config) + adapter decorator test | CI |
| I-05, I-43 | Effectful vendor calls pass an idempotency key derived from operation ID | Adapter conformance case: replay with same key yields one effect | CI (fake), nightly (sandbox) |
| I-06, I-90 | Degradation mode declared and tested | Registry field required + failure-injection test asserting the declared mode | CI |
| I-07, I-42 | Inbound and vendor payloads validated; unknown enums mapped | Fixture tests with unknown values and malformed bodies | CI |
| I-08, I-32, I-101 | Contract compatibility | Schema diff tools + consumer contract verification + deploy gate | CI, deploy |
| I-09, I-80–I-84 | Identity, secrets, egress | Secret scanning on commits and images; IAM policy lint (no wildcards); egress policy generated from registry | CI, admission |
| I-10 | Trace propagation across boundaries | Integration test asserts trace ID continuity through adapter and webhook paths | CI |
| I-13, I-44 | Client-side limits configured | Registry `limits` required; adapter wiring test asserts limiter present | CI |
| I-14 | No retries outside adapters | Forbidden retry-library imports outside `infrastructure/adapters/` and `src/infra/clients/` | CI |
| I-15 | Kill switch exists and works | Test toggles the flag and asserts the integration is bypassed per degradation mode | CI |
| I-50–I-54 | Webhook verification, durable ack, dedupe | Tests: bad signature → 401; stale timestamp → rejected; duplicate → single processing; storage failure → 5xx | CI |
| I-56 | SSRF protection on data-derived URLs | Tests with private, loopback and metadata addresses | CI |
| I-60–I-66 | Declarative infra, single writer, protection | Policy checks on manifests and IaC (deletion protection, ownership labels, no default contexts); field-manager conflict test in envtest | CI |
| I-65 | Drift | Scheduled drift jobs with alerts | Production |
| I-100, I-102, I-103 | Expand/contract, readers first, rollback safety | REVIEW: PR template fields "phase", "rollback-safe", "readers deployed" | PR |
| I-104 | Flags have owners and expiry | Flag registry lint | CI |
| I-110, I-111 | Fakes pass port conformance | Conformance suite runs against every adapter including fakes | CI |
| I-120–I-123 | Signals, SLO, alerts, runbook | Dashboard and alert rules generated from registry; runbook link must resolve | CI |

New integrations enter with zero violations; the Structure Contract ratchet (`violations.todo.yml`) applies only to integrations that existed before this contract was adopted.

### XIV.2 Enforcement for Parts 0.6, XVI and XVII

| Rule | Check | How | Runs |
| --- | --- | --- | --- |
| I-19a | Every referenced parameter declared with a source | `check` resolves each parameter key used by a registry entry against `integration-policy.yml` and `integrations.yml`; missing value or missing `source` fails | Pre-commit, CI |
| I-140 | No floating-point money | Forbidden-type lint on contract schemas and domain types for amount fields; mapping tests per declared currency | CI |
| I-141, I-159 | UTC timestamps with offset; zoned schedules | Contract lint for date-time formats; schedule lint rejects cron without a zone | CI |
| I-142 | Large integers as strings | Contract lint on 64-bit integer fields in JSON contracts | CI |
| I-143 | External ID uniqueness | Migration check: mapping tables carry the required unique constraints | CI |
| I-145 | 200-with-error bodies mapped | Fixture tests per adapter with error-shaped success bodies | CI |
| I-146, I-147 | Redirect, size and decompression limits | Adapter tests with cross-host redirect, oversized body and archive bomb fixtures | CI |
| I-148 | Certificate expiry | Inventory of exposed and called endpoints from the registry; expiry alerts at declared lead times | Production |
| I-149 | Connection lifetime below rotation overlap | `check` compares declared connection max lifetime with `secret.rotation_overlap` | CI |
| I-150 to I-153 | Fencing, saga deadlines, compensation, poison parking | Workflow tests: stale epoch rejected; saga past deadline escalates; failing compensation creates a manual item; poison key parked while other keys proceed | CI |
| I-154, I-155 | Old versions consumable; registry outage tolerated | Consumer tests with every schema version present in DLQ and retention; tests with the schema registry unavailable | CI |
| I-156 to I-158 | Tenant isolation | Cross-tenant tests: credentials, quota shares, keys | CI |
| I-161 | Clock drift | Drift metric with alert below the smallest declared tolerance | Production |
| I-162 to I-166 | Kubernetes upgrade and control-plane safety | Removed-API scan against the target version; webhook selector and replica policy checks; CRD round-trip tests; relist-on-410 test; object size policy | CI, pre-upgrade |
| I-167 | Tagged cloud resources, orphan sweep | Policy check on IaC and controller-created resources for required tags; scheduled sweeper report | CI, production |
| I-168, I-176 | Fixed egress IPs and DR registration | Registry check that each region in use, including DR, lists egress IPs, endpoints and webhook URLs | CI |
| I-170, I-171 | Probes and startup | Probe-definition lint: no dependency checks in liveness; startup test with each optional dependency down; startup graph cycle check | CI |
| I-172, I-173 | Control-dependency outage behaviour | Tests with flag service, secret manager, KMS, DNS and schema registry unavailable; kill switch readable from local fallback | CI |
| I-174, I-175 | Post-restore and post-failover reconciliation | Restore drill in an isolated environment; reconciliation report as evidence | Game day |
| I-177 to I-179 | Tenant lifecycle | Saga tests for onboarding, offboarding with proof per integration, suspension | CI |
| I-180 to I-182 | Broker limits and ACLs | Event-size check against `broker.max_message_bytes`; partition-change PRs blocked unless marked as migration; ACL policy generated from registry | CI |
| I-183, I-184 | Supply chain | Lock-file checksum verification, vulnerability and licence scanning, provenance verification where available, floating-version lint | CI |
| I-185 | Telemetry export | Scrubbing tests on exported spans and logs; export-failure test proves requests are unaffected | CI |
| I-186, I-187 | Capacity and maintenance | Load test report linked from the registry; maintenance windows present for each vendor | Release |
| I-188 | Evidence | Release pipeline attaches CI, test and review evidence; release blocked when evidence is missing | Release |
| I-189 | Ownership | `CODEOWNERS` and registry owner agree; alert when an owner team no longer exists | CI, scheduled |

## Part XV: Edge-Case Register and Reference Practice

These are the boundary situations that most often cause incidents; each has a decided resolution so nobody improvises during one.

### XV.1 Outbound and vendor

| Situation | Resolution | Rules |
| --- | --- | --- |
| Vendor call timed out; did the charge happen? | Outcome unknown → `pending_confirmation` → lookup by our reference or idempotent retry with the **same** key | I-43 |
| Retry window longer than the vendor keeps idempotency keys (Stripe prunes keys after at least 24 hours, then treats a reused key as a new request) | Retries beyond the vendor's key lifetime first look the object up by our reference; never blind-retry after the window | I-43 |
| Retried request sends different parameters with the same key | Bug: keys are bound to one operation's parameters; Stripe errors on mismatched parameters. Generate the key from the operation, store parameters with it | I-43 |
| Idempotency key contains an email or user ID | Forbidden: keys are logged by vendors; use opaque operation IDs | I-43, I-46 |
| Vendor adds a new status value overnight | Mapped to `unknown`, counted, alerted, queued for reconciliation; never crashes the adapter | I-42 |
| Vendor silently changes behaviour within the same API version | Detected by nightly sandbox conformance and production probes; raise with vendor; pin or adapt in the ACL | I-110 |
| Two replicas each think they have the full vendor rate limit | Shared limiter or partitioned quota | I-44 |
| Vendor sunsets an API version we use | Registry alert at vendor.sunset\_alert\_lead\_time; upgrade PR per Part X.7 | I-41 |
| Credentials rotated by vendor or leaked | Two-version rotation; on leak: revoke, rotate, audit usage | I-83 |

### XV.2 Inbound

| Situation | Resolution | Rules |
| --- | --- | --- |
| Webhook arrives before our own record exists (race with the API response) | Inbox processing retries with backoff until the record exists or a deadline passes, then reconciles | I-53 |
| Webhook endpoint disabled by vendor after our outage | Alert on webhook silence; polling fallback continues; re-enable and replay from vendor's event list | I-45, I-54 |
| Signature fails only for some requests | Usually body normalization or a proxy re-encoding the body; verify on raw bytes before any middleware touches the body | I-51 |
| Partner sends 10× normal traffic | Per-partner quota returns 429 with `Retry-After`; other partners unaffected | I-55, I-92 |

### XV.3 Internal and cross-package

| Situation | Resolution | Rules |
| --- | --- | --- |
| Provider deployed a breaking change; consumers already failing | Roll back provider (it must be rollback-safe), then reship via expand/contract | I-31, I-103 |
| Consumer needs a field the provider does not expose | Provider adds it (expand); consumer never reads the provider's database or internal topics | I-35, I-70 |
| Exhaustive switch breaks on a new enum value | Consumers default unknown values; provider announces enum additions | I-31 |
| Mixed versions during rolling deploy write two formats | Readers-before-writers ordering | I-102 |

### XV.4 Infrastructure

| Situation | Resolution | Rules |
| --- | --- | --- |
| GitOps keeps reverting a field a controller sets | Declare the controller as field owner; exclude the field from GitOps diffing | I-61 |
| Server-side apply returns 409 conflict | A second owner exists: fix ownership in the registry; only the registered sole-owner controller force-applies | I-61 |
| Cloud resource created but `get` returns not found | Eventual consistency: retry read with backoff within a deadline; never recreate | I-64 |
| Namespace stuck terminating on a finalizer | Runbook: identify the controller, fix it, and only then remove the finalizer manually with an audit record | I-62 |
| Prune would delete a database | Stateful resources are excluded from pruning and deletion-protected | I-63 |
| Code runs against the wrong cluster | Explicit target on every call; no default contexts; per-target credentials | I-66 |

### XV.5 Data correctness

| Situation | Resolution | Rules |
| --- | --- | --- |
| Vendor returns amounts as decimals, we store minor units | Adapter converts with the currency's exponent and rejects amounts with more precision than the currency allows | I-140 |
| A 64-bit ID arrives in JSON and the frontend shows a different number | IDs above 2^53 are strings in every contract | I-142 |
| Same customer created twice at the vendor after a retry race | Unique `(integration, external_id)` constraint plus vendor idempotency key; second insert fails and resolves to the existing mapping | I-143, I-43 |
| Vendor returns HTTP 200 with `errors` in the body | Mapped as an error by kind; never treated as success | I-145 |
| Batch call: 80 items succeed, 20 fail | Per-item results recorded; failed items resubmitted with their own idempotency keys; batch never retried whole | I-05, IX.2 |
| Vendor reverses a completed operation days later (refund, chargeback, revoked certificate, deleted resource) | State machines include reversal transitions from terminal-looking states; reconciliation detects reversals that arrive without webhooks | I-45 |
| Pagination over a list that changes while we page (items skipped or repeated) | Use vendor cursors that snapshot or sort by immutable keys; deduplicate by external ID; full reconciliation runs as a separate job | I-143 |
| Usernames differ only by Unicode form or case and map to two identities | Normalize and case-fold per declared rules before lookup; unique index on the normalized form | I-144 |

### XV.6 Time, ordering and clocks

| Situation | Resolution | Rules |
| --- | --- | --- |
| Our clock drifts and valid webhooks fail the timestamp window | NTP drift alerting below the smallest tolerance; tolerance declared in the registry | I-161 |
| Daily vendor sync scheduled at 02:30 local time on a DST change day | Schedules in UTC or with a declared zone and DST rule | I-159 |
| Many tenants sync at the same scheduled minute and hit the vendor's rate limit | Jitter across the window; per-tenant fair-share quota | I-160, I-157 |
| `Retry-After` asks us to wait longer than the operation's deadline | Honour it; operation moves to `queued` with the resume time; user-facing state says delayed, not failed | IV.5 |
| Timestamps from two systems used to order events | Order by aggregate version or vendor sequence; timestamps are informational only | D-05 (Structure Contract) |

### XV.7 Coordination and sagas

| Situation | Resolution | Rules |
| --- | --- | --- |
| Old leader pauses (GC, network) and wakes up after a new leader took over, then sends a provisioning call | Fencing token on every effect; stale epoch rejected by the operation record | I-150 |
| Saga step succeeded at vendor but our process crashed before recording it | Step is resumed from the operation record; vendor lookup by our reference finds the result; idempotency key prevents a duplicate | I-43, I-151 |
| Compensation fails (vendor refuses to cancel) | Manual-resolution item with full context; S1 incident for money, access and provisioning flows | I-152 |
| Poison event for one tenant's aggregate blocks an ordered partition | Park that key; continue others; alert owner | I-153 |
| DLQ holds v1 events after consumers moved to v2 | Consumers keep v1 support until DLQ and retention contain no v1 | I-154 |
| Schema registry down | Cached schemas keep known versions flowing; new schema registration waits | I-155 |

### XV.8 Tenancy and isolation

| Situation | Resolution | Rules |
| --- | --- | --- |
| Bug passes tenant B's vendor account into tenant A's request | Credentials resolved by tenant ID server-side only; cross-tenant test in CI | I-156 |
| One tenant's bulk import consumes the whole vendor quota | Per-tenant fair-share limiter | I-157 |
| Two tenants generate the same idempotency key | Tenant ID is part of every key | I-158 |
| A tenant moves region for data residency | Treated as a migration saga: new vendor account or region, data copied, old copies deleted with proof, registry updated | I-12, VII.6 |

### XV.9 Security edges

| Situation | Resolution | Rules |
| --- | --- | --- |
| Vendor endpoint redirects to another host and our client forwards the API key | Cross-host redirects not followed; credentials dropped on any redirect | I-146 |
| Vendor sends a 2 GB response or a zip bomb | Size caps, streaming parse, decompression limits, scanning before use | I-147 |
| Partner's TLS certificate expires; our callbacks fail | Expiry monitoring includes partner endpoints; partner notified at certificate.expiry\_alert\_lead\_times | I-148 |
| Database password rotated; long-lived pool connections keep using the old one until revoked, then fail all at once | Connection max lifetime below rotation overlap | I-149 |
| LLM output contains instructions to call a tool or change a permission | Treated as Z3 content; no action without allow-list validation | XVI.7 |
| Test environment accidentally configured with production vendor keys | Non-production egress blocks production vendor endpoints; secrets scoped per environment | I-47, I-84 |

### XV.10 Platform, control plane and business continuity

| Situation | Resolution | Rules |
| --- | --- | --- |
| Cluster upgrade removes an API version still used by generated manifests | Pre-upgrade scan blocks the upgrade | I-162 |
| Admission webhook is down and blocks creation of its own pods | Namespace selector excludes its own namespace; 2+ replicas; disruption budget | I-163 |
| CRD version removed while objects are still stored in it | Storage-version migration before removal; round-trip tests | I-164 |
| Controller misses events after a long watch disconnect | Relist on 410 Gone; level-triggered reconcile | I-165, I-60 |
| Provisioning saga creates cloud resources, then fails before recording them | Resources tagged with operation ID; orphan sweeper finds and reports them; compensation deletes after tag match | I-167 |
| DR failover changes our egress IPs and partners' allow-lists reject us | Fixed egress IPs per region, pre-registered with partners | I-168 |
| Vendor is acquired, changes terms, or shuts down | Exit plan executed; second adapter fills the same port | I-48 |
| Monthly vendor budget exhausted mid-month | Alerts at budget.alert\_thresholds; declared degradation mode at 100%, never silent overspend or silent failure | I-44, I-06 |
| Legal hold placed on data that a deletion workflow is about to erase | Deletion checks the hold registry first | XVI.7 |

### XV.11 Reference practice

| Source | Practice | Rules it informs |
| --- | --- | --- |
| [Stripe API: idempotent requests](https://docs.stripe.com/api/idempotent_requests) | Stripe stores the status and body of the first request per key, returns that same result to retries (including 500 errors), compares parameters with the original, advises against sensitive data in keys, and may prune keys after 24 hours | I-43, XV.1 |
| [Kubernetes: Server-Side Apply](https://kubernetes.io/docs/reference/using-api/server-side-apply/) | The API server tracks a field manager per field; an apply that changes a field managed by someone else is rejected unless forced; controllers are advised to force-apply their own fields | I-61 |
| [RFC 9745: Deprecation header](https://www.rfc-editor.org/rfc/rfc9745.html) and [RFC 8594: Sunset header](https://datatracker.ietf.org/doc/draft-wilde-sunset-header/) | A standard response header announces deprecation with a date and a link to documentation; the Sunset header announces when the resource may stop responding and must not be earlier than the deprecation date | I-33, I-105 |
| Structure Contract 3.0, Part XIII.5 | Kubernetes `import-boss`, Grafana Wire, Backstage plugin isolation, Shopify Packwerk lessons | Part II, I-30 |

## Part XVI: Hard Invariants for Critical Edges

These 29 invariants close the gaps where boundary systems fail in ways tests rarely catch: money, time, identity mapping, coordination, tenancy, transport and platform upgrades. All are non-waivable (Part 0.5).

### XVI.1 Data correctness at the boundary

| ID | Invariant |
| --- | --- |
| I-140 | Money is an integer in minor units plus an ISO 4217 currency code, everywhere: storage, events, contracts, vendor mapping. Floats for money are forbidden. Currencies with 0 or 3 decimal places are covered by mapping tests |
| I-141 | Timestamps crossing a boundary are UTC in RFC 3339 with an explicit offset. Local time never crosses a boundary. Durations are measured with monotonic clocks, never by subtracting wall-clock times |
| I-142 | Integer IDs and counters that can exceed 2^53 travel as strings in JSON, because JavaScript and many JSON parsers lose precision above it |
| I-143 | Every integration that links our entities to external ones keeps an ID-mapping table with unique constraints on `(integration, external_id)` and `(tenant, internal_id, integration)`. Duplicate creation is prevented by the constraint, not by application checks |
| I-144 | Text crossing a boundary is UTF-8. Identifiers and lookup keys are Unicode-normalized (NFC) and case rules are declared before comparison. Signatures are always verified on raw bytes, never on normalized text |
| I-145 | Responses with HTTP 200 that carry errors (GraphQL `errors`, batch partial failures, SOAP faults, `success: false` bodies) are parsed and mapped as errors by the adapter |

### XVI.2 Transport

| ID | Invariant |
| --- | --- |
| I-146 | HTTP clients do not follow redirects to a different host. On any redirect, `Authorization`, cookies and API-key headers are dropped. Redirect targets pass the same SSRF checks as the original URL |
| I-147 | Every adapter caps response size, streams large bodies, limits decompression ratio and archive expansion, and scans files received from outside before any other component opens them |
| I-148 | TLS certificates on every endpoint we expose or call (including partner endpoints and the mesh) are monitored for expiry, with alerts at certificate.expiry\_alert\_lead\_times |
| I-149 | Long-lived connections (database, broker, gRPC streams, WebSockets) have a maximum lifetime shorter than the credential-rotation overlap, so rotated credentials are picked up without restarts |

### XVI.3 Coordination and sagas

| ID | Invariant |
| --- | --- |
| I-150 | Any worker that holds a lease or leadership and causes external effects passes a fencing token (monotonic lease epoch) with each effect, and the receiving side or our operation record rejects stale epochs. Leases alone do not prevent split-brain |
| I-151 | Every saga has a total deadline and per-step deadlines. A saga past its deadline is detected, alerted and moved to compensation or a manual-resolution queue; sagas never wait forever |
| I-152 | Compensations are idempotent, retried with backoff, and their own failure creates a manual-resolution item with full context and an owner. A failed compensation is an S1 incident for money, access and provisioning flows |
| I-153 | An ordered consumer that hits a poison message parks that key (holds later events for the same aggregate in a parking table) and continues other keys. A whole partition is never blocked by one message |
| I-154 | Consumers process every schema version still present in any DLQ or retained topic. A version is dropped from consumers only after DLQs and retention windows contain none of it |
| I-155 | Producers and consumers cache schemas from the schema registry so a registry outage does not stop serialization of already-known versions |

### XVI.4 Tenancy

| ID | Invariant |
| --- | --- |
| I-156 | Vendor credentials, accounts and endpoints are resolved by tenant ID from the registry or secret store, never from request input. A cross-tenant test proves tenant A's call cannot use tenant B's credentials |
| I-157 | Shared vendor quotas are divided into per-tenant shares with a fair-share limiter; one tenant cannot exhaust a shared quota |
| I-158 | Tenant ID is part of every idempotency key, cache key, inbox key, external ID mapping and audit record that crosses a boundary |

### XVI.5 Time and scheduling

| ID | Invariant |
| --- | --- |
| I-159 | Schedules are declared in UTC or with an explicit IANA time zone, and the behaviour on DST gaps and repeats is defined (skip or run once). A local-time cron without a zone is forbidden |
| I-160 | Scheduled outbound work is jittered across its window; no fleet-wide calls exactly on the hour or minute |
| I-161 | Hosts sync clocks with NTP and alert on drift beyond the smallest timestamp tolerance used by any verifier (for example webhook windows and token expiry) |

### XVI.6 Platform and control plane

| ID | Invariant |
| --- | --- |
| I-162 | Before any Kubernetes upgrade, every manifest, Helm chart and generated object is scanned for API versions removed in the target version, and control-plane to node and management to workload cluster version skew stays within the supported window |
| I-163 | Admission webhooks declare `failurePolicy`, timeouts and namespace selectors. Selectors exclude system namespaces and the webhook's own namespace, so a down webhook cannot block its own recovery. Webhooks run with at least 2 replicas and a disruption budget |
| I-164 | CRDs with multiple versions run highly available conversion webhooks, migrate stored objects to the storage version before a version is removed, and are tested for round-trip conversion |
| I-165 | Controllers handle watch expiry (HTTP 410 Gone, resource version too old) by relisting, and never assume watch continuity |
| I-166 | Large payloads are never stored in Kubernetes objects (ConfigMaps, Secrets, custom resources); the cluster's request-size limit (k8s.max\_object\_bytes, read from the cluster's configuration) caps them. Large data goes to object storage and the object holds a reference |
| I-167 | Every cloud resource we create is tagged with owner feature, tenant, operation ID and environment. An orphan sweeper finds untracked resources and alerts; it deletes only after a tag match, a grace period and an audit record |
| I-168 | When an IP-based allow-list exists on a partner or vendor side, our egress addresses are fixed (NAT gateways, reserved IPs) per region, including disaster-recovery regions, and listed in the registry. Failover must not change our source IPs unannounced |

### XVI.7 Content and automation safety

- Content from vendors, partners and models (including LLM outputs) is Z3 data. It never triggers tool execution, infrastructure changes, permission changes or outbound calls without validation against an allow-list of actions and parameters (I-07, I-12).
- Legal holds override deletion, erasure and retention workflows. A hold is recorded in the registry for each affected copy, and deletion workflows check it before acting.

## Part XVII: Lifecycle-Level Integration Risks

The parts above govern a single call; this part governs what happens to all integrations at once: startup, health probes, control-plane dependencies, restore and failover, tenant lifecycle, broker limits, supply chain, telemetry, capacity and ownership. All rules are non-waivable (Part 0.5).

### XVII.1 Health probes and startup (I-170, I-171)

- **I-170.** Liveness probes check only the process itself. Readiness checks only dependencies without which no request can be served, declared per package. A vendor, partner or optional dependency never appears in a probe, so its outage cannot cause restarts, evictions or traffic drain across the fleet.
- **I-171.** A service starts and serves in its declared degraded mode when a non-critical dependency is down. Startup never waits on a synchronous call to another package. CI builds the package startup graph from `integrations.yml` and fails on cycles.

```text
PROBE        MAY CHECK                                   MUST NOT CHECK
├── liveness   the process itself (deadlock, event loop)   any dependency
├── readiness  dependencies without which NO request can   vendors, partner APIs, optional
│              be served (declared per package)            dependencies, other packages' health
└── startup    one-time local initialization               remote availability
```

### XVII.2 Control dependencies (I-172, I-173)

- **I-172.** The flag service, secret manager, KMS, DNS, service discovery, schema registry and configuration service are dependencies of every integration. Each has declared behaviour when unavailable: the last-known-good value is served for at most `cache.last_known_good_max_age`, and then the declared degradation mode applies. Kill switches (I-15) are readable from a local fallback, so they work when the flag service is down.
- **I-173.** Encryption uses envelope encryption with cached data keys whose lifetime is declared. KMS unavailability behaviour is declared per integration. Key rotation never makes previously written data unreadable; old key versions are retained until no data encrypted with them remains.

### XVII.3 Restore and failover (I-174, I-175, I-176)

- **I-174.** Restoring a database from backup is an integration event. External systems may hold state newer than the restored data, and already-published outbox rows may republish. Before traffic resumes, every integration with `has_external_state: true` in the registry is reconciled.
- **I-175.** Region failover with asynchronous replication can lose up to `rpo` of our writes that vendors already executed. Post-failover reconciliation by operation records and vendor lookup is mandatory before external effects resume.
- **I-176.** The disaster-recovery region has its own registered vendor endpoints, credentials, egress IPs (I-168) and webhook URLs, registered with vendors before any failover. The procedure is exercised in game days (I-114).

```text
RESTORE OR REGION FAILOVER
│
├── 1  hold external effects: outbound queues paused; kill switches set to queue mode
├── 2  outbox rows may republish ══► consumers deduplicate (Structure Contract D-04)
├── 3  for each integration with has_external_state: true
│      └── reconcile operation records against {vendor} by our reference
│          ├── vendor has it, we do not ─────────► import, mark reconciled
│          ├── we have it, vendor does not ──────► requeue with the SAME idempotency key
│          └── both have it, states differ ──────► manual-resolution item (I-152)
├── 4  verify credentials, egress IPs and webhook URLs for the active region
└── 5  release effects; record evidence (I-188)
       └── any step incomplete ──► STOP: effects stay held
```

### XVII.4 Tenant lifecycle across integrations (I-177, I-178, I-179)

- **I-177.** Tenant onboarding is a saga across every integration the tenant uses (accounts, credentials, webhooks, quota shares), with a compensation per step.
- **I-178.** Tenant offboarding cascades to every integration and finishes only with proof from each. A tenant is never marked deleted while any integration lacks proof.
- **I-179.** Tenant suspension stops outbound effects for that tenant (queued or rejected, as declared) while inbound verification, audit and legal holds continue.

```text
TENANT OFFBOARDING SAGA ─ owned by the feature that owns tenant lifecycle
│
├── 1  suspend outbound effects for the tenant (I-179)
├── 2  for each integration where the tenant is enabled (registry + external ID map)
│      ├── revoke tenant credentials and keys
│      ├── deregister tenant webhooks at {vendor}
│      ├── export or delete tenant data at {vendor}, as the contract requires
│      └── record proof: request ID, vendor confirmation, timestamp
├── 3  delete tenant projections, caches, inbox and outbox rows (legal holds checked first)
└── 4  mark the tenant deleted ONLY when every integration has proof
       └── any integration without proof ──► STOP + alert the owner
```

### XVII.5 Messaging platform limits (I-180, I-181, I-182)

- **I-180.** Every event fits within `broker.max_message_bytes`, read from the broker's configuration. Larger payloads use a claim check: the payload goes to object storage, and the event carries a reference whose access control and retention match the event's.
- **I-181.** Changing the partition count of a keyed topic breaks per-key ordering. It is a migration (new topic, dual-publish, consumer cutover), never an in-place change.
- **I-182.** Every topic declares its producers and consumers by workload identity, and the broker enforces those ACLs. Wildcard topic ACLs are forbidden.

### XVII.6 Supply chain of integration code (I-183, I-184)

- **I-183.** Vendor SDKs, client libraries, code generators and images are pinned by version and checksum, come from approved registries, and are scanned for vulnerabilities and licences before merge. Provenance is verified wherever the ecosystem provides it.
- **I-184.** Production builds never resolve floating versions. A change in an SDK's transitive dependencies is reviewed like a change to the SDK itself.

### XVII.7 Telemetry is an integration (I-185)

- **I-185.** Observability backends (tracing, logging, metrics, error tracking) are registered integrations with data classes, region and retention. Personal and secret data is scrubbed before export. Export failure never blocks requests: buffers are bounded and drops are counted.

### XVII.8 Capacity and vendor schedules (I-186, I-187)

- **I-186.** Each synchronous integration on a user path has a load test against a sandbox or a fake configured with the vendor's documented limits, and its capacity headroom is recorded with `source: measured`.
- **I-187.** Vendor maintenance windows and announced changes are recorded in the registry. Before an announced maintenance window, the integration switches to its declared degradation mode.

### XVII.9 Evidence and ownership (I-188, I-189)

- **I-188.** Every MUST in this contract produces retained evidence (CI result, test report, review record, reconciliation report) linked to the release. Audits are answered from evidence, never from memory.
- **I-189.** When an integration changes owner, the registry, `CODEOWNERS`, on-call routes, secret access and vendor contacts move in one change. An integration whose owner team no longer exists raises an alert.

## Appendix: Integration Review Checklists

Use these four checklists at the four gates of an integration's life; copy the relevant one into the PR or design review and tick every line or link a waiver.

### A.1 Design review (before code)

- [ ] Class, direction and channel chosen (Part 0.1); ASK justified if used
- [ ] Owning feature and owning team named; no second client to the same vendor elsewhere
- [ ] Trust zone set; data classes and region recorded; DPA referenced for personal data
- [ ] Contract located, versioning understood, change notifications subscribed
- [ ] Degradation mode and user-visible effect decided
- [ ] Deadline budget fits the route; retry plan stays inside it
- [ ] Idempotency strategy defined for every effectful call
- [ ] Quotas and cost limits known
- [ ] Identity and least-privilege permissions listed
- [ ] Exit plan written
- [ ] Registry entry created with `status: proposed`

### A.2 Pre-merge (every PR touching a boundary)

- [ ] Vendor and wire types stay inside the adapter
- [ ] Timeouts on every outbound call; retries only in the adapter, only for idempotent operations
- [ ] Unknown values and malformed payloads handled and tested
- [ ] Port conformance suite passes for real (sandbox) and fake adapters
- [ ] Failure-injection tests for the starred cases in Part IX.2
- [ ] Contract diff and consumer contract verification green
- [ ] Change phase stated (expand, migrate or contract); rollback safety stated
- [ ] Behaviour change behind a flag with owner and expiry
- [ ] Registry entry matches code (`check` green)
- [ ] No secrets, personal data or tokens in logs, spans, events or fixtures

### A.3 Pre-launch (before production traffic)

- [ ] Production credentials in the secret manager with rotation configured
- [ ] Egress rule and ingress gateway rules deployed from the registry
- [ ] Dashboard, SLO and burn-rate alerts live; runbook linked from alerts
- [ ] Kill switch tested in staging
- [ ] Webhook verification, dedupe and polling fallback tested end to end (if inbound)
- [ ] Reconciliation job scheduled for critical objects (if async vendor)
- [ ] Rollout plan: internal → canary → ramp, with metrics to compare
- [ ] On-call briefed; vendor support contact and account ID in runbook
- [ ] Registry entry moved to `status: active` with `review_due` set

### A.4 Retirement

- [ ] Registry entry `deprecated` with sunset date; consumers notified
- [ ] Usage metrics at zero for the declared period
- [ ] Code, adapters, fakes, lifecycles and routes removed
- [ ] Credentials revoked at the vendor and deleted from the secret manager
- [ ] Egress and ingress rules removed
- [ ] Data held by the vendor exported or deleted per contract; deletion confirmed
- [ ] Copies listed in the registry cleaned up or retention confirmed
- [ ] Registry entry `status: retired`, kept for registry.retired\_retention
