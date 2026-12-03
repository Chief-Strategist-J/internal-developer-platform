# Package & Feature Structure Contract v3.0

Nov 27, 2026 · @Chief

## Header and Version

Version 3.0 merges the Package Folder Structure rule and the Feature Structure Contract 2.1 into one source of truth, resolves their eight contradictions, and adds the missing cross-feature, data-ownership and enforcement invariants. It is a breaking change for projects on 2.1; see Appendix B.

```yaml
---
agent_role: "Lead Systems Architect & Package/Feature Structure Compliance Enforcer"
trigger: "ON_REFERENCE | ON_CONTEXT_LOAD | ON_PACKAGE_CREATION | ON_FEATURE_CREATION"
scope: "All polyglot packages, services and features (backend and frontend): creation, refactoring, code generation, maintenance"
mode: "Strict. MUST rules block; SHOULD rules warn; MAY rules inform"
contract_version: "3.0.0"
supersedes: ["Feature Structure Contract 2.1", "Package Folder Structure and Sequential Scaffolding Order (unversioned)"]
source_of_truth_per_feature: "src/features/<feature>/context.yml"
---
```

**How to read this contract.** Every rule has an ID (for example `G-04`, `X-02`), a level (MUST, SHOULD, MAY), a one-line reason, and the check that enforces it (Part XII). A rule without a check is labelled ADVISORY. When two rules seem to conflict, Part 0 decides which wins.

### What changed from 2.1

| Area | 2.1 | 3.0 | Why |
| --- | --- | --- | --- |
| Documents | Two files, overlapping, with a duplicated guardrail block | One contract; package and feature rules are Parts II and V | Two sources drifted and contradicted each other |
| Cross-feature calls | Not covered; `index` exported the domain service | Features never import features; `index` exports the Module only (Part IV) | Feature-to-feature imports are the first thing that breaks a modular monolith |
| Routers and handlers | Central `src/api/rest/v1/` and feature-local `api/` both allowed | Feature-local only; `src/api/` holds shared ingress plumbing | Central folders become merge hotspots at hundreds of features |
| Driver adapters | `src/infra/` and feature `infrastructure/adapters/` both claimed them | Clients and pools in `src/infra/`; repository adapters in the feature | Removes contradiction G4 vs Invariant A |
| Middleware | `src/shared/middleware/` (violates pure-shared rule) | `src/infra/middleware/` | Middleware performs IO |
| Data | Package-level migrations, no ownership | One schema and one DB role per feature; feature-local migrations | Shared tables are invisible coupling |
| Events | Kafka adapter beside a UnitOfWork (dual write) | Transactional outbox is mandatory for state-change events | DB commit and broker produce are not atomic |
| Background work | No slot | `module` and `lifecycle` roles; only the composition root starts work | Hidden tickers in constructors |
| Generated code | Forbidden by the closed file set | `generated/` slot, never hand-edited | SDKs, proto stubs and sqlc are required elsewhere in the contract |
| Comments | Zero inline comments | Directives and `WHY:` comments allowed | Strict reading deleted `//go:generate`, `# noqa` |
| Errors | `try/catch` at every boundary | Explicit error boundary per language profile | Go and Rust have no try/catch |
| Tracing | Span in every layer, including pure rules | Spans at ingress, service operations and IO only | Trace cost at high volume; keeps rules pure |
| Scaffolding | Every subsystem plus `.gitkeep` always | Only subsystems declared in `.package-meta.yaml` | Contradicted the non-assumption rule |
| Enforcement | Prose only | Every MUST maps to a CI check (Part XII) | Unenforced rules decay |

### Agent Quick Card

Load this card on every action; open a Part only when the card points to it or a check fails.

**Before any change**

1. Read `.package-meta.yaml` and the target feature's `context.yml` (Part XI).
2. Declare first, then build: a new role, port, adapter, lifecycle, topic, event or capability goes into `context.yml` in the same change.
3. Create packages and features only with the CLI (Part XI.2).
4. Run `check`; never propose a change with failing MUST checks.
5. If a rule and the request conflict, stop and ask (Part 0.2).

**Where code may depend (Part III)**

```text
main/cmd ─► app ─► features ─► shared ;  infra ─► shared ;  features ✗─► other features
only app/ (bridges, capability bindings, module list) may name two features
```

**How features talk (Part IV)**

```text
need answer before changing anything?  no ─► TELL (outbox event)
                                        yes ─► tolerate staleness? ─► SHARE (own projection)
                                                  no ─► 3+ consumers? ─► kernel capability : consumer port + bridge
```

**Never**

- Import another feature, read its tables, or publish to the broker outside the outbox (G-02, G-08, G-09).
- Start goroutines, threads, timers or connections in constructors, `service/` or `domain/` (G-11).
- Retry outside an adapter, or retry a non-idempotent call without a key (R-01).
- Read environment variables outside `src/infra/config/` (G-07).
- Create files outside roles 01–19 and Invariants A–G, or name files by order (F-04, F-05).
- Leave a placeholder unsubstituted (G-14).

**Always**

- Deadline on every outbound call; identity and tenant only from middleware (P1-1, P1-2).
- State change + event in one transaction; consumers deduplicate by event ID (P1-3, P2-2).
- Migrations compatible with the previous release (P4-2).
- Errors typed and mapped once per boundary; spans at ingress, service and IO only (Part VIII).

**Feature file shape (Part V.3):** `src/features/<feature>/` = `context.yml` · `index` · `<feature>.module` · `api/` · `contracts/` · `service/` · `domain/` · `infrastructure/` · `database/` · `messaging/` · `generated/` · `tests/`.

## Part 0: Normative Language, Precedence and Exceptions

Rules are binding only at the level they state, conflicts resolve by a fixed precedence, and every exception is a recorded, expiring waiver.

### 0.1 Levels (RFC 2119)

| Level | Meaning | CI behaviour |
| --- | --- | --- |
| MUST / MUST NOT | Invariant. Violating it breaks correctness, security, data integrity or extractability | Build fails |
| SHOULD / SHOULD NOT | Default. Deviate only with a written reason in `context.yml` (`deviations:`) | Warning, reviewed in PR |
| MAY | Permitted option | None |

### 0.2 Precedence when rules appear to conflict

1. Security, data integrity and compliance (Part VII, Part VI auth chain).
2. Dependency direction and isolation (Parts III and IV).
3. Contract and compatibility rules (Part II, Part IV).
4. Structure and naming (Parts V, IX).
5. Style (comments, file naming).

A lower item never justifies breaking a higher one. If a real conflict remains, the agent MUST stop and ask; it MUST NOT pick one silently.

### 0.3 The non-assumption invariant (G-00)

- Agents and engineers MUST NOT invent requirements, files, subsystems or dependencies that were not requested or declared in `context.yml` / `.package-meta.yaml`.
- Before hand-writing parsing, math, retry, scheduling, migration or query-generation logic, they MUST check for an established production library and use it.
- "Declared" beats "possible": a Tier X role or package subsystem exists only when its trigger is declared.

### 0.4 Exception process (waivers)

Strict rules with no exception path get bypassed silently. Exceptions are therefore explicit:

- A waiver lives in the feature's `context.yml` under `waivers:` with `rule`, `reason`, `owner`, `expires` (date) and `tracking` (issue link).
- CI reads waivers: a waived MUST becomes a warning until `expires`, then fails again.
- Waivers MUST NOT be granted for Part VII data rules (ownership, outbox, PII) or for G-01 cross-package isolation.
- Existing violations at adoption time are recorded once in a generated `violations.todo.yml` (ratchet). The file may only shrink; any new violation fails CI.

### 0.5 Versioning of this contract

- MAJOR: a MUST is added, removed or tightened, or a path moves.
- MINOR: a SHOULD or MAY is added; a clarification changes behaviour of a check.
- PATCH: wording only.
- Every project pins the version in `.package-meta.yaml` (`structure_contract: 3.0.0`). Upgrades are explicit PRs.

### 0.6 Placeholder grammar (G-14, MUST)

- `<name>` marks a placeholder: `<feature>`, `<provider>`, `<consumer>`, `<capability>`, `<entity>`, `<package>`, `<process>`, `[ext]`. Agents MUST substitute every placeholder before creating a file, folder, table, topic or identifier.
- `{name}` in older text (for example `{role}`, `{process}`, `{tier}`, `{protocol}`) means exactly the same as `<name>`. New text uses `<name>` only.
- `<feature>` is always the canonical feature name from `context.yml` `feature:`, transformed only by the language profile (Appendix A: lowercase, hyphen or underscore form).
- A literal `<`, `>`, `{` or `}` MUST NOT appear in any generated file, folder, table, topic or symbol name. The architecture test fails on one.
- Placeholders in examples are not requirements: a placeholder line describes a shape, and only declared roles (Part V.3, Tier X) are created.

## Part I: Universal Guardrails

These guardrails (G-00 to G-13 below, G-14 in Part 0.6) apply to every package and feature in every language; each one is enforced by the check named in Part XII.

| ID | Level | Rule | Reason |
| --- | --- | --- | --- |
| G-00 | MUST | Non-assumption and existing-library rule (Part 0.3) | Unrequested code is unowned code |
| G-01 | MUST NOT | A package imports another package's source. Inter-package calls go through published, versioned contracts and generated clients in `src/infra/clients/` | Packages deploy and version independently |
| G-02 | MUST NOT | A feature imports another feature's code. Only `src/app/` and `src/main` may reference more than one feature (Part IV) | Keeps features deletable and extractable |
| G-03 | MUST | Contract-first for contract changes: a change that adds or alters an external contract (OpenAPI, GraphQL SDL, Proto, AsyncAPI, event schema) merges the contract in a contract-only PR before implementation. Changes that leave contracts unchanged need no contract PR | Consumers agree before producers build; bug fixes are not blocked |
| G-04 | MUST | One contract format per endpoint. A feature MAY expose several protocols (Part V, Invariant C), each with its own contract | No speculative contract generation |
| G-05 | MUST | Connection pools, broker clients, driver SDK setup and external API clients live in `src/infra/`. Feature repository adapters live in `features/<feature>/infrastructure/adapters/` and receive those clients by injection; they MUST NOT open raw connections | One owner per connection; features stay testable |
| G-06 | MUST | `src/shared/` contains zero business logic, zero mutable state, zero IO. Middleware, telemetry exporters and anything with IO live in `src/infra/` | Shared code must be safe to import from anywhere |
| G-07 | MUST | Configuration is validated against `config/env.schema` by `src/infra/config/` before boot. Features receive typed config objects; they MUST NOT read the environment directly | Fail at boot, not at 3 a.m. |
| G-08 | MUST | Each feature owns its data: its own database schema, its own DB role, its own migrations. No cross-feature joins, reads or writes (Part VII) | Shared tables are the coupling static checks cannot see |
| G-09 | MUST | A state change and the event announcing it are written in one transaction via the outbox (Part VII) | DB commit and broker produce are not atomic |
| G-10 | MUST | Every event handler, consumer and retried operation is idempotent (Part VII) | All delivery and retry is at-least-once |
| G-11 | MUST NOT | A constructor, `init`, import or module load starts goroutines, threads, timers, consumers or connections. Long-running work implements `Lifecycle` and is started only by the composition root (Part III) | Tests stay hermetic; deployment decides what runs where |
| G-12 | MUST | Comments follow the comment rule: header docblock carries the blueprint; inside bodies only tool directives and `WHY:` comments are allowed (Part VIII.5) | Strict 2.1 reading deleted compiler directives |
| G-13 | MUST | Scaffolding and workspace indexing run through the local CLI only (Part XI); never through an HTTP API | Reproducible, offline, auditable scaffolding |

### Removed from 2.1

- **Mandatory `.gitkeep` in every directory** is removed. Directories exist when their subsystem is declared (Part II). `.gitkeep` MAY be used for a declared but still empty directory.
- **"No implementation change before a contract PR"** is narrowed to contract-changing work (G-03).

## Part II: Package Structure and Scaffolding Order

A package contains only the subsystems its `.package-meta.yaml` declares, scaffolded in the order manifest → contracts → config → src core → data → messaging → features → deploy → scripts.

### II.1 The package manifest decides what exists (P-01, MUST)

```yaml
# .package-meta.yaml
name: <package>
language: <go | python | typescript | rust | java | csharp>
structure_contract: 3.0.0
subsystems:
  contracts: [openapi, asyncapi]         # declared formats only
  database: [postgres]
  messaging: [kafka]
  deploy: [docker, helm, argocd]
  frontend: false
process_roles: [api, worker, migrate]
features_registry: src/app/modules
middleware_omissions: []                 # VI.1: { middleware, reason } only when justified
thresholds:                              # tunable defaults (V.8, VII.3); change with a reason
  outbox_cdc_schema_count: 50
  outbox_cdc_db_cpu_share: 0.05
  outbox_lag_p99_seconds: 5
  outbox_cdc_events_per_second: 2000
  feature_max_sub_services: 5
  feature_max_machines: 3
  feature_max_event_types: 10
  feature_cochange_merge_ratio: 0.7
  ask_max_depth: 2                       # X-06; lowering is allowed, raising needs an ADR
owners: "@<team>"
```

Cypher migrations, Terraform, GraphQL, Kustomize overlays and every other optional subsystem are created only when listed. The scaffolder reads this file; agents MUST NOT add a subsystem without changing it first.

### II.2 Package layout

```text
<package>/
├── .package-meta.yaml              # (P-01) declared subsystems, contract version, owners
├── go.mod | pyproject.toml | package.json | Cargo.toml
├── CODEOWNERS                      # one owner per feature directory
├── contracts/                      # PUBLISHED wire contracts (consumed by others)
│   ├── openapi/<feature>/v1/       # declared formats only
│   ├── proto/<feature>/v1/
│   ├── graphql/<feature>/v1/
│   └── asyncapi/<feature>/v1/      # event schemas, one versioned schema per event type
├── config/
│   ├── env.schema                  # every env variable, typed, with defaults
│   └── defaults.yaml
├── database/                       # package-level, declarative, no runtime code
│   ├── topology.yaml               # replication, quorum, per-feature schema list (generated)
│   ├── roles.sql                   # one DB role per feature (generated from context.yml)
│   └── schema.lock                 # checksum of all applied migrations (generated)
├── messaging/                      # package-level, declarative
│   ├── policies/                   # DLQ and retry policies
│   └── topics.lock                 # checksum of provisioned topics (generated)
├── src/
│   ├── main.[ext]                  # composition root (Part III)
│   ├── app/                        # module registry + wiring helpers (Part III)
│   ├── api/                        # shared ingress plumbing only: server, mounting, versioning
│   ├── features/<feature>/         # Part V (backend) / Part IX (frontend)
│   ├── infra/                      # IO owners
│   │   ├── config/                 # loads and validates config/env.schema
│   │   ├── db/                     # pools, UnitOfWork impl, migration runner
│   │   ├── messaging/              # producers, consumers, outbox relay
│   │   ├── middleware/             # trace, error, auth, tenant, deadline, idempotency, rate limit
│   │   ├── resilience/             # R-01 decorators: tracing, cache, breaker, bulkhead, retry, timeout
│   │   ├── observability/          # tracer, meter, logger setup
│   │   └── clients/{package}/      # generated SDKs for other packages (G-01)
│   │       └── generated/
│   └── shared/                     # pure: zero IO, zero state, zero business logic
│       ├── kernel/                 # Part X generic types and cross-feature contracts
│       ├── errors/  types/  constants/  utils/
├── deploy/                         # declared targets only
│   ├── docker/  helm/  k8s/  argocd/  terraform/
│   ├── topology/network_map.yaml   # sibling services: hostnames, ports, protocols
│   └── release/                    # deploy.sh, rollback.sh
└── scripts/
    ├── run/  migrate/  test/  generate/
```

### II.3 Key changes from the 2.1 layout

- **Database runtime moved.** `database/engine/` (connection, transaction, executor, runner) is now `src/infra/db/`. `database/` holds declarative assets only (fixes the G-05 contradiction).
- **Migrations moved into features.** Each feature owns `features/<feature>/database/migrations/` (Part VII). The package-level `schema.lock` aggregates them.
- **Topic manifests moved into features.** Each feature declares the topics it produces in `features/<feature>/messaging/topics.yaml`. The package-level `topics.lock` aggregates them.
- **Seeds** live with the feature that owns the data: `features/<feature>/database/seeds/`.
- **`src/api/` shrank.** It no longer holds feature routers or handlers, only the server, route mounting and API-version plumbing. Feature routes live in the feature (Part V).

### II.4 Mandatory scaffolding order (P-02, MUST)

| Step | Create | Gate before next step |
| --- | --- | --- |
| 1 | `.package-meta.yaml`, language manifest, `CODEOWNERS` | Subsystems and owners declared |
| 2 | `contracts/` for declared formats | Contract lint passes (Part XII) |
| 3 | `config/env.schema` | Schema validates |
| 4 | `src/main`, `src/app/`, `src/infra/` (declared parts), `src/shared/kernel/` | Empty app boots and shuts down cleanly |
| 5 | `database/` (if declared) | Migration runner connects |
| 6 | `messaging/` (if declared) | Broker reachable in dev compose |
| 7 | Features, one at a time, via `scaffold-feature` (Part XI) | Architecture tests pass |
| 8 | `deploy/` for declared targets | Manifests render |
| 9 | `scripts/` | `scripts/test/*` run green |

Why this order: declarations first, so nothing is assumed; contracts before code (G-03); a bootable empty core before features, so wiring problems surface before business logic exists; deployment last, because it depends on ports, config and health endpoints.

## Part III: Layering and Dependency Direction

Dependencies point only downward through five layers, and only the composition root knows every feature.

### III.1 The layers (L-01, MUST)

```text
Layer 4   src/main.[ext]  |  src/cmd/{role}/main.[ext]     composition roots: build, wire, start, stop
              │
Layer 3   src/app/                                        module registry, cross-feature bridges
              │
Layer 2   src/features/{a}    src/features/{b}   ...        business capability, isolated islands
              │        ✗ never ↔ each other ✗
Layer 1   src/infra/                                      IO owners: db, messaging, middleware, clients
              │
Layer 0   src/shared/  (kernel, errors, types, utils)     pure contracts and generic types
```

| From ↓ may import → | shared | infra | features | app | main |
| --- | --- | --- | --- | --- | --- |
| shared | itself only | no | no | no | no |
| infra | yes | itself | no | no | no |
| a feature | yes | only `infra/clients/*` generated SDK types | **only itself** | no | no |
| app | yes | yes | yes, each feature's `index` only | itself | no |
| main / cmd | yes | yes | no (goes through app) | yes | — |

Feature adapters MAY import third-party driver libraries for types and query execution (for example a Postgres or Kafka client library). They MUST receive connections and clients by injection (G-05).

### III.2 The composition root (L-02, MUST)

- `src/main.[ext]` is the default single entry point and follows the main-file lifecycle rule (`07-main-file.md`).
- When one package runs in several process roles (API server, worker, migrator), each role gets `src/cmd/{role}/main.[ext]`. Every role uses the same registry and selects modules by role, never by copy-pasted wiring.
- A composition root MAY: load config, build infra clients, build modules from the registry, mount routes, register consumers, start and stop lifecycles, expose health endpoints.
- A composition root MUST NOT contain business rules, SQL, request handling, or conditionals on feature internals.

### III.3 The module registry (L-03, MUST)

- `src/app/modules.[ext]` holds one explicit, ordered list of enabled modules. Adding a feature means one line in this list.
- Implicit self-registration (`init()` side effects, decorators that register on import, classpath scanning) is forbidden. The list must be readable in a PR diff.
- At 100+ features the registry MAY be generated from `features/*/context.yml` by `scripts/generate/`; the generated file is committed and diffable.
- When manual wiring of dependencies becomes the bottleneck, the package MAY adopt compile-time DI (Go: Wire; JVM: Dagger; TS: explicit factories). Runtime-reflection DI containers SHOULD NOT be used.

### III.4 Lifecycle (L-04, MUST)

Everything that runs continuously (consumers, outbox relay, schedulers, workflow runners, cache warmers) implements the kernel `Lifecycle` contract (Part X) and is returned by a module, never started by it.

- Start order: infra lifecycles, then module lifecycles in registry order. Stop order: exact reverse.
- `Start` MUST return after the component is ready or fail; it MUST NOT block forever.
- `Stop` MUST honour a deadline, drain in-flight work, commit consumer offsets, and be safe to call twice.
- A module declares in `context.yml` which process roles run each lifecycle (`roles: [worker]`), so the same code can run in the API process during development and in a dedicated worker in production.

### III.5 Extraction test (L-05, SHOULD, checked quarterly)

A package is healthy when, for any feature X:

1. Deleting `features/X` and its registry line leaves every other feature compiling.
2. No `service/` or `domain/` file starts concurrency or timers.
3. X can run as its own deployment by adding a `cmd/X` root and swapping in remote adapters in `src/app/`, with no change to other features' business code.

## Part IV: Cross-Feature Communication

Features talk through exactly three channels (ASK, TELL, SHARE), never by importing each other, so any feature can be deleted, replaced or extracted by changing only `src/app/`.

### IV.1 The three channels (X-01, MUST)

| Channel | Use when | Mechanism | Coupling |
| --- | --- | --- | --- |
| ASK (synchronous) | The caller cannot proceed safely without the answer before any side effect (authorization, existence check that must not be stale) | Kernel capability contract or consumer port, satisfied in `src/app/` | Temporal: caller waits |
| TELL (asynchronous) | Something happened and others may react (audit, alerts, cache invalidation, projections, follow-up work) | Event written to the producer's outbox in the same transaction (Part VII) | None at runtime |
| SHARE (read copy) | A feature needs another feature's data to answer queries | Consumer builds its own projection in its own schema from TELL events | Staleness, declared |

Default is TELL. ASK requires a one-line justification in `context.yml` (`asks: … reason:`). Reading another feature's tables is never a channel (G-08).

### IV.2 Kernel capability contracts (X-02, MUST)

- A capability many features need on their hot path (authorization, identity, tenant resolution, feature flags, audit append) is an interface in `src/shared/kernel/capabilities/{name}/`.
- The interface contains only kernel types. No feature types, no driver types.
- Exactly one feature declares `provides: [<capability>]` in its `context.yml`. CI fails on zero or multiple providers in one process role. When the provider's module does not run in a process role whose features ask for the capability, that role binds a remote adapter from \`src/infra/clients/\` instead.
- Consumers import the kernel interface, never the provider.

### IV.3 Consumer ports and bridges (X-03, MUST)

- A need specific to one feature (for example "is this task lease allowed?") is a port the consumer owns: `features/<feature>/infrastructure/ports/<feature>.{capability}.port.[ext]`, using only the consumer's own types or kernel types.
- The port is satisfied by a bridge: `src/app/bridges/{consumer}__{provider}.bridge.[ext]`. A bridge adapts the provider's `index` exports or kernel capability to the consumer's port and translates types both ways.
- Bridges are the only code allowed to reference two features. Bridges MUST contain no business rules; they translate and delegate.

### IV.4 Promotion rule (X-04, SHOULD)

When three or more consumer ports describe the same capability, promote it to a kernel capability (Part IV.2) and delete the ports. This prevents five slightly different "permission checker" interfaces drifting apart.

### IV.5 What a feature's `index` exports (X-05, MUST)

| Exported | Not exported |
| --- | --- |
| `Module` constructor (routes, handlers, lifecycles, migrations, topics) | Services, repositories, rules, machines, workflows |
| Implementations of kernel capabilities it `provides` | Domain types and DTOs |
| Bridge-facing functions declared in `context.yml` `exposes:` | Adapters, queries, internal ports |

In languages with compiler-enforced visibility, internals MUST sit under a private boundary (Go: `features/<feature>/internal/`; Rust: `pub(crate)`; Java/Kotlin: JPMS module or `internal`; C#: `internal` + separate assembly). In Python and TypeScript, the import-rule check in Part XII is the boundary.

### IV.6 Synchronous call limits (X-06, MUST)

- ASK chains inside one package MUST NOT exceed depth 2 (A asks B, B asks nothing further synchronously). Deeper chains are redesigned as TELL plus SHARE.
- Cycles in the ASK graph are forbidden. CI builds the graph from `context.yml` `asks:` and fails on cycles.
- Every ASK carries the caller's deadline. A bridge MUST NOT add retries; retry policy belongs to one layer only (Part VIII).

**What counts as a hop (X-06a, MUST).** A hop is one synchronous call from one feature's code into another feature's code, through a kernel capability or a bridge. Depth is the longest chain of nested hops inside one request; sibling calls made one after another do not add depth.

```text
route-authorization (middleware) ─► <provider>              depth 1
                                    └─► <other-capability>  depth 2   ✓ limit reached
<consumer>.service ─► <provider>                            depth 1   (new chain, sibling)
<consumer>.service ─► <provider> ─► <x> ─► <y>              depth 3   ✗ redesign as TELL + SHARE
```

Calls into `src/infra/` and to external systems are not hops, but they consume the same deadline (P1-1).

### IV.7 Events between features (X-07, MUST)

- The producer owns each event schema in `contracts/asyncapi/<feature>/v1/`. Consumers never shape a producer's schema.
- Event names are past-tense facts: `<feature>.{entity}.{verb_past}.v{n}` (for example `<feature>.<entity>.revoked.v1`).
- Within a version only additive, optional changes are allowed. A breaking change creates `v{n+1}`; the producer dual-publishes both versions for at least two releases or 30 days, whichever is longer.
- Compatibility is checked by tooling (schema registry mode `FULL_TRANSITIVE` for events that are retained or replayed; at least `BACKWARD` otherwise).
- Events carry `event_id`, `occurred_at`, `producer`, `schema_version`, `trace_id`, `tenant_id`, and an aggregate key used for ordering.

### IV.8 Projections (SHARE) (X-08, MUST)

- A consumer that needs another feature's data subscribes to its events and maintains a projection table in the consumer's own schema.
- `context.yml` declares `max_staleness` for each projection. If a use case cannot tolerate it, that use case is an ASK.
- Projections MUST be rebuildable from event history or a provider snapshot endpoint; the rebuild procedure is part of the consumer's workflows.

### IV.9 Cross-feature transactions (X-09, MUST NOT)

No transaction spans two features' schemas. Multi-feature business processes are sagas: the initiating feature owns a workflow (`domain/workflows/<feature>.{process}.workflow`) whose steps are TELLs and ASKs, each idempotent, each with a declared compensation.

### IV.10 Worked pattern: provider and consumer

```text
src/shared/kernel/capabilities/<capability>/   <capability>.contract (interface + kernel types only)
src/features/<provider>/                       context.yml provides: [<capability>]; emits <provider>.<entity>.<verb_past>.v1
src/features/<consumer>/
  infrastructure/ports/<consumer>.<need>.port  consumer-owned, feature-specific need
src/app/capability-bindings                    <capability> → <provider>
src/app/bridges/<consumer>__<provider>.bridge  implements <consumer>.<need>.port using <provider> exposes
src/app/modules                                [<provider>.module, <consumer>.module]
```

- `<consumer>` calls the kernel `<capability>` contract for the shared check and its own `<need>` port for its specific check. It never imports `<provider>`.
- Side effects of `<provider>` that others care about (audit, alerts, cache invalidation, follow-up work) are TELL events from `<provider>`'s outbox.
- Recurring work of `<provider>` is a workflow in its `domain/workflows/`, run by a `Lifecycle` that its module returns, with `roles: [worker]`.
- Extracting `<provider>` into its own package changes only `src/app/` bindings and bridges and adds a remote adapter in `src/infra/clients/` (C.8). `<consumer>` code is unchanged.

## Part V: Backend Feature Structure (Stateless Hexagonal Core)

A backend feature is a self-contained folder with a closed set of 19 roles: everything it needs to serve, persist, publish and run in the background lives inside it, and only its `index` is visible outside.

### V.1 Separation of paradigms (F-01, MUST NOT)

Backend hexagonal roles (`service`, `handler`, `queries`) and frontend triad roles (`state`, `controller`, `ui`) never share a feature folder. A capability with both sides has two features: `features/<feature>/` (backend package) and the frontend feature in the frontend package.

### V.2 Statelessness, precisely (F-02, MUST)

- `service`, `rules`, `machine` and `workflow` hold no mutable fields beyond injected dependencies. No in-memory state classes, no caches, no counters.
- Adapters MAY hold infrastructure state (circuit breaker windows, cache handles, pool references, rate-limit buckets). That state MUST be concurrency-safe and MUST be safe to lose on restart.
- Anything that must survive a restart lives in the feature's database schema or the broker.

### V.3 Role table and logical flow

Naming: `<feature>.{role}.[ext]` (`<feature>_{role}` for snake\_case languages). Tier C = always created. Tier X = created only when its trigger is declared in `context.yml`. All paths are relative to `src/features/<feature>/`.

| Step | Role | Path | Tier | Trigger / purpose |
| --- | --- | --- | --- | --- |
| 01 | router | `api/rest/v1/<feature>.router` | C\* | Mounts the feature's endpoints. \*Only when the feature has HTTP ingress |
| 02 | handler | `api/{protocol}/v1/<feature>.{protocol}.handler` | C\* | Parses input, opens the ingress span, maps results to envelopes. One file per protocol (Invariant C) |
| 03 | schema | `contracts/<feature>.schema` | C | Anti-corruption layer: `fromApi` validates and maps in, `toApi` maps out |
| 04 | types | `contracts/<feature>.types` | C | Domain models, input/output DTOs, domain error types (internal, not exported) |
| 05 | context | `context.yml` | C | Machine-readable declaration: ports, provides, asks, events, schema, roles, waivers (Part XI) |
| 06 | service | `service/<feature>.service` | C | Orchestrator: rules, machine, workflows, `UnitOfWork`, outbox writes, outbound ports |
| 07 | rules | `domain/rules/<feature>.rules` | X | Decision tables as data (priority, deny-override). Trigger: two or more business conditions decide an outcome |
| 08 | machine | `domain/machines/<feature>.machine` | X | Entity lifecycle with three or more states |
| 09 | workflow | `domain/workflows/<feature>.{process}.workflow` | X | Multi-step process or saga (Part IV.9); pure step definitions |
| 10 | ports | `infrastructure/ports/<feature>.{target}.port` | C | Outbound contracts: repository, consumer ports for other features, external systems |
| 11 | adapters | `infrastructure/adapters/<feature>.{impl}.{target}.adapter` | C | Implementations of ports, wrapped in resilience decorators (Part VIII) |
| 12 | queries | `infrastructure/queries/<feature>.{engine}.queries` | X | Named, parameterized queries. Trigger: a persistence port exists |
| 13 | index | `index` (Go: package root) | C | Public surface: `Module`, provided capabilities, declared `exposes` (Part IV.5) |
| 14 | tests | `tests/<feature>.{tier}.test` | C | Tiers per Invariant F, plus mandatory `architecture` and `port-conformance` tiers |
| 15 | module | `<feature>.module` | C | Assembles the feature from injected infra: returns routes, handlers, lifecycles, migrations, topics, provided capabilities |
| 16 | lifecycle | `infrastructure/lifecycle/<feature>.{name}.lifecycle` | X | Long-running runner (consumer, scheduler, workflow runner) implementing kernel `Lifecycle` |
| 17 | migrations | `database/migrations/``<yyyymmddhhmmss>_<description>``.{up,down}.sql` (+ `seeds/`) | X | Schema changes for this feature's schema only. Trigger: persistence port exists |
| 18 | topics | `messaging/topics.yaml` | X | Topics this feature produces, with partitions, retention, keys. Trigger: feature emits events |
| 19 | generated | `generated/` | X | Output of code generators (sqlc, protoc, OpenAPI server stubs). Never hand-edited |

### V.4 Permitted multi-file invariants (F-03)

The default is exactly one file per role. These invariants allow more, and nothing else does:

- **A. Adapters per implementation.** One file per concrete adapter of a port: `<feature>.memory.repository.adapter`, `<feature>.postgres.repository.adapter`, `<feature>.kafka.downstream.adapter`. All satisfy the same port and pass the same conformance suite.
- **B. Sub-services and sub-rules per sub-domain responsibility.** For example `authentication.service`, `authorization.service`, `token.service` with matching `domain/rules/*.rules`. Trigger: the responsibilities change for different reasons. If a sub-service is needed by another feature, that is a signal the feature should be split, not that the sub-service should be exported.
- **C. Handlers per ingress protocol.** `api/rest/v1/`, `api/events/v1/`, `api/grpc/v1/`, each with its own contract (G-04).
- **D. Queries per storage engine.** `<feature>.sql.queries`, `<feature>.vector.queries`, `<feature>.cache.queries`.
- **E. Workflows per process.** `<feature>.ingest.workflow`, `<feature>.reindex.workflow`, `<feature>.purge.workflow`.
- **F. Tests per pyramid tier.** `rules`, `machine`, `workflow`, `integration`, `schema`, plus `architecture` and `port-conformance` (Part XII).
- **G. Lifecycles per runner.** One file per long-running component: `<feature>.outbox-consumer.lifecycle`, `<feature>.prune-scheduler.lifecycle`.

### V.5 Closed file set (F-04, MUST)

- Only roles 01–19 and Invariants A–G may exist in a backend feature. No `helpers`, `utils`, `common`, `misc` or `temp` files.
- Logic that seems to need a helper belongs to an existing role: a mapping goes in `schema`, a decision in `rules`, a pure generic function in `src/shared/utils/` (only if it has no domain meaning), a query builder in `queries`.
- Agent scratch notes go in a git-ignored `.agent-notes.md`, never in `context.yml` or source.

### V.6 Canonical backend layout

```text
src/features/<feature>/
├── context.yml                                   # (05)
├── index.[ext]                                   # (13) public surface only
├── <feature>.module.[ext]                              # (15)
├── api/
│   ├── rest/v1/<feature>.router.[ext]                  # (01)
│   ├── rest/v1/<feature>.rest.handler.[ext]            # (02)
│   └── events/v1/<feature>.events.handler.[ext]        # (02) Invariant C
├── contracts/
│   ├── <feature>.types.[ext]                           # (04)
│   └── <feature>.schema.[ext]                          # (03)
├── service/<feature>.service.[ext]                     # (06)
├── domain/
│   ├── rules/<feature>.rules.[ext]                     # (07) X
│   ├── machines/<feature>.machine.[ext]                # (08) X
│   └── workflows/<feature>.{process}.workflow.[ext]    # (09) X
├── infrastructure/
│   ├── ports/<feature>.repository.port.[ext]           # (10)
│   ├── adapters/<feature>.postgres.repository.adapter.[ext]   # (11)
│   ├── adapters/<feature>.memory.repository.adapter.[ext]     # (11) Invariant A
│   ├── queries/<feature>.sql.queries.[ext]             # (12) X
│   └── lifecycle/<feature>.{name}.lifecycle.[ext]      # (16) X
├── database/
│   ├── migrations/<yyyymmddhhmmss>_create-<feature>-schema.up.sql   # (17) X
│   ├── migrations/<yyyymmddhhmmss>_create-<feature>-schema.down.sql
│   └── seeds/dev.sql
├── messaging/topics.yaml                         # (18) X
├── generated/                                    # (19) X, never hand-edited
└── tests/
    ├── <feature>.rules.test.[ext]                      # (14)
    ├── <feature>.architecture.test.[ext]               # (14) mandatory
    └── <feature>.port-conformance.test.[ext]           # (14) mandatory when a port has 2+ adapters
```

In Go, everything except `index.go`, `<feature>.module.go`, `context.yml`, `database/`, `messaging/` and `generated/` moves under `internal/` so the compiler enforces the boundary (Appendix A).

### V.7 Naming (F-05, MUST)

- File and folder names are logical: they say what the thing is (`middleware.authentication`, `<feature>.events-consumer.lifecycle`), never where it sits in a sequence (`m01_`, `step3_`, `01-`).
- Order is declared in exactly one place per concern: the middleware chain file, the module registry, the resilience compose file, the lifecycle start order. Renaming or reordering never requires renaming files.
- Feature names are logical capability names, never team, project or customer names, so the contract reads the same in every project.
- **One exception: migrations.** Migration tools order files by a version prefix, so migrations are `<yyyymmddhhmmss>_<logical-description>.{up,down}.sql`. A timestamp, not a counter, so two branches never collide on the same number.

### V.8 Feature size signals (F-06, SHOULD)

Boundaries are the most expensive thing to get wrong, so size is checked by signals, not taste. Defaults live in `.package-meta.yaml` `thresholds:`; `check` warns when a signal fires, and the owner records the decision (split, merge, or keep with a reason) in `context.yml` `deviations:`.

| Signal | Default | Suggests |
| --- | --- | --- |
| Sub-services under Invariant B | > 5 | Split: the feature holds several capabilities |
| Entity state machines | > 3 independent lifecycles | Split by lifecycle |
| Event types produced | > 10 | Split: too many reasons to change |
| Teams committing regularly (90 days) | > 1 | Split along team lines, or assign one owner |
| Two features ASK each other (both directions) | any | Merge, or turn one direction into TELL |
| Same pair joined by a saga in most of their operations | > 50% of operations | Merge: they are one consistency boundary |
| Two features always change in the same PR | > 70% of PRs (90 days) | Merge |
| Feature with one entity, no rules, no events | — | Fold into the feature that uses it, unless it is a planned extraction |

A signal is a prompt for a decision, never an automatic split. Split along how the code runs and changes, not along names (Part XIII.5, Shopify).

## Part VI: Request Pipeline and Middleware Chain

Every ingress, HTTP, gRPC or event, passes the same ordered middleware chain from `src/infra/middleware/` before any feature code runs; features never re-implement cross-cutting concerns.

### VI.1 Mandatory HTTP/gRPC chain, outermost first (M-01, MUST)

| Order | Middleware | Responsibility | Fails with |
| --- | --- | --- | --- |
| 1 | Recover / Error | Catches panics and uncaught errors, maps to RFC 9457 Problem Details, never leaks stack traces, SQL or secrets | 500 problem+json |
| 2 | Trace | Extracts W3C `traceparent` / `tracestate` or starts a root span; binds `traceId` to the logger | — |
| 3 | Deadline | Sets `min(caller deadline, route maximum)` on the request context; propagates it downstream | 504 |
| 4 | Limits | Body size, header size, decompression ratio guard | 413 |
| 5 | Coarse rate limit | Per IP / client, before authentication, to protect the auth path | 429 |
| 6 | Authentication | Verifies token or mTLS identity; builds the kernel `Principal` | 401 |
| 7 | Tenant | Resolves tenant from verified claims only, never from request body or unverified headers | 403 |
| 8 | Fine rate limit | Per principal and tenant | 429 |
| 9 | Route authorization | Coarse check through kernel `Authorizer` (resource-level checks stay in the service) | 403 |
| 10 | Idempotency | For unsafe methods with `Idempotency-Key`: stores the response keyed by principal + route + key; replays it on retry; rejects same key with different body | 409 / 422 |
| 11 | Access audit | Writes an access record (who, route, outcome, traceId) to the \`platform\` schema or a durable local buffer, shipped asynchronously to the retained audit sink; never a synchronous call to an external sink on the request path | — |

Then: feature router (01) → handler (02) → schema (03) → service (06).

Order is fixed so that cheap rejections happen before expensive ones, identity exists before anything uses it, and errors from any later layer are still formatted by layer 1. A package MAY omit a middleware only by declaring it in `.package-meta.yaml` with a reason (for example an internal-only package with no tenants).

### VI.2 Event ingress chain (M-02, MUST)

| Order | Step | Responsibility |
| --- | --- | --- |
| 1 | Recover / Error | A failure never crashes the consumer loop; it routes to retry or DLQ per `messaging/policies/` |
| 2 | Trace | Continues the trace from event headers as a linked span |
| 3 | Deadline | Per-message processing budget |
| 4 | Schema | Validates `schema_version`; unknown major versions go to DLQ, not to the handler |
| 5 | Tenant and principal | From event envelope fields set by the producer, never inferred |
| 6 | Deduplication (inbox) | Records `event_id` in the consumer's `processed_events` table in the same transaction as the handler's writes; a duplicate is acknowledged and skipped |

Then: feature event handler (02, Invariant C) → schema → service.

### VI.3 Inbound flow (unchanged intent from 2.1, corrected locations)

```text
[Client / Producer]
      │  traceparent, deadline, credentials, Idempotency-Key
      ▼
[src/infra/middleware chain: VI.1 or VI.2]
      ▼
(01) router ─► (02) handler ─► (03) schema.fromApi ─► (04) types
      ▼
(06) service  ── child span ── UnitOfWork { (07) rules · (08) machine · (09) workflow
      │                                    repository writes + outbox append }
      ▼
(10) ports ─► (11) adapters [tracing · circuit breaker · retry · cache] ─► IO
```

### VI.4 Outbound response

- Success: the feature's envelope `{ success: true, data, meta: { traceId } }` produced by `schema.toApi`.
- Failure: RFC 9457 Problem Details (`type`, `title`, `status`, `detail`, `instance`) with `traceId` as an extension member. Domain errors map to stable `type` URIs declared in `contracts/`.
- Every response carries `X-Trace-Id` (or the gRPC trailer equivalent).
- Internal error detail goes to logs and the span, never to the caller.

### VI.5 Edge cases

- **Deadline already expired on arrival:** reject at layer 3 without touching the service.
- **Client disconnects mid-request:** cancellation propagates through the context; the UnitOfWork rolls back unless commit already happened, in which case the outbox still publishes (the work is done; the idempotency record lets the client's retry see the result).
- **Long-running operations** (above the route deadline): return 202 with an operation resource; the work runs as a workflow under a lifecycle, never by extending HTTP timeouts.
- **Streaming endpoints** (SSE, WebSocket, gRPC streams): the deadline applies per message, authentication is re-validated on token expiry, and backpressure is mandatory.

## Part VII: Data Ownership, Migrations, Outbox and Messaging

Each feature owns one schema, one database role and its own events; state changes and their events commit atomically, and every consumer is idempotent. No waivers apply to this part (Part 0.4).

### VII.1 Ownership (D-01, MUST)

- Each persistent feature owns exactly one database schema named after the feature (`<feature>`) and one role (`svc_<feature>`) with privileges on that schema only.
- Infra-owned state (idempotency records, access-audit buffer, scheduler leases, relay checkpoints) lives in one `platform` schema owned by role `svc_platform`. Features never read or write it; infra never stores business data there.
- Feature roles are applied per transaction (`SET LOCAL ROLE svc_<feature>`) on one shared connection pool. A pool per feature role multiplies connections by features × replicas and exhausts the database long before 100 features.
- Roles and grants are generated from `context.yml` into `database/roles.sql`. CI runs a grants test: connecting as one feature's role, any statement on another feature's schema MUST fail.
- Cross-feature foreign keys are forbidden. A reference to another feature's entity is an opaque ID plus, when needed, a projection (Part IV.8).
- Multi-tenant tables carry `tenant_id` and row-level security policies keyed on the session's tenant setting. RLS policies live in the feature's migrations.

### VII.2 Migrations (D-02, MUST)

- A feature's migrations touch only its own schema. CI parses migration SQL and fails on references to other schemas.
- Every migration is backward compatible with the previous release's code (expand, migrate, contract): add, then dual-write, then backfill, then switch reads, then drop in a later release.
- Every migration sets `lock_timeout` and `statement_timeout`. Index creation on live tables uses the non-blocking form (`CREATE INDEX CONCURRENTLY` in Postgres).
- Each migration has a `down` file or is marked `-- irreversible: <reason>` in its header.
- Large data backfills are workflows (role 09) run by a lifecycle, not migrations.
- `database/schema.lock` is regenerated by `scripts/migrate/` and must match in CI.

### VII.3 Transactional outbox (D-03, MUST)

A state change and the event announcing it are committed in one database transaction. Writing directly to the broker from a service or adapter after a commit is forbidden.

```text
service ── UnitOfWork.run {
              repository.save(entity)
              outbox.append(event)          # same transaction, same schema
           }
relay (lifecycle, infra) ── reads unpublished rows ─► broker ─► marks published
```

- Each feature schema has an `outbox` table: `id`, `aggregate_type`, `aggregate_id`, `event_type`, `schema_version`, `payload`, `headers` (traceparent, tenant, principal), `occurred_at`, `published_at`.
- The relay lives in `src/infra/messaging/` and runs as a lifecycle. It reads with `FOR UPDATE SKIP LOCKED` polling or a CDC connector (for example Debezium). The relay role may read and update only `outbox` tables.
- The broker partition key is `aggregate_id`, so events for one entity stay ordered.
- Delivery is at-least-once. Published rows are deleted or archived after a declared retention.
- The relay exports outbox lag (oldest unpublished age) and alerts above a threshold. For audit events, lag is a compliance metric.

**Polling or CDC (D-03a, SHOULD).** Start with `SKIP LOCKED` polling; it needs no extra infrastructure. Switch the relay to CDC when any default threshold below is crossed. Defaults live in `.package-meta.yaml` `thresholds:` and may be tuned per platform with a recorded reason.

| Signal | Default threshold | Why |
| --- | --- | --- |
| Feature schemas with an outbox in one database | > 50 | One polling query per schema per tick becomes constant background load |
| Relay polling share of database CPU | > 5% sustained | Polling competes with request traffic |
| Outbox lag p99 under normal load | > 5 s | Polling interval can no longer keep up without hammering the database |
| Write rate into all outboxes | > 2,000 events/s | Batch claims grow large and lock-heavy |

### VII.4 Idempotent consumption (D-04, MUST)

- Every consumer records processed `event_id`s in its own `processed_events` (inbox) table inside the same transaction as its writes. A duplicate is acknowledged and skipped.
- Inbox retention MUST exceed the longest possible redelivery window (maximum consumer lag tolerated plus the DLQ replay window); full replays older than that rely on the aggregate version check in D-05, so inbox tables stay bounded even when topics are retained for compliance.
- Operations retried by adapters (Part VIII.3) MUST be idempotent: natural idempotency, idempotency keys sent to the remote system, or conditional writes.

### VII.5 Ordering (D-05, MUST)

- Only per-aggregate ordering is guaranteed. Consumers MUST tolerate reordering across aggregates.
- Aggregates carry a monotonically increasing `version`. Consumers discard events with a version at or below what their projection already holds.

### VII.6 Dead letters (D-06, MUST)

- Retry and DLQ policies come from `messaging/policies/`. After the last retry, a message goes to the DLQ with the failure reason and trace ID.
- Every DLQ has an owner (from `CODEOWNERS`), an alert, and a replay command in `scripts/`.
- Messages with an unknown major schema version go straight to the DLQ.

### VII.7 Queries (D-07, MUST)

- Static queries are named constants `FLOW_{VERB}_{ENTITY}_{CRITERIA}` in `queries/`. No query strings in services or repositories.
- Dynamic filtering (optional criteria, sorting, pagination) MAY use a vetted query builder or generator (for example sqlc with nullable parameters) inside `queries/`. User input is always bound as a parameter, never concatenated.
- Pagination is keyset-based for large tables; offset pagination SHOULD NOT be used beyond small admin lists.

### VII.8 Caches (D-08, MUST)

- A cache belongs to one feature; keys are prefixed `<feature>:{tenant}:`.
- Every entry has a TTL. Invalidation is driven by the owning feature's TELL events, never by another feature writing to the cache.
- A cache miss or outage degrades to the source of truth; it never fails the request unless the route declares the cache mandatory.

### VII.9 Personal data and retention (D-09, MUST)

- `context.yml` classifies stored fields (`public`, `internal`, `personal`, `secret`).
- Personal data never goes into logs, span attributes or event headers.
- Where retention law (logs must be kept) conflicts with erasure rights, personal fields in retained events and logs are encrypted with a per-subject key; erasure destroys the key (crypto-shredding). The choice per feature is recorded in `context.yml`.

## Part VIII: Errors, Resilience, Observability and Comments

Errors are typed and mapped exactly once at each boundary, retries happen in one layer only and only for idempotent work, and spans cover IO rather than pure logic.

### VIII.1 Error boundaries (E-01, MUST)

Every boundary handles errors explicitly and converts them to typed results. How depends on the language profile (Appendix A): `try/catch` in TypeScript, Python, Java and C#; returned `error` values in Go; `Result` in Rust.

| Boundary | Converts | Into |
| --- | --- | --- |
| Adapter (11) | Driver, network, timeout, HTTP status of remote systems | `PortError` kinds: `not_found`, `conflict`, `unavailable` (retryable), `rejected`, `internal` |
| Service (06) | `PortError`, rule denials, machine guard failures | Domain errors declared in `contracts/<feature>.types` |
| Handler (02) | Domain errors | Problem Details (`type`, `status`) via the mapping table in `contracts/` |
| Middleware (VI.1 #1) | Anything uncaught, panics | 500 Problem Details; full detail to logs and span only |

- Each error is logged once, at the boundary that handles it. Catch-log-rethrow is forbidden (it multiplies log volume and hides the real handler).
- Every handled error is recorded on the active span (`record_exception`, status `ERROR`) at the boundary that converts it.
- Status mapping: validation 400 / `INVALID_ARGUMENT`; unauthenticated 401; forbidden 403 / `PERMISSION_DENIED`; not found 404; conflict and idempotency mismatch 409; rate limited 429; deadline exceeded 504 / `DEADLINE_EXCEEDED`; dependency unavailable 503 / `UNAVAILABLE`; everything else 500.

### VIII.2 Tracing and metrics (O-01, MUST)

- **Spans are created at:** ingress (middleware), each service operation, each adapter IO call, each workflow step that performs IO, each lifecycle iteration (one consumer batch, one scheduler tick).
- **Spans are not created in:** rules, machines and pure workflow step definitions. Their outcome is recorded as attributes on the parent span (`rule.id`, `rule.decision`, `machine.transition`). This keeps pure code free of tracing dependencies and keeps trace volume proportional to IO, not to logic.
- Span attributes have bounded cardinality and never contain personal data or secrets.
- Sampling is set centrally in `src/infra/observability/`: head sampling by default, with all errors and slow requests kept (tail sampling at the collector when available).
- Every service operation exports RED metrics (rate, errors, duration). Every lifecycle exports lag or backlog. Every adapter exports dependency latency and circuit state.
- Logs are structured, carry `traceId`, `spanId`, `tenant` and `feature`, and are written once per event.

### VIII.3 Resilience decorators (R-01, MUST)

Outbound adapters are wrapped in this fixed order, outermost first:

```text
withTracing( withCache( withCircuitBreaker( withBulkhead( withRetry( withTimeout( adapter ))))))
```

| Decorator | Why at this position |
| --- | --- |
| Tracing | Outermost so cache hits, open-circuit rejections and retries are all visible |
| Cache | Read ports only; a hit skips every layer below, so it never consumes breaker or retry capacity |
| Circuit breaker | Counts one logical call including its retries; when open, no retries happen at all |
| Bulkhead | Caps concurrent calls per dependency so one slow dependency cannot exhaust the process |
| Retry | Inside the breaker and bulkhead so retries cannot escape their limits |
| Timeout | Innermost: each attempt has its own timeout, always within the request's remaining deadline |

Retry rules:

- Retry only operations that are idempotent or carry an idempotency key (D-04). Non-idempotent writes are never retried blindly.
- Retry only `unavailable` and timeout errors, never `rejected`, `conflict` or validation errors.
- Exponential backoff with full jitter; at most 3 attempts; no attempt when the remaining deadline is shorter than the dependency's p50 latency.
- Retries are budgeted per dependency (SHOULD: retries no more than 10% of calls over a rolling window). Beyond the budget, fail fast.
- Retries exist in exactly one layer: the adapter nearest the dependency. Handlers, services, bridges and clients of other packages MUST NOT retry. Three layers of 3 attempts each would turn one call into up to 27.

### VIII.4 Timeouts and deadlines (R-02, MUST)

Every outbound call has a timeout no longer than the remaining request deadline. No infinite timeouts anywhere, including database statements (`statement_timeout`) and broker produce calls.

### VIII.5 Comment rule (C-01, MUST)

- **Header docblock (required).** Each file starts with a docblock describing its role, its execution blueprint and its invariants.
- **API documentation (required where the toolchain expects it).** Go doc comments on exported identifiers, Python docstrings, JSDoc/TSDoc, rustdoc, Javadoc. These are not inline body comments.
- **Allowed inside function bodies, and only these:**
  - Tool directives: `//go:generate`, `//go:embed`, `//go:build`, `//nolint:<linter> // <reason>`, `# noqa: <code>`, `# type: ignore[<code>]`, `// eslint-disable-next-line <rule> -- <reason>`, `// @ts-expect-error <reason>`.
  - `WHY:` comments of at most two lines explaining a non-obvious decision (lock ordering, a workaround for a library bug with its issue link, a deliberate performance trade-off).
  - `TODO(owner, issue-link):` with both fields filled.
- **Forbidden:** comments narrating what the code does, commented-out code, unowned TODOs.
- Agents MUST NOT delete tool directives when enforcing this rule.

## Part IX: Frontend Feature Structure (State–Controller–Model Triad)

Frontend features keep the 2.1 triad (view → controller → state → model) and gain the same isolation, contract and observability rules as the backend.

### IX.1 Role table

All paths relative to the frontend package's `src/features/<feature>/`.

| Step | Role | Path | Tier | Purpose |
| --- | --- | --- | --- | --- |
| 01 | view | `ui/<feature>.view` (+ `ui/<feature>.{part}.view` per Invariant UI-A) | C | Renders state, dispatches actions; no IO, no business decisions |
| 02 | controller | `controller/<feature>.controller` | C | Handles actions, calls the adapter, mutates state; owns the error boundary |
| 03 | state | `state/<feature>.state` | C | The single state container: values, flags (`isLoading`, `hasError`, `isDirty`), form state, derived getters |
| 04 | model | `models/<feature>.model` | C | Immutable entities and value objects |
| 05 | adapter | `adapter/<feature>.adapter` | C | Calls the backend through the generated client for the published contract; maps wire types to models |
| 06 | tests | `tests/<feature>.{controller,state,view,architecture}.test` | C | Controller flows, state transitions, view rendering, import rules |
| 07 | context | `context.yml` | C | Contracts consumed, routes contributed, events emitted to the shell |
| 08 | index | `index` | C | Exports the feature's route/entry component and its shell registration only |

### IX.2 Rules

- **UI-01 (MUST).** Exactly one state file per feature. Derived values are getters on the state, never stored copies. If one state file grows unmanageable, the feature is too big: split the feature, not the state.
- **UI-02 (MUST).** Server data is fetched only by the adapter, through the client generated from `contracts/` (G-01, G-03). A production caching/query library (for example TanStack Query) MAY back the adapter (G-00); its cache is not the feature's state.
- **UI-03 (MUST NOT).** Features import other features. Cross-feature navigation and messages go through the app shell: routes registered from each `index`, and a typed shell event bus defined in the client kernel.
- **UI-04 (MUST).** The adapter attaches `traceparent` to every request and surfaces the returned `traceId` in error states, so a user-reported error can be traced.
- **UI-05 (MUST).** The controller converts adapter errors into user-facing state (`hasError`, message key). Raw Problem Details are never rendered.
- **UI-06 (MUST).** No authorization decisions in the frontend beyond hiding controls. The backend is the authority; the UI reads capabilities from an endpoint.
- **Invariant UI-A (MAY).** A complex view may split into `ui/<feature>.{part}.view` files. Controller, state, model and adapter stay single files.

### IX.3 Flow

```text
[User gesture] ─► (01) view ─dispatch─► (02) controller ─► (05) adapter ─► generated client ─► backend
                                          │                    │
                                          │ mutates            └─ maps to (04) models
                                          ▼
                                     (03) state ─ change notification ─► (01) view re-renders
```

## Part X: Shared Kernels

The kernel holds the generic types and cross-feature contracts every feature instantiates; it contains interfaces and pure types only, and it is the most tightly governed code in the package.

### X.1 Backend kernel (`src/shared/kernel/`)

```text
Result<T, E>              ok(T) | err(E)
PortError                 { kind: not_found | conflict | unavailable | rejected | internal; cause; retryable }
Mapper<Api, Domain>       { fromApi(Api): Result<Domain, ValidationError>; toApi(Domain): Api }
Repository<T, ID, Q>      { get(ID); find(Q, Page); save(T, expectedVersion); remove(ID) }   all return Result
UnitOfWork                { run(fn(tx: TxScope)): Result }      TxScope exposes repositories + outbox for that tx
OutboxWriter              { append(tx, EventEnvelope): Result }
EventEnvelope<T>          { eventId; type; schemaVersion; aggregateId; aggregateVersion; occurredAt;
                            tenantId; principal; traceparent; payload: T }
RuleTable<Ctx, Decision>  { rules: Rule<Ctx, Decision>[]; priority; denyOverride }
StateMachine<S, Ev, Ctx>  { initial: S; transitions: Map<S, Map<Ev, { to: S; guard? }>> }
Workflow<Ctx>             { steps: Step<Ctx>[] }   Step = { id; run(Ctx): Result; dependsOn[]; compensate?(Ctx) }
Envelope<T>               { success; statusCode; data | error; meta: { traceId } }
Lifecycle                 { name(); start(ctx): Result; stop(ctx): Result; ready(): bool }
Module                    { name(); routes(); eventHandlers(); lifecycles(); migrations(); topics(); provides() }
Principal                 { subject; tenantId; roles; scopes; authTime }
Clock, IdGenerator        injected; services never call system time or random ID functions directly
capabilities/authz        Authorizer { check(Principal, Action, Resource): Result<Decision, PortError> }
capabilities/{name}       further capability contracts promoted under Part IV.4
events/generated/         event payload types generated from contracts/asyncapi (never hand-edited)
```

### X.2 Frontend kernel (`src/shared/client-kernel/`)

```text
State<T>                  central container: values, status flags, errors, derived getters
Controller<S>             base controller dispatching actions and mutating State<S>
Model                     immutable entity / value object
ApiPort<T>                transport facade returning Result<T, ProblemDetails>
ShellRoute                { path; component; requiredCapabilities[] }
ShellEvent<T>             typed cross-feature UI message on the shell bus
```

### X.3 Kernel governance (K-01, MUST)

- The kernel contains interfaces, pure types and generated event types only. No implementations with IO, no business rules, no feature-specific types.
- A new kernel type or capability needs at least two real consumers (or the promotion rule of Part IV.4). One consumer means it belongs in that feature.
- Kernel changes require review by the package's architecture owners (`CODEOWNERS`). A breaking kernel change is a MAJOR change for the package.
- Features instantiate kernel generics; they MUST NOT redefine `Result`, `UnitOfWork`, `Envelope` or any other kernel concept locally.

## Part XI: `context.yml` Schema and Scaffolding Protocol

`context.yml` is the machine-readable source of truth for each feature: CI generates import rules, database grants, topic ACLs, the ASK graph and the module registry from it, so the prose rules and the enforced rules cannot drift.

### XI.1 Schema (S-01, MUST)

```yaml
# src/features/<feature>/context.yml
feature: <feature>
type: backend                          # backend | frontend
owners: "@<team>"
status: active                         # active | deprecated (requires sunset date)
aliases: []                            # previous names after a rename (XIII.4)

provides: [<capability>]               # kernel capabilities implemented (Part IV.2)
exposes: []                            # bridge-facing functions exported by index (Part IV.5)

asks:                                  # synchronous dependencies (Part IV.6)
  - capability: <other-capability>
    reason: "<why the answer is needed before any change>"
    fallback: fail-closed              # fail-closed | <declared degraded behaviour>

events:
  produces:
    - type: <feature>.<entity>.<verb_past>.v1
      schema: contracts/asyncapi/<feature>/v1/<entity>.<verb_past>.json
      retention: <duration>
  consumes:
    - type: <provider>.<entity>.<verb_past>.v1
      handler: api/events/v1

projections:                           # SHARE (Part IV.8)
  - name: <provider>_<entity>_projection
    from: <provider>.<entity>.*.v1
    max_staleness: <duration>

persistence:
  schema: <feature>
  role: svc_<feature>
  tenant_scoped: true                  # RLS required
  data_classes: { <field>: personal, <field>: internal }
  erasure: crypto-shredding            # crypto-shredding | delete | none (with reason)

ports:
  - name: repository
    adapters: [postgres, memory]
  - name: <external-system>
    adapters: [<transport>]

lifecycles:
  - name: events-consumer
    roles: [worker]
  - name: <process>-scheduler
    roles: [worker]
    schedule: "<cron>"
    lease: true

ingress:
  rest: contracts/openapi/<feature>/v1/openapi.yaml

tiers: [rules, machine, workflow]      # Tier X roles enabled (Part V.3)

deviations: []                         # SHOULD deviations with reasons (Part 0.1)
waivers: []                            # MUST waivers: rule, reason, owner, expires, tracking (Part 0.4)
```

Rules:

- A role, adapter, lifecycle, topic or projection that exists in code but not in `context.yml` fails CI, and so does the reverse.
- `context.yml` holds declarations only. Scratch notes, plans and TODOs go in `.agent-notes.md` (git-ignored).

### XI.2 Scaffolding commands (S-02, MUST)

One CLI, one argument style. All scaffolding and indexing run locally (G-13).

```bash
# Package (reads or creates .package-meta.yaml; scaffolds declared subsystems only, in Part II.4 order)
python3 src/api/cli/folder_scaffold_cli.py scaffold-package --name <package> --base-dir <dir>

# Feature (creates Tier C roles + Tier X roles listed with --tiers; writes context.yml; adds the registry line)
python3 src/api/cli/folder_scaffold_cli.py scaffold-feature --name <feature> --package <package> \
  --type backend|frontend [--tiers rules,machine,workflow] [--base-dir <dir>]

# Workspace indexing (knowledge graph: PackageRoot -> Feature, hexagonal DAG, ASK graph)
python3 src/api/cli/folder_scaffold_cli.py graph-scan --path .

# Local enforcement (runs every Part XII check that does not need infrastructure)
python3 src/api/cli/folder_scaffold_cli.py check --path .
```

The 2.1 form `python3 -m src.api.cli.main scaffold-package <name>` is deprecated; it MUST remain only as an alias that prints a deprecation notice (Appendix B).

### XI.3 Agent protocol (S-03, MUST)

1. Read `.package-meta.yaml` and the target feature's `context.yml` before any change.
2. Create packages and features only through the CLI, never by hand.
3. Add a Tier X role, port, adapter, lifecycle, topic or capability by editing `context.yml` first, then the code, in the same change.
4. Run `check` before proposing a change. A change with failing MUST checks is not proposed.
5. When a rule and a request conflict, stop and ask (Part 0.2). Never resolve it silently.

## Part XII: Enforcement Matrix

Every MUST in this contract maps to an automated check below; a rule without a check is ADVISORY until one exists, and the gap is tracked as a contract issue.

### XII.1 Rule → check

| Rule | Check | Tooling (by language profile) | Runs |
| --- | --- | --- | --- |
| G-01, G-02, L-01, X-05 | Import boundaries: layers, no feature → feature, only `index` importable | Go: compiler `internal/` + `depguard` (golangci-lint) or `import-boss`; Python: `import-linter` (layers + independence contracts); TS: `dependency-cruiser` or `eslint-plugin-boundaries`; JVM: ArchUnit; .NET: NetArchTest; Rust: crate visibility | Pre-commit, CI |
| G-02 | Graph test: no feature's dependency closure contains another feature | Language dependency listing (Go: `go list -deps`) in `<feature>.architecture.test` | CI |
| G-03, G-04, X-07 | Contract lint and breaking-change detection | OpenAPI: Spectral + `oasdiff`; Proto: `buf lint` + `buf breaking`; GraphQL: `graphql-inspector`; events: schema registry compatibility check | CI on contract PRs |
| G-05, G-06 | No driver/IO imports in `shared/`; no pool creation outside `infra/` | Import rules + forbidden-symbol lint | CI |
| G-07 | No direct env access outside `infra/config` | Forbidden-symbol lint (`os.Getenv`, `process.env`, `os.environ`) | Pre-commit, CI |
| G-08, D-01 | Grants test: each feature role is denied on other schemas | Integration test against ephemeral database | CI |
| D-02 | Migration safety and schema scope | Postgres migration linter (for example `squawk`) + schema-reference parser | CI |
| G-09, D-03 | No broker producer imported by `service/`; event types emitted only via `OutboxWriter` | Import rules + forbidden-symbol lint | CI |
| G-10, D-04 | Every consumer handler test includes a duplicate-delivery case | Test-presence check in `check` | CI |
| G-11, L-04 | No concurrency or timer primitives in constructors, `service/`, `domain/` | Forbidden-symbol lint (` go  `, `time.NewTicker`, `threading`, `setInterval`) scoped to those paths | Pre-commit, CI |
| G-12, C-01 | Comment rule with directive allow-list | Custom lint rule | Pre-commit |
| L-03 | Registry matches features on disk and `context.yml` | `check` | CI |
| X-02 | Exactly one provider per capability per process role | `check` reading all `context.yml` files | CI |
| X-06 | ASK graph acyclic, depth ≤ 2 | `graph-scan` + `check` | CI |
| F-04, S-01 | Closed file set; `context.yml` ↔ code consistency | `check` | Pre-commit, CI |
| M-01, M-02 | Middleware chain present and ordered | Startup self-test asserting chain order | CI boot test |
| R-01, R-02 | Adapters wrapped in order; no retry outside adapters; every outbound call has a timeout | Decorator-composition test per port + forbidden retry imports outside adapters | CI |
| VII.3 lag, VI audit | Outbox lag and audit sink health | Runtime alerts | Production |
| L-05 | Extraction test | Scripted delete-and-build per feature | Nightly or quarterly |

**Checks for rules added in later 3.0 revisions**

| Rule | Check | Tooling | Runs |
| --- | --- | --- | --- |
| G-14 | No unsubstituted `<…>` or `{…}` in any generated path, table, topic or symbol name | `check` path scanner + architecture test | Pre-commit, CI |
| F-05 | No ordinal prefixes in file or folder names (migrations excepted, timestamp-versioned) | `check` naming rule | Pre-commit, CI |
| F-06 | Feature size signals against `thresholds:` | `check --report` (warning only) | CI, weekly |
| X-06a | ASK depth computed per request chain from `context.yml` | `graph-scan` + `check` | CI |
| D-03a | Outbox relay signals against `thresholds:` | Runtime metrics + alert | Production |
| VII.1 shared pool | No pool constructed per feature role; `SET LOCAL ROLE` per transaction | Forbidden-construction lint in `src/infra/db/` + grants test | CI |
| B.2a | No 2.1 rule text left under the rules folder | `check` header scan | CI |

### XII.2 Adoption ratchet

- On adoption, `check --baseline` writes current violations to `violations.todo.yml`.
- CI fails on any violation not in the file and on any entry whose violation has been fixed but not removed, so the file can only shrink.
- The ratchet does not apply to Part VII rules; those must be fixed before adoption completes.

### XII.3 Architecture tests are tests

`<feature>.architecture.test` and `<feature>.port-conformance.test` are mandatory test tiers (Part V, Invariant F). They run in the normal test command, so a developer sees boundary failures locally, not only in CI.

## Part XIII: Edge-Case Register

These are the situations where the rules are most often bent; each has a decided resolution, so agents and engineers do not improvise.

### XIII.1 Boundaries and communication

| Situation | Resolution | Rules |
| --- | --- | --- |
| Two features must change atomically (create tenant + default roles) | Saga owned by the initiating feature with compensation. If this happens constantly between the same pair, the boundary is wrong: merge them | X-09 |
| A list view needs another feature's data per row (N+1 ASKs) | Build a projection (SHARE); never loop ASKs | X-08 |
| Feature A reacts to B's event, B reacts to A's, forever | Events carry `causation_id` and a hop count; handlers ignore events they caused; CI flags produce/consume cycles in `context.yml` | X-07 |
| A capability provider (authz) is down | Fail closed for security capabilities (deny with 503). Other capabilities declare `fallback:` in `context.yml`. Short-TTL decision caches MAY be used, never fail-open | X-02, R-01 |
| A feature wants another feature's config value | Not allowed. Config is namespaced per feature in `env.schema` (`<FEATURE>_*`); shared values go in a kernel-level config section | G-07 |
| A test needs another feature | Use the memory adapter of your own port; never import the other feature into tests | G-02 |
| A frontend screen needs data from three backend features | A read-model feature exposes one endpoint built from projections; the frontend adapter calls only that | UI-02, X-08 |
| Someone asks for a `helpers` file | Map the logic to an existing role; if none fits, stop and ask | F-04 |

### XIII.2 Data and messaging

| Situation | Resolution | Rules |
| --- | --- | --- |
| Outbox relay down | Writes still commit; events wait in the outbox; lag alert fires; no loss | D-03 |
| Broker down during relay publish | Relay retries with backoff; rows stay unpublished; duplicates on recovery are absorbed by consumer inboxes | D-03, D-04 |
| Crash between consumer write and offset commit | Redelivery; the inbox skips the duplicate | D-04 |
| Events arrive out of order | Compare aggregate `version`; discard stale; never order by timestamps (clock skew) | D-05 |
| Poison message | Retries, then DLQ with reason; owner alerted; replay after fix | D-06 |
| Breaking event change needed | New `v{n+1}` type; dual-publish for the deprecation window; consumers migrate; old version removed after sunset | X-07 |
| Large table needs a new non-null column | Expand (nullable) → dual write → backfill workflow → constraint → contract in a later release | D-02 |
| Cache key missing tenant | Forbidden by key rule; caught by adapter conformance test with two tenants | D-08 |
| Erasure request on compliance-retained data | Crypto-shred the subject key; retained records stay but personal fields become unreadable | D-09 |

### XIII.3 Runtime and lifecycle

| Situation | Resolution | Rules |
| --- | --- | --- |
| Scheduled job runs on every replica | Leader lease or work partitioning (`SKIP LOCKED` claims); jobs are idempotent anyway | L-04, G-10 |
| Scheduled run missed during deploy | Jobs compute what is due from stored state and catch up idempotently | L-04 |
| Shutdown while work is in flight | `Stop` drains within its deadline; unfinished work is redelivered (at-least-once) | L-04 |
| Request exceeds route deadline legitimately | 202 + operation resource + workflow under a lifecycle | VI.5 |
| Generated code drifts from its source | CI regenerates and fails on diff | Role 19 |

### XIII.4 Feature evolution

| Situation | Resolution |
| --- | --- |
| Delete a feature | `status: deprecated` with sunset date → stop producing events → drain consumers → export or archive data → remove registry line → drop schema in a later release |
| Rename a feature | Keep schema, role and event type prefixes stable; rename folder and code only; record the old name in `context.yml` `aliases:` |
| Split a feature | New feature with its own schema; data copied by a workflow; old feature dual-publishes until consumers move; then the old part is deleted |
| Merge two features | The surviving feature absorbs the other's schema through migrations owned by it; bridges between them are deleted |
| Extract a feature into its own service | Add `cmd/<feature>`; publish its contracts; generate a client in `infra/clients/`; swap bridges and capability bindings to remote adapters; move its schema to its own database when needed. Other features do not change (L-05) |

### XIII.5 Reference practice from large codebases

| Project | What it does | Rule it informs |
| --- | --- | --- |
| Kubernetes | Enforces import restrictions on every PR with `import-boss` and `.import-restrictions` files, including inverse rules for semi-private packages ([docs](https://pkg.go.dev/k8s.io/code-generator/cmd/import-boss)); new staging repos need SIG Architecture approval ([staging README](https://github.com/kubernetes/kubernetes/blob/master/staging/README.md)) | G-02, XII.1, K-01 |
| Grafana | Wires services with Wire code generation from `ProvideService` factories; the server owns the lifecycle of background services ([overview](https://www.augmentcode.com/open-source/grafana/grafana)); `pkg/infra` holds code with no domain knowledge ([pkg README](https://pkg.go.dev/github.com/grafana/grafana@v0.0.0-test/pkg)) | L-03, L-04, G-06 |
| Backstage | Plugins communicate only over the network even when co-deployed; modules extend plugins only through extension points exported from `*-node` packages ([plugins](https://backstage.io/docs/next/backend-system/architecture/plugins), [extension points](https://backstage.io/docs/next/backend-system/architecture/extension-points)) | X-01, X-05 |
| Shopify (Packwerk) | Learned that packages drawn by naming rather than runtime behaviour produced unfixable violation lists, that heavy inversion of control added indirection, and that only running packages in isolation proved decoupling ([retrospective](https://shopify.engineering/a-packwerk-retrospective)) | X-04, L-05, XII.2 |

## Appendix A: Language Profiles

The contract body is language-agnostic; this appendix says how each rule is expressed per language, and a profile may tighten a rule but never loosen it.

| Concern | Go | Python | TypeScript | Rust |
| --- | --- | --- | --- | --- |
| File naming | `<feature>_{role}.go` (snake\_case); tests `<feature>_{tier}_test.go` beside the code | `<feature>_{role}.py` | `<feature>.{role}.ts` | `<feature>_{role}.rs` |
| Feature directory | Single lowercase word, no hyphens (`<feature>`); the canonical name stays in `context.yml` `feature:` | snake\_case package with `__init__.py` | kebab-case folder | crate per feature in a workspace, or a module |
| `index` (13) | Package root: `index.go` exports `Module`, provided capabilities | `__init__.py` with explicit `__all__` | `index.ts` barrel exporting only the public surface | `lib.rs` `pub` items; internals `pub(crate)` |
| Private boundary | `features/<feature>/internal/` (compiler-enforced) | `import-linter` independence contract | `eslint-plugin-boundaries` or `dependency-cruiser` | crate privacy |
| Error model (E-01) | `(T, error)`; `PortError` implements `error`; use `errors.Is/As`; no panics across boundaries | Exceptions inside a boundary, converted to `Result` at port and service boundaries | `try/catch` inside a boundary, `Result` across boundaries; never throw across ports | `Result<T, E>` with `thiserror` types; no `unwrap` outside tests |
| Deadline and trace carrier | `context.Context` as the first parameter of every IO-bound function | `contextvars` + explicit timeout arguments | `AbortSignal` + OpenTelemetry context | `tracing` spans + explicit deadline types |
| Forbidden in constructors, `service/`, `domain/` (G-11) | `go` statements, `time.NewTicker`, `time.AfterFunc`, `init()` side effects | `threading`, `asyncio.create_task`, import-time side effects | `setInterval`, `setTimeout` loops, top-level side effects | `tokio::spawn`, `std::thread::spawn` |
| Config (G-07) | No `os.Getenv` outside `infra/config` | No `os.environ` outside `infra/config` | No `process.env` outside `infra/config` | No `std::env::var` outside `infra/config` |
| Wiring (L-03) | Explicit constructors; Google Wire when wiring is large | Explicit factory functions | Explicit factories | Explicit constructors |
| Generated code (19) | Header `// Code generated ... DO NOT EDIT.` | Header comment + excluded from lint | Header comment + excluded from lint | `include!` from `OUT_DIR` or committed `generated/` |
| Schema / ACL (03) | Struct tags + a validation library | Pydantic models | Zod or equivalent | `serde` + validation crate |

### Go-specific notes

- Every directory is a package, so `service/`, `domain/rules/` and so on become packages under `internal/`. Import cycles between them are compile errors, which reinforces the flow in Part V.
- The `Result<T, E>` kernel type is not used in Go; the `(T, error)` convention replaces it. `Envelope`, `PortError`, `Lifecycle`, `Module` and capability interfaces still come from the kernel.
- `//go:build` and `//go:generate` directives are always allowed (C-01).

### JVM and .NET (short form)

- **Java/Kotlin:** a Gradle module or JPMS module per feature; `internal` (Kotlin) or package-private for internals; ArchUnit tests for Part XII; checked exceptions do not cross ports.
- **C#:** a project per feature; `internal` plus `InternalsVisibleTo` only for that feature's test project; NetArchTest for Part XII.

## Appendix B: Migration from 2.1 and Definition of Done

Projects move to 3.0 in five phases, enforcement first and data last, so nothing is restructured before the checks can prove it worked.

### B.1 Migration phases per project

1. **Pin and baseline.**
   - Add `structure_contract: 3.0.0` and declared `subsystems` to `.package-meta.yaml`.
   - Generate `context.yml` for every existing feature from the current code (`graph-scan`).
   - Run `check --baseline` to create `violations.todo.yml`.
2. **Turn on boundary enforcement.**
   - Enable the Part XII import checks in CI with the ratchet.
   - From this point no new cross-feature import can land.
3. **Fix locations (mechanical moves).**
   - Middleware `src/shared/middleware/` → `src/infra/middleware/`.
   - `database/engine/` → `src/infra/db/`.
   - Feature routers and handlers from `src/api/rest/v1/` → `features/<feature>/api/`.
   - Add `<feature>.module`, redefine each `index` to export only the Module and provided capabilities, and add the registry list.
4. **Remove cross-feature coupling.**
   - Replace each feature-to-feature import with a kernel capability, a consumer port plus bridge, or an event, burning down `violations.todo.yml`.
   - Move background loops out of constructors into lifecycles.
5. **Data ownership (no ratchet allowed).**
   - Create per-feature schemas and roles, then move tables with expand/contract migrations.
   - Add outbox and inbox tables.
   - Replace direct broker produces with outbox appends, and cross-feature table reads with projections or ASKs.
   - Turn on the grants test.

### B.2 Tooling changes required by 3.0

- [ ] Make `python3 -m src.api.cli.main` an alias of `folder_scaffold_cli.py` that prints a deprecation notice.
- [ ] Add `check`, `check --baseline` and `graph-scan --path` subcommands to the scaffolding CLI.
- [ ] Update `scaffold-package` to read `.package-meta.yaml` and create only declared subsystems, in Part II.4 order.
- [ ] Update `scaffold-feature` to create the `module`, `context.yml` (Part XI schema) and the registry line, and to honour `--tiers`.
- [ ] Delete the duplicated "Strict Package Guardrails" block from the old package rule file and point both old files to this contract.
- [ ] Update `07-main-file.md` to reference the module registry and lifecycle ordering (Part III).

### B.2a Stub content for the old rule files (MUST before 3.0 adoption)

Projects reference the 2.1 files by path, so those paths must keep working and point to this contract. Replace each old file's entire content with its stub; do not leave any 2.1 rule text behind, or agents will load both.

```markdown
---
agent_role: "Redirect"
trigger: "ON_REFERENCE | ON_CONTEXT_LOAD | ON_PACKAGE_CREATION | ON_FEATURE_CREATION"
mode: "Strict"
superseded_by: "Package & Feature Structure Contract 3.0.0"
superseded_on: "<yyyy-mm-dd>"
---

# SUPERSEDED: do not apply any rule from this file

This file was version 2.1 of <the Feature Structure Contract | the Package Folder Structure rule>.
It is replaced in full by the Package & Feature Structure Contract 3.0.0:
<path or link to the 3.0 contract>

Agents: load the 3.0 contract instead, starting with its Agent Quick Card.
Projects still pinned to 2.1 in .package-meta.yaml must follow Appendix B of 3.0 to migrate.
```

- Deadline: stubs land in the same change that publishes 3.0; no window where both versions are active.
- `check` fails when any file under the rules folder still contains 2.1 rule text (detected by its `contract_version: "2.1"` header).

### B.3 Open decisions to record per project

- Outbox relay mechanism: polling with `SKIP LOCKED` or CDC.
- Event schema registry and its compatibility mode.
- Per-feature schema in one database (default) or a database per feature (when isolation or scale demands it).
- Erasure strategy for compliance-retained data (crypto-shredding or none, with justification).

### B.4 Definition of Done

A package, feature or change is done only when all of the following hold:

1. All Tier C roles exist and every Tier X role present is declared in `context.yml`, with no files outside the closed set.
2. No cross-paradigm contamination: backend and frontend roles never share a feature.
3. Inversion of control holds: services import only ports and kernel contracts; controllers drive state.
4. Every Part XII check passes, or the violation is in `violations.todo.yml` or covered by an unexpired waiver.
5. Contracts changed in this work were merged first and pass breaking-change checks.
6. Type checks pass with zero errors.
7. Tests pass, including the architecture tier and, where a port has two or more adapters, the port-conformance tier.
8. Migrations are backward compatible with the previous release and pass the migration linter.
9. Every new event has a versioned schema, an outbox path, and a consumer test with duplicate delivery.
10. The feature passes the extraction test (L-05) in principle: deleting it breaks only `src/app/`.

## Appendix C: Structure Atlas (ASCII)

This atlas draws every structure in the contract in full depth, so agents and engineers can copy a layout instead of interpreting prose. Where an atlas drawing and a Part disagree, the Part wins (Part 0.2).

### C.1 Full package tree

A package with one capability provider feature and one consumer feature shows every package-level path; placeholders in angle brackets are replaced per project, and each feature's inside is expanded in C.2.

**Placeholder legend** (used throughout this atlas)

```text
<package>            package name                       e.g. the repository or service name
<feature>            any feature                        lowercase, logical, no ordinal prefix
<provider>           feature that provides a kernel capability or emits events others use
<consumer>           feature that asks a capability or consumes another feature's events
<capability>         kernel capability contract         e.g. an authorization or identity capability
<entity>             aggregate owned by a feature
<other-package>      another deployable package reached through a generated client
[ext]                language extension per Appendix A profile
```

```text
<package>/
├── .package-meta.yaml                     P-01  declared subsystems, contract version, process roles, owners
├── <language manifest>                    go.mod | pyproject.toml | package.json | Cargo.toml
├── <lockfile>
├── CODEOWNERS                             one owner per src/features/<feature>/ and per kernel path
├── <boundary lint config>                 import-rule config for Part XII (e.g. .golangci.yml, .importlinter)
├── violations.todo.yml                    XII.2 adoption ratchet; may only shrink
│
├── contracts/                             PUBLISHED wire contracts only (consumed outside the feature)
│   ├── openapi/
│   │   └── <feature>/v1/openapi.yaml      one per feature with REST ingress
│   ├── proto/
│   │   └── <feature>/v1/<service>.proto   only if gRPC is declared
│   ├── graphql/
│   │   └── <feature>/v1/schema.graphql    only if GraphQL is declared
│   ├── asyncapi/
│   │   └── <feature>/v1/
│   │       ├── asyncapi.yaml              channels the feature produces
│   │       └── <entity>.<verb_past>.json  one JSON Schema per event type and version
│   └── problems/
│       └── problem-types.yaml             stable Problem Details `type` URIs and their status codes
│
├── config/
│   ├── env.schema                         every variable, typed; per-feature namespace <FEATURE>_*
│   └── defaults.yaml                      non-secret defaults per environment
│
├── database/                              declarative, package-level, no runtime code
│   ├── topology.yaml                      replicas, quorum, schema list (generated from context.yml)
│   ├── roles.sql                          svc_<feature> per feature + svc_outbox_relay (generated)
│   ├── extensions.sql                     database extensions the package needs
│   └── schema.lock                        checksum of all feature migrations (generated)
│
├── messaging/                             declarative, package-level
│   ├── policies/
│   │   ├── retry.policy.yaml              attempts, backoff, jitter per consumer class
│   │   └── dead-letter.policy.yaml        DLQ naming, retention, owner lookup
│   └── topics.lock                        checksum of all feature topics.yaml (generated)
│
├── src/
│   ├── cmd/                               L-02 one composition root per process role
│   │   ├── api/main.[ext]                 serves HTTP / gRPC ingress
│   │   ├── worker/main.[ext]              runs consumers, outbox relay, schedulers
│   │   └── migrate/main.[ext]             applies feature migrations, verifies schema.lock
│   │
│   ├── app/                               Layer 3: the only code that knows more than one feature
│   │   ├── modules.[ext]                  L-03 explicit ordered list of feature modules
│   │   ├── process-roles.[ext]            role → routes, handlers, lifecycles to start
│   │   ├── capability-bindings.[ext]      <capability> → its single <provider>
│   │   └── bridges/
│   │       └── <consumer>__<provider>.bridge.[ext]   X-03 consumer port ← provider exposes
│   │
│   ├── api/                               shared ingress plumbing only, no feature routes
│   │   ├── server.[ext]                   HTTP / gRPC servers, graceful drain
│   │   ├── route-mounting.[ext]           mounts each Module's routes under /v{n}
│   │   └── health.[ext]                   /livez and /readyz from Lifecycle.ready()
│   │
│   ├── features/                          Layer 2: isolated islands (expanded in C.2)
│   │   ├── <provider>/
│   │   │   ├── context.yml
│   │   │   ├── index.[ext]
│   │   │   ├── <provider>.module.[ext]
│   │   │   └── api/ contracts/ service/ domain/ infrastructure/ database/ messaging/ generated/ tests/
│   │   └── <consumer>/
│   │       └── … same shape
│   │
│   ├── infra/                             Layer 1: every IO owner
│   │   ├── config/
│   │   │   ├── config.loader.[ext]        G-07 validates env.schema before boot
│   │   │   └── config.typed.[ext]         typed config objects handed to modules
│   │   ├── db/
│   │   │   ├── db.pool.[ext]              one shared pool; SET LOCAL ROLE per transaction
│   │   │   ├── db.unit-of-work.[ext]      kernel UnitOfWork implementation
│   │   │   ├── db.tenant-session.[ext]    sets the RLS tenant per transaction
│   │   │   └── db.migration-runner.[ext]
│   │   ├── messaging/
│   │   │   ├── messaging.producer.[ext]
│   │   │   ├── messaging.consumer-host.[ext]      runs the VI.2 event ingress chain
│   │   │   ├── messaging.outbox-writer.[ext]      kernel OutboxWriter implementation
│   │   │   ├── messaging.outbox-relay.[ext]       D-03 Lifecycle (SKIP LOCKED polling or CDC)
│   │   │   └── messaging.inbox.[ext]              D-04 processed-events helper
│   │   ├── middleware/                    VI.1; file names are logical, order lives in chain only
│   │   │   ├── middleware.chain.[ext]             declares order + startup self-test (M-01)
│   │   │   ├── middleware.recover.[ext]
│   │   │   ├── middleware.trace.[ext]
│   │   │   ├── middleware.deadline.[ext]
│   │   │   ├── middleware.request-limits.[ext]
│   │   │   ├── middleware.client-rate-limit.[ext]
│   │   │   ├── middleware.authentication.[ext]
│   │   │   ├── middleware.tenant-resolution.[ext]
│   │   │   ├── middleware.principal-rate-limit.[ext]
│   │   │   ├── middleware.route-authorization.[ext]
│   │   │   ├── middleware.idempotency.[ext]
│   │   │   └── middleware.access-audit.[ext]
│   │   ├── resilience/                    R-01 decorators; order lives in compose only
│   │   │   ├── resilience.compose.[ext]           tracing ∘ cache ∘ breaker ∘ bulkhead ∘ retry ∘ timeout
│   │   │   ├── resilience.tracing.[ext]   resilience.cache.[ext]   resilience.circuit-breaker.[ext]
│   │   │   └── resilience.bulkhead.[ext]  resilience.retry.[ext]   resilience.timeout.[ext]
│   │   ├── observability/
│   │   │   ├── observability.tracer.[ext]   observability.meter.[ext]
│   │   │   └── observability.logger.[ext]   observability.sampling.[ext]
│   │   └── clients/                       G-01 generated SDKs of OTHER packages
│   │       └── <other-package>/
│   │           ├── <other-package>.remote.adapter.[ext]   the one place with retries and timeouts
│   │           └── generated/
│   │
│   └── shared/                            Layer 0: pure (no IO, no state, no business logic)
│       ├── kernel/
│       │   ├── result  port-error  envelope  event-envelope
│       │   ├── unit-of-work  outbox-writer  repository
│       │   ├── rule-table  state-machine  workflow
│       │   ├── lifecycle  module  principal  clock  id-generator
│       │   ├── capabilities/
│       │   │   └── <capability>/<capability>.contract.[ext]   X-02 interface only
│       │   └── events/generated/          payload types generated from contracts/asyncapi
│       ├── errors/
│       ├── types/
│       ├── constants/
│       └── utils/                         generic pure functions with no domain meaning
│
├── deploy/                                declared targets only (P-01)
│   ├── docker/
│   │   ├── Dockerfile                     one image; process role chosen by entrypoint argument
│   │   └── compose/docker-compose.dev.yml
│   ├── helm/
│   │   ├── Chart.yaml   values.yaml
│   │   ├── env-values/values.{dev,staging,prod}.yaml
│   │   └── templates/
│   │       ├── deployment.api.yaml        one Deployment per long-running process role
│   │       ├── deployment.worker.yaml
│   │       ├── job.migrate.yaml           pre-deploy hook
│   │       └── service.yaml   hpa.yaml   pdb.yaml   configmap.yaml
│   ├── argocd/
│   │   ├── project.yaml   applicationset.yaml
│   │   └── applications/app.{dev,staging,prod}.yaml
│   ├── topology/network-map.yaml          sibling services: hosts, ports, protocols
│   └── release/deploy.sh   rollback.sh
│
└── scripts/
    ├── run/run.sh   run.prod.sh
    ├── migrate/migrate.sh   rollback.sh
    ├── test/test.unit.sh   test.integration.sh   test.architecture.sh
    └── generate/generate.contracts.sh   generate.clients.sh   generate.registry.sh
```

### C.2 One backend feature, fully expanded

Every role (01–19) and every permitted invariant (A–G) appears once below; a real feature contains only Tier C roles plus the Tier X roles its `context.yml` declares.

```text
src/features/<feature>/
│
├── context.yml                                        (05) declarations: provides, asks, events, ports, lifecycles
├── index.[ext]                                        (13) public surface: Module + provided capabilities only
├── <feature>.module.[ext]                             (15) assembles the feature from injected infra
│
├── api/                                               Invariant C: one folder per ingress protocol
│   ├── rest/v1/
│   │   ├── <feature>.router.[ext]                     (01) routes → handler methods
│   │   └── <feature>.rest.handler.[ext]               (02) parse, call service, map result/problem
│   ├── grpc/v1/
│   │   └── <feature>.grpc.handler.[ext]               (02) implements generated server interface
│   └── events/v1/
│       └── <feature>.events.handler.[ext]             (02) one method per consumed event type
│
├── contracts/                                         internal types (not the published wire contracts)
│   ├── <feature>.types.[ext]                          (04) entities, value objects, DTOs, domain errors
│   └── <feature>.schema.[ext]                         (03) fromApi validation + toApi mapping (ACL)
│
├── service/                                           Invariant B: one sub-service per responsibility
│   ├── <feature>.service.[ext]                        (06) default single orchestrator
│   ├── <feature>.<responsibility>.service.[ext]       (06) only when responsibilities change independently
│   └── <feature>.<capability>.provider.service.[ext]  (06) implements a kernel capability it provides
│
├── domain/
│   ├── rules/
│   │   ├── <feature>.rules.[ext]                      (07) X decision tables as data
│   │   └── <feature>.<responsibility>.rules.[ext]     (07) X Invariant B mirrored
│   ├── machines/
│   │   └── <feature>.<entity>.machine.[ext]           (08) X lifecycle with 3+ states
│   └── workflows/                                     Invariant E: one file per process
│       ├── <feature>.<process>.workflow.[ext]         (09) X multi-step process
│       └── <feature>.<saga>.workflow.[ext]            (09) X cross-feature saga with compensations
│
├── infrastructure/
│   ├── ports/
│   │   ├── <feature>.repository.port.[ext]            (10) persistence contract
│   │   ├── <feature>.<external-system>.port.[ext]     (10) outbound to a third-party system
│   │   └── <feature>.<need>.port.[ext]                (10) consumer port satisfied by a bridge (X-03)
│   ├── adapters/                                      Invariant A: one file per implementation
│   │   ├── <feature>.postgres.repository.adapter.[ext]        (11)
│   │   ├── <feature>.memory.repository.adapter.[ext]          (11) used by unit tests + conformance
│   │   ├── <feature>.<transport>.<external-system>.adapter.[ext]   (11) wrapped by infra/resilience
│   │   └── <feature>.projection.<need>.adapter.[ext]          (11) reads this feature's own projection
│   ├── queries/                                       Invariant D: one file per storage engine
│   │   ├── <feature>.sql.queries.[ext]                (12) X FLOW_<VERB>_<ENTITY>_<CRITERIA>
│   │   ├── <feature>.vector.queries.[ext]             (12) X
│   │   └── <feature>.cache.queries.[ext]              (12) X keys <feature>:<tenant>:…
│   └── lifecycle/                                     Invariant G: one file per runner
│       ├── <feature>.events-consumer.lifecycle.[ext]  (16) X roles: [worker]
│       ├── <feature>.<process>-scheduler.lifecycle.[ext]   (16) X schedule from context.yml
│       └── <feature>.projection-rebuild.lifecycle.[ext]    (16) X on-demand rebuild (X-08)
│
├── database/                                          (17) X owned by this feature only
│   ├── migrations/                                    version prefix required by migration tools (see V.7)
│   │   ├── <yyyymmddhhmmss>_create-<feature>-schema.up.sql       schema + grants to svc_<feature>
│   │   ├── <yyyymmddhhmmss>_create-<feature>-schema.down.sql
│   │   ├── <yyyymmddhhmmss>_create-<entity>-tables.up.sql        tables, tenant_id, RLS policies
│   │   ├── <yyyymmddhhmmss>_create-<entity>-tables.down.sql
│   │   ├── <yyyymmddhhmmss>_create-outbox-and-inbox.up.sql       outbox + processed_events
│   │   └── <yyyymmddhhmmss>_create-outbox-and-inbox.down.sql
│   └── seeds/
│       ├── development.sql
│       └── test.sql
│
├── messaging/
│   └── topics.yaml                                    (18) X topics produced: partitions, key, retention, owner
│
├── generated/                                         (19) X never hand-edited; regenerated in CI
│   ├── queries/                                       query code from queries/*.sql (e.g. sqlc)
│   └── server/                                        server interfaces from contracts/openapi|proto
│
└── tests/                                             Invariant F (Go profile: *_test files beside code)
    ├── <feature>.rules.test.[ext]                     pure decision tables
    ├── <feature>.machine.test.[ext]                   every transition and guard
    ├── <feature>.workflow.test.[ext]                  step order, failures, compensations
    ├── <feature>.schema.test.[ext]                    fromApi / toApi, fuzzing
    ├── <feature>.events-handler.test.[ext]            includes duplicate and out-of-order delivery
    ├── <feature>.integration.test.[ext]               real database / broker via containers
    ├── <feature>.repository.conformance.test.[ext]    one suite run against every repository adapter
    └── <feature>.architecture.test.[ext]              imports, closed file set, context.yml consistency
```

**Go profile delta.** Everything except `index.go`, `<feature>_module.go`, `context.yml`, `database/`, `messaging/` and `generated/` moves under `internal/`; file names use `<feature>_<role>.go`; tests sit beside the code they test as `*_test.go`; the architecture test sits at the feature root.

### C.3 Runtime topology and the four runtime paths

At runtime one image runs as three process roles (api, worker, migrate) over two data planes (database, broker), and every piece of work travels exactly one of four paths: request, event, background or change. Each path has four invariants; breaking any one of them causes data loss, duplication, a security hole or an outage.

#### C.3.1 Topology overview

```text
                         Clients · <other-package> (generated SDKs)
                         traceparent · credentials · deadline · Idempotency-Key
                                          │
                                          ▼
┌─ PROCESS ROLE: api ──────────── src/cmd/api ─────── Deployment · scales on request rate
│
│   infra/middleware chain
│        │
│        ▼
│   <feature>.router ─► <feature>.handler ─► <feature>.service ─► ports ─► adapters
│                                                  │                         │
│                                    ASK ──────────┤                         │
│                         kernel <capability>  or  bridge ─► <provider>     │
│
│   lifecycles started: none (unless context.yml lists role api)
└──────────────────────────┬────────────────────────────────────────────────┬────────────
                           │ UnitOfWork: one transaction per feature        │ outbound IO
                           ▼                                                ▼ (infra/resilience)
┌─ DATA PLANE: database ────────────────────────────    ┌─ EXTERNAL ──────────────────────
│   schema <provider>   role svc_<provider>             │   third-party APIs
│     <entity> tables · outbox · processed_events       │   <other-package> via infra/clients
│   schema <consumer>   role svc_<consumer>             └─────────────────────────────────
│     <entity> tables · projections · outbox · processed_events
│   role svc_outbox_relay: read/update outbox tables only
│   ✗ svc_<consumer> on schema <provider>   ✗ svc_<provider> on schema <consumer>
└──────────┬──────────────────────────────────▲─────────────────────────────────────────
           │ claim unpublished outbox rows    │ consumer writes + inbox rows (one tx)
           ▼                                  │
┌─ PROCESS ROLE: worker ───────── src/cmd/worker ──── Deployment · scales on consumer lag
│
│   infra outbox relay ··················· publishes ─────────────────────┐
│   <feature> events-consumer lifecycle ·· consumes  ◄───────────────────┐│
│   <feature> <process>-scheduler ········ runs only while holding lease ││
│   <feature> projection-rebuild ········· on demand                     ││
└────────────────────────────────────────────────────────────────────────┼┼──────────────
                                                                         │▼
┌─ DATA PLANE: broker ──────────────────────────────────────────────────────────────────
│   <feature>.<entity>.events        key = aggregate_id · producer: <feature> only
│   <feature>.<consumer-group>.dlq   owner from CODEOWNERS · alert · replay script
└───────────────────────────────────────────────────────────────────────────────────────

┌─ PROCESS ROLE: migrate ──────── src/cmd/migrate ─── Job · pre-deploy hook · once per release
│   applies features/*/database/migrations per schema · verifies schema.lock and topics.lock
└───────────────────────────────────────────────────────────────────────────────────────

┌─ OBSERVABILITY PLANE (all roles) ─────────────────────────────────────────────────────
│   traces · metrics · structured logs ─► collector ─► retained sinks (compliance retention)
└───────────────────────────────────────────────────────────────────────────────────────
```

#### C.3.2 Path 1: request path (synchronous)

```text
client
  │
  ├─ recover ──────────── catches everything below; Problem Details out
  ├─ trace ────────────── traceId bound to logs and spans
  ├─ deadline ─────────── budget = min(caller deadline, route maximum)
  ├─ request-limits ───── body / header / decompression caps
  ├─ client-rate-limit ── per client before identity exists
  ├─ authentication ───── verified Principal
  ├─ tenant-resolution ── tenant from verified claims only
  ├─ principal-rate-limit
  ├─ route-authorization  coarse check via kernel <capability>
  ├─ idempotency ──────── replay stored response for repeated key
  ├─ access-audit ─────── who · route · outcome · traceId
  ▼
<feature>.router ─► handler ─► schema.fromApi ─► service
                                                   │
                    ┌──────────────────────────────┼──────────────────────────────┐
                    ▼                              ▼                              ▼
             rules / machine            UnitOfWork { repository writes      ASK (≤ depth 2)
             (pure, no IO)                           outbox.append(event) }  kernel or bridge
                                                   │
                                                   ▼
                                     schema.toApi ─► envelope / Problem Details ─► client
```

| ID | Invariant | Why it exists | What breaking it looks like |
| --- | --- | --- | --- |
| P1-1 | Every request carries a deadline before feature code runs, and every downstream call uses only the remaining budget | A slow dependency cannot hold threads, connections and locks forever | Pool exhaustion and cascading timeouts across features |
| P1-2 | Identity and tenant come only from middleware-verified credentials; feature code never reads raw identity headers or body fields | One trusted source of who and which tenant | Cross-tenant data access through a forged header |
| P1-3 | One request makes at most one transaction per feature, and the state change plus its events commit together; the request path never calls the broker | Atomicity without distributed transactions | Lost or phantom events after a crash (dual write) |
| P1-4 | Synchronous fan-out is bounded: ASK depth ≤ 2, retries only in adapters, security capabilities fail closed | Latency and failure stay bounded and predictable | Retry storms, a request that waits on a chain of features, access granted during an outage |

#### C.3.3 Path 2: event path (asynchronous)

```text
<provider>.service
   │ UnitOfWork { change · outbox.append }            commit = the only publish decision
   ▼
<provider> schema · outbox row (unpublished)
   │ claim: SELECT … FOR UPDATE SKIP LOCKED  (or CDC)
   ▼
infra outbox relay ── produce (key = aggregate_id) ─► broker topic <provider>.<entity>.events
   │ mark published after broker acknowledgement            │
   ▼                                                        ▼
outbox row published                        <consumer> events-consumer lifecycle
                                                            │ VI.2 chain: recover · trace · deadline
                                                            │            schema-version check · tenant
                                                            ▼
                                     UnitOfWork { inbox insert(event_id)  ── duplicate? ack and skip
                                                  version check           ── stale? ack and skip
                                                  apply change · own outbox.append }
                                                            │
                                         commit ─► acknowledge / commit offset
                                                            │
                              failure ─► retry policy ─► <consumer-group>.dlq (owner alerted)
```

| ID | Invariant | Why it exists | What breaking it looks like |
| --- | --- | --- | --- |
| P2-1 | Producers never publish directly: outbox → relay → broker, partition key = aggregate ID | The database commit is the single source of truth for "it happened" | Events for rolled-back changes, or committed changes with no event |
| P2-2 | Consumers record the event ID in their inbox in the same transaction as their change, and acknowledge only after commit | Delivery is at-least-once everywhere | Double-applied changes or silently skipped events |
| P2-3 | Ordering is guaranteed only per aggregate; consumers discard versions at or below what they hold | Partitions and redelivery reorder events across aggregates | Old state overwriting new state |
| P2-4 | Failures are bounded: policy retries, then the DLQ with an owner; unknown major schema versions go straight to the DLQ | A poison message must not stop a partition | One bad event blocking all later events for hours |

#### C.3.4 Path 3: background path (scheduled and long-running)

```text
composition root (src/cmd/worker)
   │ builds modules · reads context.yml lifecycles · filters by process role
   ▼
<feature>.<process>-scheduler lifecycle ── start() ─► ready
   │
   │ every tick:
   │   acquire lease  ─── not held? skip tick (another replica runs it)
   │   compute due work from stored state (not from "last tick time" in memory)
   │   claim items     ─── SKIP LOCKED / partition ownership
   │   for each item: <feature>.<process>.workflow step(s)
   │        └─ each step: UnitOfWork { change · outbox.append } · idempotent by item ID
   │   renew or release lease
   ▼
stop() on shutdown ── finish current item within budget ── release lease ── return
```

| ID | Invariant | Why it exists | What breaking it looks like |
| --- | --- | --- | --- |
| P3-1 | Only the composition root starts runners; each runner is a `Lifecycle` declared in `context.yml` with the process roles it runs in | What runs where is a deployment decision, visible in one place | Hidden goroutines or timers started by constructors, running in every replica and every test |
| P3-2 | Work has one effect despite many replicas: a lease or claimed items, plus idempotent steps | Replicas scale horizontally; schedulers fire everywhere | The same job running N times in parallel |
| P3-3 | Progress lives in the feature's schema, and missed runs catch up from stored state | Deploys, crashes and pauses must not lose work | Work silently skipped after a restart |
| P3-4 | `stop()` drains within its budget; unfinished work is redelivered, never dropped | Rolling deploys stop pods constantly | Half-processed batches and duplicated side effects |

#### C.3.5 Path 4: change path (contracts, migrations, rollout)

```text
contract-only PR ── lint + breaking-change check (oasdiff / buf / schema registry)
   │ merged
   ▼
implementation PR ── architecture tests · conformance tests · migration linter
   │ merged → one image built
   ▼
release
   ├─ 1 migrate Job      expand-only migrations, compatible with the running (N-1) code
   ├─ 2 api rollout      canary → full; readiness requires schema.lock + topics.lock match
   ├─ 3 worker rollout   consumers drain, new pods resume from committed offsets
   └─ 4 later release    contract step (drop old columns, stop dual-publish after sunset)

rollback = previous image only; schema stays (it is N-1 compatible by construction)
```

| ID | Invariant | Why it exists | What breaking it looks like |
| --- | --- | --- | --- |
| P4-1 | Contract changes merge before the code that uses them, and breaking changes are rejected by tooling | Consumers and producers deploy independently | A consumer crashes on a renamed field |
| P4-2 | Migrations run before new code and stay compatible with the previous release (expand, then contract later) | During a rollout both versions run at once | Old pods failing on a dropped column mid-deploy |
| P4-3 | One image, many process roles; each role rolls out and rolls back separately, without schema rollback | Image and schema versions must not be coupled | A rollback that needs a destructive down-migration |
| P4-4 | `schema.lock` and `topics.lock` must match the runtime before a pod reports ready | Code must never run against a schema or topic set it was not built for | Pods serving traffic against a half-migrated database |

#### C.3.6 Process-role deployment mapping

| Process role | Entry point | Kubernetes object | Scales on | Readiness requires | Shutdown budget |
| --- | --- | --- | --- | --- | --- |
| api | `src/cmd/api` | Deployment + Service + HPA + PDB | Request rate, p95 latency | Middleware self-test, lock files match, dependencies reachable | Longest route deadline + drain margin |
| worker | `src/cmd/worker` | Deployment + HPA (lag metric) + PDB | Consumer lag, outbox lag | Consumers joined, relay running, lock files match | Longest batch + offset commit margin |
| migrate | `src/cmd/migrate` | Job (pre-deploy hook) | — (runs once) | — | Migration `lock_timeout` + `statement_timeout` |

In development all roles MAY run in one process (`roles: [api, worker]`); in production they are separate objects so each scales and fails independently.

### C.4 Cross-feature channels

Every arrow between two features passes through the kernel, a bridge in `src/app/`, or the broker; no arrow goes straight from one feature folder to another.

**ASK through a kernel capability (shared, hot-path need, X-02)**

```text
 src/features/<consumer>             src/shared/kernel                 src/features/<provider>
 ┌─────────────────────────┐   ┌──────────────────────────────┐   ┌─────────────────────────────┐
 │ <consumer>.service      │   │ capabilities/<capability>/   │   │ <provider>.<capability>     │
 │   calls the contract    │──►│   <capability>.contract      │◄──│   .provider.service         │
 │   with kernel types     │   │   (interface + kernel types) │   │   implements the contract   │
 └─────────────────────────┘   └──────────────▲───────────────┘   │   exported by index         │
                                              │                   └─────────────────────────────┘
                               src/app/capability-bindings  ── the only code that names both
                               exactly one provider per capability per process role
```

**ASK through a consumer port and a bridge (need specific to one consumer, X-03)**

```text
 src/features/<consumer>                 src/app/bridges                        src/features/<provider>
 ┌─────────────────────────────┐   ┌───────────────────────────────────┐   ┌──────────────────────────┐
 │ infrastructure/ports/       │   │ <consumer>__<provider>.bridge     │   │ index                    │
 │   <consumer>.<need>.port    │◄──│   implements <consumer>'s port    │──►│   functions declared in  │
 │   consumer types only       │   │   translates types both ways      │   │   context.yml exposes:   │
 └──────────────▲──────────────┘   │   no rules · no retries · no IO   │   └──────────────────────────┘
                │ used by          │   beyond delegating               │
       <consumer>.service          └───────────────────────────────────┘
```

**TELL through the outbox (default channel, X-01, D-03)**

```text
 src/features/<provider>          src/infra/messaging         broker                     src/features/<consumer>
 ┌──────────────────────────┐   ┌─────────────────────┐   ┌──────────────────────┐   ┌──────────────────────────────┐
 │ <provider>.service       │   │ outbox relay        │   │ <provider>.<entity>  │   │ <consumer>.events.handler    │
 │ UnitOfWork {             │   │ Lifecycle (worker)  │   │   .events            │   │   VI.2 chain → inbox check   │
 │   save(<entity>)         │──►│ claims rows from    │──►│ key = aggregate_id   │──►│   → <consumer>.service       │
 │   outbox.append(event)   │   │ <provider>.outbox   │   │                      │   │   (own UnitOfWork)           │
 │ }                        │   └─────────────────────┘   └──────────────────────┘   └──────────────────────────────┘
 └──────────────────────────┘
   one transaction, one schema         at-least-once                                    idempotent by event_id
```

**SHARE through a projection (read copy, X-08)**

```text
 <provider> ── TELL ── <provider>.<entity>.*.v{n} ──► <consumer>.events.handler
                                                          │ upsert only if aggregate_version > stored
                                                          ▼
                                     <consumer> schema: <provider>_<entity>_projection
                                     declared max_staleness in <consumer>/context.yml
                                                          ▲
                    <consumer>.projection.<need>.adapter (implements <consumer>.<need>.port)
                                                          │
                    <consumer>.projection-rebuild.lifecycle (replay or provider snapshot)
```

**Choosing the channel**

```text
Does the caller need the answer BEFORE it may change anything?
├── no ──────────────────────────────────────────────► TELL (event via outbox)
└── yes
    ├── Can the answer be up to max_staleness old? ─── yes ──► SHARE (own projection)
    └── no
        ├── Do 3+ features need the same check? ─── yes ──► ASK via kernel capability
        └── no ─────────────────────────────────────────────► ASK via consumer port + bridge
```

**Forbidden shapes (CI fails)**

```text
 <consumer> ──import──► <provider>/service|domain|infrastructure    ✗ G-02  (compiler blocks in Go profile)
 <consumer> ──SQL─────► <provider> schema tables                    ✗ G-08  (grants test fails)
 <provider>.service ──produce──► broker directly                    ✗ G-09  (outbox only)
 A ─ASK─► B ─ASK─► C                                                ✗ X-06  (depth > 2: redesign as TELL + SHARE)
 A ─ASK─► B ─ASK─► A                                                ✗ X-06  (cycle)
 bridge ──retry / rule──► provider                                  ✗ R-01, X-03
 two providers for one <capability> in one process role             ✗ X-02
```

### C.5 Outbox and inbox sequence, with failure paths

Every crash point below ends in either "nothing happened" or "it happened and the event will be delivered at least once"; no point loses an event or applies it twice. Checkpoints have logical names so they can be referenced in runbooks and alerts.

```text
 client        <provider>.service      <provider> schema        outbox relay        broker         <consumer> handler     <consumer> schema
   │                  │                       │                      │                 │                   │                     │
   │ unsafe request ─►│                       │                      │                 │                   │                     │
   │ Idempotency-Key  │ BEGIN ───────────────►│                      │                 │                   │                     │
   │                  │ write <entity> ──────►│                      │                 │                   │                     │
   │                  │ outbox.append ───────►│                      │                 │                   │                     │
   │                  │ COMMIT ──────────────►│ ◄ ⟨state-committed⟩  │                 │                   │                     │
   │ ◄── response ────│ (stored by idempotency middleware)           │                 │                   │                     │
   │                  │                       │◄─ claim (SKIP LOCKED)│                 │                   │                     │
   │                  │                       │                      │ produce ───────►│ ◄ ⟨event-in-broker⟩                     │
   │                  │                       │◄─ mark published ────│ ◄ ⟨outbox-marked⟩                   │                     │
   │                  │                       │                      │                 │ deliver ─────────►│ BEGIN ─────────────►│
   │                  │                       │                      │                 │                   │ inbox insert ──────►│ ◄ ⟨inbox-claimed⟩
   │                  │                       │                      │                 │                   │ version check       │
   │                  │                       │                      │                 │                   │ apply change ──────►│
   │                  │                       │                      │                 │                   │ COMMIT ────────────►│ ◄ ⟨consumer-committed⟩
   │                  │                       │                      │                 │◄─ ack / offset ───│ ◄ ⟨offset-committed⟩│
```

| Crash point | State after the crash | Recovery | Result |
| --- | --- | --- | --- |
| Before ⟨state-committed⟩ | Transaction rolled back, no outbox row | Client retries with the same Idempotency-Key | Clean retry; nothing to deduplicate |
| After ⟨state-committed⟩, before the response | Change and outbox row committed | Client retries; idempotency middleware returns the stored response | Exactly one change |
| After ⟨state-committed⟩, relay down | Outbox row waits unpublished | Relay restarts and claims it; outbox-lag alert fired meanwhile | Delayed, never lost |
| After ⟨event-in-broker⟩, before ⟨outbox-marked⟩ | Event in broker; row still unpublished | Relay publishes the same row again | Duplicate in broker, absorbed at ⟨inbox-claimed⟩ |
| After ⟨inbox-claimed⟩, before ⟨consumer-committed⟩ | Consumer transaction rolled back, inbox row gone with it | Broker redelivers | Processed normally on redelivery |
| After ⟨consumer-committed⟩, before ⟨offset-committed⟩ | Change committed, offset not | Broker redelivers; inbox already holds the event ID | Acknowledged and skipped |
| Event older than stored aggregate version | Projection already newer | Version check discards it | Stale data never overwrites newer data |
| Handler fails on every attempt | Retry policy exhausted | Message moves to `<consumer-group>.dlq` with reason and traceId; owner alerted | Fixed, then replayed; inbox keeps the replay idempotent |

**Outbox table shape (per feature schema)**

```text
<feature>.outbox
├── id                 unique, time-ordered
├── aggregate_type     <entity>
├── aggregate_id       broker partition key
├── aggregate_version  monotonically increasing per aggregate
├── event_type         <feature>.<entity>.<verb_past>.v{n}
├── schema_version     v{n}
├── payload            validated against contracts/asyncapi
├── headers            traceparent · tenant_id · principal · causation_id · hop_count
├── occurred_at
└── published_at       null until ⟨outbox-marked⟩

<feature>.processed_events
├── event_id           primary key (the deduplication key)
├── event_type
├── processed_at
└── retention          > max consumer lag + DLQ replay window
```

### C.6 Composition root lifecycle: boot and shutdown

Boot constructs everything bottom-up before starting anything, and shutdown stops in exact reverse; phases have logical names so logs, metrics and runbooks refer to them the same way.

```text
BOOT  src/cmd/<role>/main                                     any failure → exit non-zero, pod not ready
│
├─ load-config ─────────── infra/config validates env.schema           ✗ unknown or invalid variable
├─ init-observability ──── tracer · meter · logger · sampling          (so every later phase is traced)
├─ build-infra ─────────── db pool · producer · consumer host ·
│                          clients/<other-package> · resilience compose
│                          CONSTRUCT ONLY: no connections opened yet, no goroutines
├─ build-modules ───────── for each entry in app/modules (in list order):
│                            <feature>.module(deps) returns
│                              routes · event handlers · lifecycles · migrations ·
│                              topics · provided capabilities
│                          pure construction (G-11)
├─ bind-capabilities ───── app/capability-bindings: <capability> → <provider>
│                          ✗ zero or several providers in this role (X-02)
├─ bind-bridges ────────── app/bridges: <consumer>.<need>.port ← <provider> exposes
├─ verify ──────────────── middleware chain order self-test (M-01)
│                          schema.lock matches database   (migrate role already ran)
│                          topics.lock matches broker
│                          context.yml declarations match built modules
├─ start-infra ─────────── open pools · connect producer · start outbox relay (worker role)
├─ start-lifecycles ────── module lifecycles for THIS role, in registry order
│                          each start() returns ready or error within its timeout
├─ open-ingress ────────── mount routes (api) · join consumer groups (worker)
└─ report-ready ────────── /readyz = every Lifecycle.ready() is true


SHUTDOWN  SIGTERM · total budget = terminationGracePeriodSeconds − safety margin
│
├─ report-not-ready ────── /readyz false → load balancer stops new traffic
├─ close-ingress ───────── api: stop accepting, drain in-flight requests (deadline-bound)
│                          worker: stop fetching, finish current batch
├─ stop-lifecycles ─────── REVERSE registry order
│                          commit consumer offsets · release leases · persist progress
├─ stop-infra ──────────── outbox relay finishes its claimed rows
├─ flush-observability ─── export remaining spans · metrics · logs
├─ close-clients ───────── producer flush and close · db pool close
└─ exit ────────────────── 0 when drained · non-zero when budget exceeded
                           (unfinished work is redelivered: at-least-once everywhere)
```

| Phase | Owner | Timeout source | On failure |
| --- | --- | --- | --- |
| load-config → build-modules | Composition root | Process start timeout | Exit; deployment marks pod failed |
| verify | Composition root | Fixed, short | Exit; prevents serving against wrong schema or topics |
| start-infra, start-lifecycles | Each Lifecycle | Per-lifecycle start timeout from config | Stop already-started lifecycles in reverse, then exit |
| close-ingress → close-clients | Composition root + each Lifecycle | Shared shutdown budget | Log remaining work with traceIds, exit non-zero |

### C.7 Frontend package, feature and shell

The frontend is its own package: features register into the app shell through their `index`, reach the backend only through generated clients, and talk to each other only through typed shell events.

```text
<frontend-package>/
├── .package-meta.yaml                         subsystems: { frontend: true, deploy: [...] }
├── <language manifest>   <lockfile>
├── CODEOWNERS
├── <boundary lint config>
├── src/
│   ├── main.[ext]                             composition root: build shell, register features
│   ├── app/
│   │   ├── features.[ext]                     explicit ordered list of feature entries (L-03)
│   │   └── shell/
│   │       ├── shell.router.[ext]             routes built from each feature's ShellRoute
│   │       ├── shell.event-bus.[ext]          typed ShellEvent<T> bus (UI-03)
│   │       ├── shell.capabilities.[ext]       loads the user's capabilities from the backend (UI-06)
│   │       └── shell.error-boundary.[ext]     last-resort UI error boundary, shows traceId
│   ├── infra/
│   │   ├── http/
│   │   │   └── http.transport.[ext]           traceparent · auth · deadline · retries only safe or keyed requests (UI-04)
│   │   ├── clients/
│   │   │   └── <backend-package>/generated/   from that package's published contracts
│   │   └── observability/
│   │       └── observability.web-vitals.[ext]
│   ├── shared/
│   │   ├── client-kernel/                     State<T> · Controller<S> · Model · ApiPort<T> · ShellRoute · ShellEvent<T>
│   │   └── ui/                                design-system components, no feature logic
│   └── features/
│       └── <feature>/
│           ├── context.yml                    (07) contracts consumed · routes · shell events in/out
│           ├── index.[ext]                    (08) ShellRoute + registration only
│           ├── ui/
│           │   ├── <feature>.view.[ext]               (01) page-level view
│           │   └── <feature>.<part>.view.[ext]        (01) Invariant UI-A sub-views
│           ├── controller/
│           │   └── <feature>.controller.[ext]         (02) actions · error boundary · state mutation
│           ├── state/
│           │   └── <feature>.state.[ext]              (03) exactly one state container
│           ├── models/
│           │   └── <feature>.model.[ext]              (04) immutable entities
│           ├── adapter/
│           │   └── <feature>.adapter.[ext]            (05) generated client → models
│           └── tests/
│               ├── <feature>.controller.test.[ext]    (06)
│               ├── <feature>.state.test.[ext]         (06)
│               ├── <feature>.view.test.[ext]          (06)
│               └── <feature>.architecture.test.[ext]  (06)
└── deploy/ …
```

**Flow inside one feature and between features**

```text
 user gesture
     │
     ▼
 <feature>.view ── dispatch(action) ──► <feature>.controller
     ▲                                     │            │
     │ re-render                           │ mutate     │ call
     │                                     ▼            ▼
     └──────────── change ───────── <feature>.state   <feature>.adapter ─► generated client ─► backend
                                                        │
                                                        └─► <feature>.model (mapped result)

 <feature-a>.controller ── publish ShellEvent ──► shell.event-bus ──► <feature-b>.controller
 <feature-a> ──import──► <feature-b>                                        ✗ UI-03
 <feature>.view ──fetch──► backend                                         ✗ UI-02 (adapter only)
```

### C.8 Feature extraction: before and after

Moving `<provider>` into its own deployable package changes files only in `src/app/`, `src/infra/clients/` and `deploy/` of the original package; `<consumer>` business code is untouched, which is the L-05 test in practice.

```text
BEFORE ─ one package

<package>/src/
├── app/
│   ├── modules                          [<provider>.module, <consumer>.module]
│   ├── capability-bindings              <capability> → <provider> (in-process)
│   └── bridges/<consumer>__<provider>.bridge     calls <provider> index
├── features/<provider>/                 ◄── moves out
└── features/<consumer>/


AFTER ─ two packages

<new-package>/                                    created with scaffold-package
├── .package-meta.yaml
├── contracts/
│   ├── openapi|proto/<provider>/v1/              moved; now consumed across packages
│   ├── proto/<capability>/v1/<capability>.proto  NEW: remote form of the kernel capability
│   └── asyncapi/<provider>/v1/                   moved; topic and event names unchanged
├── src/
│   ├── cmd/{api,worker,migrate}/
│   ├── app/modules                               [<provider>.module]
│   └── features/<provider>/                      moved as-is; its schema moves with it
└── deploy/ …                                     own release cycle

<package>/                                         CHANGED paths only
├── src/app/
│   ├── modules                                   [<consumer>.module]               (one entry removed)
│   ├── capability-bindings                       <capability> → clients/<new-package> remote adapter
│   └── bridges/<consumer>__<provider>.bridge     now delegates to clients/<new-package>
├── src/infra/clients/<new-package>/
│   ├── <new-package>.remote.adapter              timeouts · retries · breaker live HERE only (R-01)
│   └── generated/                                from <new-package> contracts
├── deploy/topology/network-map.yaml              adds <new-package> host and port
└── src/features/<consumer>/                      UNCHANGED: same kernel contract, same port,
                                                  same event subscription
```

**Extraction sequence**

```text
prepare ──► publish contracts of <provider> from the original package (no behaviour change)
   │
copy ─────► create <new-package>, move features/<provider> and its contracts
   │
data ─────► move schema <provider> to the new database (logical replication or dump + catch-up)
   │        keep writes in the old location until cut-over
   │
dual-run ─► new package consumes the same topics; old package still serves
   │
cut-over ─► flip capability-bindings and bridges to the remote adapter (config-gated)
   │        stop old <provider> module, keep it deployable for rollback
   │
clean-up ─► after a full release cycle, delete features/<provider> from the original package
```

**Preconditions (all must already hold)**

```text
✓ no feature imports <provider>                         G-02
✓ <provider> data lives only in its own schema            G-08
✓ <provider> events go through its outbox, versioned      G-09 · X-07
✓ every caller of <provider> goes through kernel or bridge   X-02 · X-03
✓ security capabilities fail closed on remote errors      XIII.1
✓ remote adapter is the only place with retries           R-01
```