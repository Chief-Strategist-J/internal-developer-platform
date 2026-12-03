# Feature Implementation Guide: Foundations

Function structure, design patterns, and request flow for every file in a backend feature.

- **Scope:** how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
- **Relationship to other documents:** this guide implements the Feature Structure Contract (v2.1) and the Composable Parts Architecture. Where it depends on the proposed v2.2 amendments, it says so.
- **Language:** none assumed. Every structure here is a file structure or a function structure, not code.

---

## Guide map

1. **This guide: [Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **[Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **[Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **[Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **[Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **[Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **[Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **[Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.

---

## Contents

- [1. How to read this guide](#1-how-to-read-this-guide)
- [2. The path of a request](#2-the-path-of-a-request)
- [3. Anatomy of a feature file](#3-anatomy-of-a-feature-file)
- [4. Kernel foundations](#4-kernel-foundations)
   - [4.1 Observability](#41-observability)
   - [4.2 Errors and results](#42-errors-and-results)
   - [4.3 Context and deadlines](#43-context-and-deadlines)
- [5. Related guides](#5-related-guides)

---

## 1. How to read this guide

The guide is split into eight documents, listed in the [guide map](#guide-map). This document covers the foundations every other document builds on: how to read the notation, the path of a request, how every feature file is organized, and the shared kernel. The [Feature Files guide](README-2-feature-files.md) then walks through each feature file from the outermost layer (middleware) to the innermost (adapters), showing each file twice: its file structure (what it contains) and its function structure (what its functions call). The six pattern guides describe every design pattern the files rely on, each with a failure analysis.

Every structure block uses the same notation.

- `name(params) → Return` is a function and what it returns.
- Indented children are the functions it calls, listed in **execution order**.
- `(error path)` groups functions that run only when something fails.
- `(rejected path)` groups functions that run when work is refused before it starts.
- Tags describe the concern each function serves:
  - `[trace]` tracing
  - `[error]` error creation, classification, recording, or mapping
  - `[log]` structured logging
  - `[metric]` metrics
  - `[kernel]` provided by the shared kernel
  - `[cross]` a call into another file, layer, or feature
  - `[v2.2]` depends on the proposed v2.2 contract amendments

Placeholders stand for names that change from feature to feature.

- `<f>` and `<F>`: the feature name, lowercase and capitalized
- `<Entity>` and `<Entities>`: the feature's main entity, singular and plural
- `<Operation>` and `<operation>`: an operation name
- `<TRANSITION>`: a state machine transition
- `<Event>`: an event this feature emits
- `<ExternalEvent>`: an event this feature consumes from another domain
- `<Effect>`: an action scheduled to run after commit
- `<Dependency>` and `<Action>`: an external system and the operation called on it
- `<Process>`: a long-running, multi-step process
- `<otherF>`: another feature in the same system
- `<db>`, `<cache>`, `<store>`, `<engine>`: implementation names, as in Invariant A

Names that never change come from the kernel or the contract: `Result`, `UnitOfWork`, `RuleTable`, `StateMachine`, `RequestContext`, `ctx`, `span`, and the `FLOW_*` query constants.

---

## 2. The path of a request

Every request travels through the same layers, and each layer has exactly one job. A layer only calls the layer below it.

```mermaid
flowchart TD
    IN["Ingress<br/>HTTP, gRPC, event, CLI, another feature"] --> MW["Middleware<br/>trace, errors, context, auth, admission"]
    MW --> HD["Handler<br/>decode, validate, dispatch, encode"]
    HD --> SC["Schema<br/>raw input to typed input"]
    SC --> SV["Service<br/>idempotency, transaction, decisions, save, outbox"]
    SV --> DM["Rules, machine, workflow<br/>pure decisions"]
    SV --> PT["Ports<br/>abstract outbound contracts"]
    PT --> AD["Adapters<br/>real I/O wrapped in resilience patterns"]
    AD --> OW["Outside world<br/>database, cache, external systems,<br/>storage, search, other features"]
```

Two more flows run after the response has been sent. The outbox relay publishes the events and effects the service recorded inside its transaction, and event handlers receive those messages, whether they come from other domains or are effects the feature scheduled for itself.

```mermaid
sequenceDiagram
    participant S as Service
    participant DB as Database
    participant R as Outbox relay
    participant L as Durable log
    participant H as Event handler
    S->>DB: one transaction: state + events + effects + idempotency record
    S-->>S: respond to caller
    R->>DB: claim unpublished rows
    R->>L: publish (ordered per entity)
    R->>DB: mark published
    L->>H: deliver message
    H->>H: deduplicate, dispatch to service, decide acknowledgement
```

Every function in this guide exists to make one of these steps correct, observable, or resilient to failure.

---

## 3. Anatomy of a feature file

Every file in a feature is described in two parts, because they answer two different questions.

- **File structure** answers *what does this file contain?* It lists the file's header, imports, constants, local types, injected dependencies, and exports. None of these are functions; they are the file's layout.
- **Function structure** answers *what happens when this file runs?* It lists the public functions, the private functions grouped by purpose, and what each function calls, in execution order.

Every file has the same file structure, in the same order, so anyone can open any file and know where to look.

```
File structure
<file>
├── header          the algorithm blueprint: public functions in call order
│                   (the contract forbids inline comments, so this is the documentation)
├── imports         one entry per line, grouped by origin
│   ├── kernel
│   ├── contracts
│   ├── domain
│   ├── ports
│   └── external libraries
├── constants       span names, metric names, limits, policies, tables (one per line)
├── local types     types used only inside this file (one per line)
├── dependencies    what the constructor or factory receives (one per line)
└── exports         what other files may use
```

Every file also has the same function structure: public functions first, then private functions grouped by purpose.

```
Function structure
├── public
│   └── <publicFunction>(params) → Return
│       └── the functions it calls, in execution order
└── private
    ├── <purpose group>
    │   └── <privateFunction>(params) → Return
    └── <purpose group>
        └── <privateFunction>(params) → Return
```

Two rules apply to both structures.

- **Names explain intent.** Because the contract forbids inline comments, a well-named private function is the only documentation a step gets. A reader should understand what a function does from its name and the names of the functions it calls.
- **One verb means one thing.** The same verb is used for the same kind of step across every feature.
  - `extract`: read a raw value from a carrier (header, envelope, arguments)
  - `resolve`: derive a value from several possible sources
  - `decode`: transport format to plain object
  - `validate`: plain object to typed input, or field errors
  - `ensure`: check a precondition and return an error if it fails
  - `check`: query something and return one of several outcomes
  - `authorize`: make a permission decision
  - `load`: read through a port
  - `transition`: take a state machine step
  - `evaluate`: run a rule table
  - `apply`: compute a new entity value, purely
  - `save` and `insert`: write through a port
  - `enqueue`: add to the outbox inside a transaction
  - `record`: store a fact (idempotency record, span error, audit entry)
  - `dispatch`: call the service from a handler
  - `encode` and `emit`: produce output for the caller
  - `map`: convert one shape or error into another

---

## 4. Kernel foundations

The shared kernel in `src/shared/kernel` contains the plumbing every feature needs. The contract says features must never redefine plumbing, so tracing, error types, request context, and every design pattern live here once.

This section covers the three foundations the patterns are built on: observability, errors, and context.

### 4.1 Observability

Observability answers three different questions.

- **Tracing** shows the path one request took and where its time went.
- **Logging** records what happened where a decision or failure was handled.
- **Metrics** show how the whole system behaves over time.

The central function is `withSpan`. It opens a span, runs a function, records the outcome, catches anything unexpected, and always closes the span. Every layer uses it, which makes the contract's rule of one span per layer automatic. `recordErrorOnce` prevents a single error from being recorded again at every layer it passes through.

```
kernel/telemetry/tracing
├── startSpan(name, ctx, kind) → Span
├── withSpan(name, ctx, kind, fn) → Result
│   ├── startSpan(name, ctx, kind)                          [trace]
│   ├── baseAttributes(ctx) → map                           [trace]
│   ├── setSpanAttributes(span, map)                        [trace]
│   ├── fn(span, childCtx)
│   ├── setSpanResult(span, result)                         [trace]
│   ├── (error path)
│   │   ├── recordErrorOnce(span, thrown)                   [trace][error]
│   │   ├── internal(thrown)                                [error]
│   │   ├── logError(ctx, "unexpected", fields)             [log]
│   │   └── incrementCounter("<layer>.unexpected", attrs)   [metric]
│   ├── recordDuration("<layer>.duration", ms, attrs)       [metric]
│   └── endSpan(span)                                       [trace]
├── setSpanResult(span, result) → void
├── recordErrorOnce(span, err) → void
│   └── redactError(err) → SafeError                        [error]
├── setSpanAttributes(span, map) → void
├── addSpanEvent(span, name, attrs) → void
├── endSpan(span) → void
├── injectTraceContext(carrier, span) → carrier
├── extractTraceContext(carrier) → TraceParent | none
└── linkSpan(span, otherTraceParent) → void

kernel/telemetry/logging
├── logInfo(ctx, message, fields) → void
├── logWarn(ctx, message, fields) → void
├── logError(ctx, message, fields) → void
├── withLogFields(ctx, fields) → ctx
└── redactFields(fields) → fields

kernel/telemetry/metrics
├── incrementCounter(name, attrs) → void
├── recordDuration(name, ms, attrs) → void
├── setGauge(name, value, attrs) → void
└── boundedAttribute(value, allowed) → string
```

Three placement rules keep observability useful instead of noisy.

- **Spans:** one per layer, per public function. Private steps inside a layer add events and attributes to the layer's span instead of opening new spans. Span kinds are `SERVER` for HTTP and gRPC ingress, `CONSUMER` for events, `INTERNAL` for the CLI, internal calls, service, rules, machine, and workflow, `CLIENT` for adapters, and `PRODUCER` for the outbox relay.
- **Logs:** each handler writes exactly one completion log per request. Adapters log a warning for each failure they convert. Unexpected errors are logged once, where they are caught. Payloads, secrets, raw queries, and raw driver messages are never logged.
- **Metrics:** label values must come from a bounded set. User identifiers, entity identifiers, and raw URLs never appear as labels, because each unique value creates a new time series.

### 4.2 Errors and results

Expected outcomes, such as "not found" or "a business rule rejected this," are not exceptions. They are returned as `Result.err(...)` values that every layer can inspect and pass on. Exceptions are reserved for things that are genuinely unexpected; they are caught at layer boundaries and converted into an `internal` error.

There are two families of errors.

- **Domain errors** are returned by the service and translated by handlers for each kind of caller.
- **Port errors** are returned by adapters. Each one states whether retrying could help and whether it counts as an infrastructure failure, which decides whether it affects circuit breakers.

```
kernel/errors
├── results
│   ├── ok(value) → Result
│   ├── err(error) → Result
│   ├── isOk(result) → bool
│   ├── isErr(result) → bool
│   ├── mapResult(result, fn) → Result
│   └── andThen(result, fn) → Result
├── domain errors
│   ├── invalidInput(fieldErrors) → DomainError
│   ├── invalidContext(field) → DomainError
│   ├── unauthenticated() → DomainError
│   ├── forbidden() → DomainError
│   ├── notFound(code) → DomainError
│   ├── businessRule(code) → DomainError
│   ├── conflict() → DomainError
│   ├── idempotencyConflict() → DomainError
│   ├── rateLimited(retryAfter) → DomainError
│   ├── overloaded(retryAfter) → DomainError
│   ├── dependencyUnavailable(retryAfter?) → DomainError
│   ├── deadlineExceeded() → DomainError
│   └── internal(cause) → DomainError
├── port errors
│   ├── retryablePortError(code, cause, retryAfter?) → PortError
│   ├── permanentPortError(code, cause) → PortError
│   └── circuitOpenError(dependency) → PortError
├── classification
│   ├── isRetryable(err) → bool
│   ├── isInfrastructureFailure(err) → bool
│   ├── mapPortError(err) → DomainError
│   └── redactError(err) → SafeError
└── safety
    └── tryCatch(fn, onThrow) → Result
```

How errors are caught, by layer:

- **Adapters** catch raw input/output failures and convert them to `PortError`. This is the only place driver and network exceptions are expected.
- **Every layer** catches unexpected exceptions at its boundary (the contract's Rule 9), records them once, and converts them to `internal`.
- **Expected outcomes** are never thrown and never caught; they travel as `Result` values.
- **Each error is recorded on a span once and logged once,** at the layer that handles it.

### 4.3 Context and deadlines

Every request carries a context: who is calling, which tenant, the trace, the idempotency key, and the deadline. The deadline is an absolute timestamp, not a duration. As a request passes through layers and calls other systems, the time left shrinks naturally, and every timeout is derived from what actually remains. This prevents a request from continuing long after its caller has given up.

```
kernel/context
├── buildRequestContext(ingress, route) → RequestContext                [v2.2]
│   └── fields: traceId, requestId, correlationId, causationId,
│               deadline, idempotencyKey, principal, tenant, now
├── deriveChildContext(callerCtx, span) → RequestContext
├── withIdempotencyKey(ctx, key) → RequestContext
├── ensureDeadline(ctx) → Result<void, DeadlineExceeded>
├── remainingTime(ctx) → Duration
├── effectiveTimeout(limit, ctx) → Duration
└── cancellationFor(ctx) → CancellationSignal
```

The kernel also provides security and configuration functions used by middleware and services.

```
kernel/security
├── verifyToken(token) → Result<Claims, Unauthenticated>
│   ├── keySet.get(keyId) → Key | none
│   ├── refreshKeySetOnce() → void
│   ├── verifySignature(token, key) → bool
│   ├── verifyExpiry(claims, now) → bool
│   └── verifyAudience(claims) → bool
├── verifyProducer(source, allowList) → Result<Claims, Unauthenticated>
├── toPrincipal(claims) → Principal
├── resolveTenant(claims) → TenantId
├── hasScopes(principal, required) → bool
└── ensureNoEscalation(callerPrincipal, principal) → Result<void, Forbidden>

kernel/config
├── getConfig(namespace) → TypedConfig
├── onConfigChange(namespace, handler) → void
├── validateConfig(config, schema) → errors
├── isEnabled(flag, ctx) → bool
├── getVariant(flag, ctx) → Variant
└── recordExposure(flag, variant, ctx) → void

kernel/handler
├── mapErrorToHttp(err) → {status, problem}
├── mapErrorToGrpc(err) → {code, details}
├── mapErrorToAck(err, attempt, maxAttempts) → Commit | Retry | DeadLetter
├── mapErrorToExitCode(err) → int
├── buildProblem(err, traceId) → ProblemDetails
└── buildEnvelope(dataOrProblem, traceId) → Envelope
```

---

## 5. Related guides

1. **This guide: [Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **[Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **[Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **[Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **[Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **[Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **[Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **[Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.
