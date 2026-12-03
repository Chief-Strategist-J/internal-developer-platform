# Feature Implementation Guide: Feature Files

The complete file structure and function structure of every backend feature file.

- **Scope:** the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters, plus cross-feature usage, key rules, and open items.
- **Pattern identifiers** used here refer to the pattern guides: Pattern 1 to 21 ([Design Patterns](README-3-design-patterns.md)), D1 to D9 ([Database](README-4-database-patterns.md)), K1 to K10 ([Messaging](README-5-messaging-patterns.md)), N1 to N10 ([Networking](README-6-networking-patterns.md)), I1 to I9 ([Infrastructure](README-7-infrastructure-patterns.md)), and R1 to R9 ([Deployment](README-8-deployment-patterns.md)).
- **Language:** none assumed. Every structure here is a file structure or a function structure, not code.

---

## Contents

- [Notation](#notation)
- [1. Middleware](#1-middleware)
   - [1.1 `trace.middleware`](#11-tracemiddleware)
   - [1.2 `error.middleware`](#12-errormiddleware)
   - [1.3 `context.middleware` [v2.2]](#13-contextmiddleware-v22)
   - [1.4 `auth.middleware`](#14-authmiddleware)
   - [1.5 `admission.middleware`](#15-admissionmiddleware)
- [2. Handlers](#2-handlers)
   - [2.1 H1: REST handler](#21-h1-rest-handler)
   - [2.2 H2: gRPC handler](#22-h2-grpc-handler)
   - [2.3 H3: Event handler](#23-h3-event-handler)
   - [2.4 H4: CLI handler](#24-h4-cli-handler)
   - [2.5 H5: Internal handler](#25-h5-internal-handler)
- [3. Schema](#3-schema)
- [4. Service](#4-service)
   - [4.1 File structure](#41-file-structure)
   - [4.2 Public functions](#42-public-functions)
   - [4.3 The common frame](#43-the-common-frame)
   - [4.4 S1: Command](#44-s1-command)
   - [4.5 S2: Query](#45-s2-query)
   - [4.6 S3: Reaction](#46-s3-reaction)
   - [4.7 S4 Effect and S5 Process](#47-s4-effect-and-s5-process)
   - [4.8 Private functions, grouped by purpose](#48-private-functions-grouped-by-purpose)
- [5. Rules](#5-rules)
- [6. Ports](#6-ports)
- [7. Adapters](#7-adapters)
   - [7.1 The adapter factory](#71-the-adapter-factory)
   - [7.2 A1: Database adapter](#72-a1-database-adapter)
   - [7.3 A2: In-memory adapter](#73-a2-in-memory-adapter)
   - [7.4 A3: Cache adapter](#74-a3-cache-adapter)
   - [7.5 A4: External system adapter](#75-a4-external-system-adapter)
   - [7.6 A5: Storage and search adapters](#76-a5-storage-and-search-adapters)
   - [7.7 A6: Cross-feature adapter](#77-a6-cross-feature-adapter)
- [8. Cross-feature and cross-domain usage](#8-cross-feature-and-cross-domain-usage)
- [9. Key rules and corrections](#9-key-rules-and-corrections)
- [10. Open items](#10-open-items)
- [11. Related guides](#11-related-guides)

---

## Notation

This is the same notation as the Foundations guide, repeated here so this guide can be read on its own. Each file below is shown twice: its file structure (what it contains) and its function structure (what its functions call). See [Foundations, Section 3](README-1-foundations.md#3-anatomy-of-a-feature-file) for the full explanation.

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

---

## 1. Middleware

Middleware runs before any feature code, for every kind of ingress. It lives in `src/shared/middleware/` and is shared by all features. Five middlewares run in this order.

```mermaid
flowchart LR
    I["Ingress"] --> T["Trace"]
    T --> E["Error"]
    E --> C["Context"]
    C --> A["Auth"]
    A --> D["Admission"]
    D --> H["Handler"]
```

Each middleware handles five kinds of ingress (HTTP, gRPC, events, CLI, and calls from other features), but gets its inputs from a different place for each.

Every file in this guide is described in two parts, as explained in [Foundations, Section 3](README-1-foundations.md#3-anatomy-of-a-feature-file): its **file structure** (what the file contains) and its **function structure** (what its functions call, in order).

### 1.1 `trace.middleware`

Starts the root span for the request, or continues the caller's trace when one is present, and ends it with the outcome.

**File structure**

```
src/shared/middleware/trace.middleware
├── header
│   └── Extract or start the root span, bind it to the request scope,
│       and end it with the request outcome.
├── imports
│   └── kernel/telemetry
│       ├── extractTraceContext
│       ├── startSpan
│       ├── setSpanAttributes
│       └── endSpan
├── constants
│   ├── SPAN_KIND_BY_INGRESS
│   └── ROOT_SPAN_NAME_FORMAT
├── local types
│   └── IngressKind = http | grpc | event | cli | internal
├── dependencies
│   └── tracer
└── exports
    └── TraceMiddleware
```

**Function structure**

```
public
└── handle(ingress, next) → Output
    ├── extractTraceContext(ingress.carrier)                           [trace][kernel]
    ├── rootSpanName(ingress)
    ├── spanKindFor(ingress)
    ├── startSpan(name, parentCtx, kind)                               [trace][kernel]
    ├── setSpanAttributes(rootSpan, transportAttributes(ingress))      [trace][kernel]
    ├── bindSpan(scope, rootSpan)
    ├── next()
    ├── setSpanAttributes(rootSpan, {outcome})                         [trace][kernel]
    └── endSpan(rootSpan)                                              [trace][kernel]

private
├── naming
│   ├── rootSpanName(ingress) → string
│   └── spanKindFor(ingress) → SpanKind
├── attributes
│   ├── transportAttributes(ingress) → map
│   └── outputOutcome(output) → string
└── scope
    ├── bindSpan(scope, span) → void
    └── currentSpan(scope) → Span
```

Where each ingress gets its parent trace:

- **HTTP and gRPC:** the `traceparent` header or metadata.
- **Events:** the `traceparent` field in the envelope.
- **CLI:** no parent; a new root trace starts.
- **Internal calls:** no new root; a child of the calling feature's span.

### 1.2 `error.middleware`

The global safety net. Anything that escapes every other layer is caught here, recorded, and turned into a safe response. Internal details never leak.

**File structure**

```
src/shared/middleware/error.middleware
├── header
│   └── Global safety net for anything not handled by an inner layer;
│       never leaks internal details to the caller.
├── imports
│   ├── kernel/telemetry
│   │   ├── recordErrorOnce
│   │   ├── logError
│   │   └── incrementCounter
│   ├── kernel/errors
│   │   └── internal
│   └── kernel/handler
│       ├── buildProblem
│       └── buildEnvelope
├── constants
│   └── FALLBACK_BY_INGRESS
├── local types
│   └── none
├── dependencies
│   └── none
└── exports
    └── ErrorMiddleware
```

**Function structure**

```
public
└── handle(ingress, next) → Output
    ├── next()
    └── (error path)
        ├── recordErrorOnce(currentSpan(scope), thrown)                [trace][error][kernel]
        ├── logError(ctx, "unhandled", fields)                         [log][kernel]
        ├── incrementCounter("ingress.unhandled", attrs)               [metric][kernel]
        └── buildFallbackOutput(ingress.kind, traceId)

private
└── fallback
    └── buildFallbackOutput(kind, traceId) → Output
        ├── fallbackHttp(traceId)          → 500 envelope
        ├── fallbackGrpc(traceId)          → INTERNAL
        ├── fallbackEvent(traceId)         → retry, then dead-letter
        ├── fallbackCli(traceId)           → exit 1
        └── fallbackInternal(traceId)      → err(internal)
```

### 1.3 `context.middleware` [v2.2]

Builds the request context, then enforces two preconditions before any feature code runs: a write must carry an idempotency key, and the deadline must not already have passed.

**File structure**

```
src/shared/middleware/context.middleware
├── header
│   └── Build the RequestContext; require an idempotency key on writes;
│       reject requests whose deadline has already passed.
├── imports
│   ├── kernel/context
│   │   ├── buildRequestContext
│   │   └── ensureDeadline
│   ├── kernel/errors
│   │   ├── invalidContext
│   │   └── deadlineExceeded
│   ├── kernel/telemetry
│   │   ├── setSpanAttributes
│   │   ├── setSpanResult
│   │   ├── logWarn
│   │   └── incrementCounter
│   └── kernel/handler
│       └── encoders for early rejection
├── constants
│   ├── DEFAULT_TIMEOUT_BUDGET
│   ├── MAX_TIMEOUT_BUDGET
│   └── DEADLINE_SAFETY_MARGIN
├── local types
│   └── none
├── dependencies
│   ├── clock
│   └── routeTable
└── exports
    └── ContextMiddleware
```

**Function structure**

```
public
└── handle(ingress, next) → Output
    ├── buildRequestContext(ingress, route)                            [kernel]
    ├── setSpanAttributes(rootSpan, contextAttributes(ctx))            [trace][kernel]
    ├── ensureWriteHasKey(route.isWrite, ctx.idempotencyKey)           [error]
    ├── ensureDeadline(ctx)                                            [error][kernel]
    ├── (rejected path)
    │   └── emitEarlyRejection(ingress, err)
    ├── bindContext(scope, ctx)
    └── next()

private
├── resolution
│   ├── resolveCorrelationId(ingress) → string
│   ├── resolveCausationId(ingress) → string
│   ├── resolveDeadline(ingress, timeoutBudget) → Timestamp
│   ├── resolveIdempotencyKey(ingress, isWrite) → string | none
│   └── clampTimeoutBudget(budget) → Duration
├── guards
│   └── ensureWriteHasKey(isWrite, key) → Result<void, InvalidContext>
├── rejection
│   └── emitEarlyRejection(ingress, err) → Output
│       ├── setSpanResult(rootSpan, err)                               [trace][kernel]
│       ├── logWarn(ctx, "rejected at ingress", {code})                [log][kernel]
│       ├── incrementCounter("ingress.rejected", {code})               [metric][kernel]
│       └── encodeRejection(ingress.kind, err) → Output                [error]
└── attributes
    └── contextAttributes(ctx) → map
```

Where each ingress gets its deadline and idempotency key:

- **HTTP:** deadline from the `x-deadline` header, otherwise now plus the route's budget; key from the `Idempotency-Key` header.
- **gRPC:** the native call deadline; key from metadata.
- **Events:** now plus the handler's budget; key is the envelope's event id.
- **CLI:** now plus the `--timeout` flag; key from `--idempotency-key`, required for write commands.
- **Internal calls:** inherited from the caller and never extended; key supplied by the caller.

### 1.4 `auth.middleware`

Authenticates the caller in the way that fits each kind of ingress, and resolves the principal and tenant. For calls from other features, it inherits the caller's principal and refuses any attempt to escalate it.

**File structure**

```
src/shared/middleware/auth.middleware
├── header
│   └── Authenticate per ingress kind; resolve principal and tenant;
│       prevent privilege escalation on internal calls.
├── imports
│   ├── kernel/security
│   │   ├── verifyToken
│   │   ├── verifyProducer
│   │   ├── toPrincipal
│   │   ├── resolveTenant
│   │   └── ensureNoEscalation
│   ├── kernel/errors
│   │   ├── unauthenticated
│   │   └── forbidden
│   └── kernel/telemetry
│       └── setSpanAttributes
├── constants
│   ├── ALLOWED_PRODUCERS
│   └── OPERATOR_ROLES
├── local types
│   └── Credential
├── dependencies
│   ├── keySet
│   ├── producerAllowList
│   └── operatorDirectory
└── exports
    └── AuthMiddleware
```

**Function structure**

```
public
└── handle(ingress, next) → Output
    ├── extractCredential(ingress)
    ├── authenticateByKind(ingress, credential) → Result<Claims>
    ├── toPrincipal(claims)                                            [kernel]
    ├── resolveTenant(claims)                                          [kernel]
    ├── ensureNoEscalation(callerPrincipal, principal)                 (internal only)   [error][kernel]
    ├── setSpanAttributes(rootSpan, {principal.type, tenant})          [trace][kernel]
    ├── (rejected path)
    │   └── emitEarlyRejection(ingress, err)
    ├── bindPrincipal(scope, principal, tenant)
    └── next()

private
├── extraction
│   └── extractCredential(ingress) → Credential
└── per kind
    └── authenticateByKind(ingress, credential) → Result<Claims>
        ├── verifyToken(credential)              (HTTP, gRPC)          [kernel]
        ├── verifyProducer(source, allowList)    (events)              [kernel]
        ├── resolveOperator(environment)         (CLI)
        └── inheritPrincipal(callerCtx)          (internal)
```

### 1.5 `admission.middleware`

Applies load shedding (Pattern 9) and rate limiting (Pattern 8) before the handler runs. Health check routes are always admitted.

**File structure**

```
src/shared/middleware/admission.middleware
├── header
│   └── Shed load by priority; enforce per-tenant quotas; never retry here.
├── imports
│   ├── kernel/resilience/rateLimit
│   │   └── rateLimiter
│   ├── kernel/resilience/loadShedding
│   │   ├── adaptiveLimiter
│   │   └── requestPriority
│   └── kernel/errors
│       ├── overloaded
│       └── rateLimited
├── constants
│   ├── PRIORITY_BY_ROUTE
│   └── ALWAYS_ADMIT_ROUTES
├── local types
│   └── none
├── dependencies
│   ├── rateLimiter
│   └── adaptiveLimiter
└── exports
    └── AdmissionMiddleware
```

**Function structure**

```
public
└── handle(ingress, next) → Output
    ├── isAlwaysAdmitted(route) → bool
    ├── requestPriority(route, principal)                              [kernel]
    ├── adaptiveLimiter.admit(priority)                                [kernel]
    ├── rateLimiter.tryConsume(resolveKey(...), cost)                  [kernel]
    ├── (rejected path)
    │   └── emitEarlyRejection(ingress, overloaded | rateLimited)
    ├── next()
    └── adaptiveLimiter.onComplete(latency, outcome)                   [kernel]

private
└── isAlwaysAdmitted(route) → bool
```

---

## 2. Handlers

A handler receives a request from one kind of ingress and translates it into a call to the service, then translates the result back. Handlers contain no business logic. That rule is what allows one feature to have five entry points that behave identically.

Every handler follows the same frame. Only the way it receives input and the way it emits output differ.

```mermaid
flowchart LR
    R["Receive"] --> D["Decode<br/>transport to plain object"]
    D --> V["Validate<br/>schema"]
    V --> S["Dispatch<br/>service"]
    S --> E["Encode<br/>result to transport"]
    E --> C["Complete<br/>metric and log"]
```

```
handler frame (every handler, every public function)
├── withSpan("handler.<transport>.<f>.<operation>", ctx, INTERNAL, fn)   [trace][kernel]
│   ├── decode → plain object
│   ├── schema validation                                              [cross]
│   └── dispatch → service                                             [cross]
├── encode success or failure for the transport
└── complete: one metric and one completion log                        [metric][log]
```

The five handlers and their files:

- **H1 REST:** `api/rest/v1/handlers/<f>.handler`
- **H2 gRPC:** `api/grpc/v1/handlers/<f>.grpc.handler`
- **H3 Events:** `api/events/v1/handlers/<f>.event.handler`
- **H4 CLI:** `api/cli/v1/handlers/<f>.cli.handler` (requires an Invariant C extension, see [Section 10](#10-open-items))
- **H5 Internal:** `api/internal/v1/handlers/<f>.internal.handler` (requires an Invariant C extension)

### 2.1 H1: REST handler

**File structure**

```
api/rest/v1/handlers/<f>.handler
├── header
│   └── Per operation: decode, validate, dispatch, encode.
│       One completion log and one metric per request.
├── imports
│   ├── kernel
│   │   ├── withSpan
│   │   ├── addSpanEvent
│   │   ├── setSpanAttributes
│   │   ├── mapErrorToHttp
│   │   ├── buildProblem
│   │   ├── buildEnvelope
│   │   ├── logInfo
│   │   └── incrementCounter
│   ├── contracts
│   │   ├── <f>.schema
│   │   └── <f>.types
│   └── feature
│       └── <f>.service (through index)
├── constants
│   ├── SPAN_PREFIX = "handler.http.<f>"
│   └── METRIC_REQUESTS = "http.requests"
├── local types
│   ├── HttpRequest
│   └── HttpResponse
├── dependencies
│   └── service: <F>Service
└── exports
    └── <F>HttpHandler
```

**Function structure**

```
public
├── handleCreate<Entity>(request) → HttpResponse
├── handleGet<Entity>(request) → HttpResponse
├── handleList<Entities>(request) → HttpResponse
└── handle<Operation>(request) → HttpResponse
    ├── withSpan(SPAN_PREFIX + ".<operation>", ctx, INTERNAL, fn)      [trace][kernel]
    │   ├── decode<Operation>Request(request, span)
    │   ├── schema.validate<Operation>Input(plain, ctx)                [cross]
    │   ├── (error path)
    │   │   └── addSpanEvent(span, "validation.failed", {fieldCount})  [trace][kernel]
    │   ├── setSpanAttributes(span, {entity.id})                       [trace][kernel]
    │   └── dispatch<Operation>(input, ctx)
    ├── emitSuccess(entity, ctx, status)
    ├── (error path)
    │   └── emitFailure(err, ctx)
    └── completeRequest(ctx, route, status, err?)

private
├── decoding
│   └── decode<Operation>Request(request, span) → Result<PlainObject>
│       ├── extractPathParams(request) → map
│       ├── extractQueryParams(request) → map
│       ├── extractJsonBody(request) → Result<map>                     [error]
│       └── addSpanEvent(span, "request.decoded", {bodyBytes})         [trace][kernel]
├── dispatch
│   └── dispatch<Operation>(input, ctx) → Result
│       └── service.<operation>(input, ctx)                            [cross]
├── encoding
│   ├── emitSuccess(entity, ctx, status) → HttpResponse
│   │   ├── schema.toApi<Entity>(entity)                               [cross]
│   │   ├── buildEnvelope(shape, traceId)                              [kernel]
│   │   └── setEntityHeaders(response, entity)                         (ETag, Location, X-Trace-Id)
│   └── emitFailure(err, ctx) → HttpResponse
│       ├── mapErrorToHttp(err)                                        [error][kernel]
│       ├── buildProblem(err, traceId)                                 [error][kernel]
│       └── setRetryAfter(response, err)                               (429, 503)
└── completion
    └── completeRequest(ctx, route, status, err?) → void
        ├── incrementCounter(METRIC_REQUESTS, {route, status})         [metric][kernel]
        └── logInfo(ctx, "request completed", fields)                  [log][kernel]
```

How domain errors become HTTP responses:

- `invalidInput`, `invalidContext`: 400 with field errors
- `unauthenticated`: 401
- `forbidden`: 403
- `notFound`: 404
- `conflict`: 409, after internal retries are exhausted
- `businessRule`, `idempotencyConflict`: 422 with a reason code
- `rateLimited`: 429 with `Retry-After`
- `dependencyUnavailable`, `overloaded`: 503 with `Retry-After`
- `deadlineExceeded`: 504
- `internal`: 500 with the trace id only

### 2.2 H2: gRPC handler

**File structure**

```
api/grpc/v1/handlers/<f>.grpc.handler
├── header
│   └── Per RPC: decode, validate, dispatch, encode; map domain errors
│       to gRPC status codes.
├── imports
│   ├── kernel
│   │   ├── withSpan
│   │   ├── addSpanEvent
│   │   ├── mapErrorToGrpc
│   │   ├── logInfo
│   │   └── incrementCounter
│   ├── contracts
│   │   ├── <f>.schema
│   │   └── <f>.types
│   └── feature
│       └── <f>.service (through index)
├── constants
│   ├── SPAN_PREFIX = "handler.grpc.<f>"
│   └── METRIC_CALLS = "grpc.requests"
├── local types
│   └── RpcCall
├── dependencies
│   └── service: <F>Service
└── exports
    └── <F>GrpcHandler
```

**Function structure**

```
public
└── handle<Operation>(message, call) → <Operation>Response
    ├── withSpan(SPAN_PREFIX + ".<operation>", ctx, INTERNAL, fn)      [trace][kernel]
    │   ├── decode<Operation>Message(message)
    │   ├── schema.validate<Operation>Input(plain, ctx)                [cross]
    │   ├── (error path)
    │   │   └── addSpanEvent(span, "validation.failed")                [trace][kernel]
    │   └── dispatch<Operation>(input, ctx)
    ├── encode<Operation>Response(entity)
    ├── (error path)
    │   └── emitRpcError(err, call)
    └── completeCall(ctx, method, code)

private
├── decoding
│   └── decode<Operation>Message(message) → PlainObject
├── dispatch
│   └── dispatch<Operation>(input, ctx) → Result
│       └── service.<operation>(input, ctx)                            [cross]
├── encoding
│   ├── encode<Operation>Response(entity) → <Operation>Response
│   │   └── schema.toApi<Entity>(entity)                               [cross]
│   └── emitRpcError(err, call) → void
│       ├── mapErrorToGrpc(err)                                        [error][kernel]
│       ├── attachTraceMetadata(call, traceId)                         [trace]
│       └── failCall(call, code, details)
└── completion
    └── completeCall(ctx, method, code) → void
        ├── incrementCounter(METRIC_CALLS, {method, code})             [metric][kernel]
        └── logInfo(ctx, "call completed", fields)                     [log][kernel]
```

How domain errors become gRPC status codes:

- `invalidInput`, `invalidContext`, `idempotencyConflict`: `INVALID_ARGUMENT`
- `unauthenticated`: `UNAUTHENTICATED`
- `forbidden`: `PERMISSION_DENIED`
- `notFound`: `NOT_FOUND`
- `businessRule`: `FAILED_PRECONDITION` with a reason code
- `conflict`: `ABORTED`
- `rateLimited`, `overloaded`: `RESOURCE_EXHAUSTED`
- `dependencyUnavailable`: `UNAVAILABLE`
- `deadlineExceeded`: `DEADLINE_EXCEEDED`
- `internal`: `INTERNAL`

### 2.3 H3: Event handler

Receives messages from the durable log: events from other domains, and effects this feature scheduled for itself. Its output is an acknowledgement decision: commit the offset, retry later, or dead-letter. Log-specific behavior follows the [Messaging Patterns guide](README-5-messaging-patterns.md): commit after processing (K3), rebalance handling (K4), and retry topics where ordering allows (K5).

**File structure**

```
api/events/v1/handlers/<f>.event.handler
├── header
│   └── Decode, upcast, route, dispatch, decide acknowledgement.
│       One message in flight per entity key.
├── imports
│   ├── kernel
│   │   ├── withSpan
│   │   ├── addSpanEvent
│   │   ├── setSpanAttributes
│   │   ├── mapErrorToAck
│   │   ├── sendToDeadLetter
│   │   ├── withIdempotencyKey
│   │   ├── createConsumerController
│   │   ├── logInfo
│   │   └── incrementCounter
│   ├── contracts
│   │   └── <f>.schema
│   └── feature
│       └── <f>.service
├── constants
│   ├── SUBSCRIPTIONS
│   │   ├── <ExternalEvent>@version
│   │   └── <Effect>@version
│   ├── MAX_ATTEMPTS
│   ├── DEAD_LETTER_TOPIC
│   └── SPAN_PREFIX = "handler.event.<f>"
├── local types
│   ├── DecodedEnvelope
│   └── AckDecision
├── dependencies
│   ├── service: <F>Service
│   ├── consumerController
│   └── deadLetterProducer
└── exports
    └── <F>EventHandler
```

**Function structure**

```
public
├── subscriptions() → Subscription[]
├── start(consumer) → void
│   ├── consumerController.setConcurrency(perPartition = 1)            [kernel]
│   └── consumerController.pauseWhen(downstreamCircuitOpen)            [kernel]
└── onMessage(envelope, delivery) → AckDecision
    ├── setSpanAttributes(rootSpan, messagingAttributes(delivery))     [trace][kernel]
    ├── withSpan(SPAN_PREFIX + ".<type>", ctx, INTERNAL, fn)           [trace][kernel]
    │   ├── decodeEnvelope(envelope)
    │   ├── schema.fromEvent(type, version, payload, ctx)              [cross]
    │   ├── (error path)
    │   │   └── addSpanEvent(span, "event.malformed")                  [trace][kernel]
    │   ├── routeByType(type)                                          [error]
    │   └── handlerFn(plain, ctx)
    ├── decideAck(result, delivery)
    ├── emitAck(decision, delivery, envelope)
    └── completeMessage(ctx, type, decision)

private
├── decoding
│   └── decodeEnvelope(envelope) → DecodedEnvelope
├── routing
│   └── routeByType(type) → Result<HandlerFn>
├── per message type
│   ├── handle<ExternalEvent>(plain, ctx) → Result
│   │   ├── schema.validate<ExternalEvent>(plain)                      [cross]
│   │   ├── withIdempotencyKey(ctx, eventId)                           [kernel]
│   │   └── service.on<ExternalEvent>(input, ctx)                      [cross]
│   └── handle<Effect>(plain, ctx) → Result                            [v2.2]
│       ├── schema.validate<Effect>(plain)                             [cross]
│       ├── withIdempotencyKey(ctx, effectId)                          [kernel]
│       └── service.run<Effect>(input, ctx)                            [cross]
├── acknowledgement
│   ├── decideAck(result, delivery) → AckDecision
│   │   └── mapErrorToAck(err, attempt, MAX_ATTEMPTS)                  [error][kernel]
│   └── emitAck(decision, delivery, envelope) → void
│       ├── commitOffset(delivery)
│       ├── consumerController.scheduleRetry(delivery, backoffFor(attempt))   [kernel]
│       └── sendToDeadLetter(envelope, reason, attempt, ctx)           [kernel]
├── attributes
│   └── messagingAttributes(delivery) → map
└── completion
    └── completeMessage(ctx, type, decision) → void
        ├── incrementCounter("events.processed", {type, decision})     [metric][kernel]
        └── logInfo(ctx, "message handled", fields)                    [log][kernel]
```

How results become acknowledgement decisions:

- **Success:** commit the offset.
- **`businessRule`:** commit the offset. A rejection is a valid outcome, not a failure.
- **`conflict`, `dependencyUnavailable`, `deadlineExceeded`:** schedule a retry with backoff, without committing.
- **Retries exhausted:** dead-letter, commit, alert.
- **Malformed message, `notFound`, `idempotencyConflict`:** dead-letter immediately, commit, alert.

### 2.4 H4: CLI handler

Runs operational commands. Destructive commands in production require explicit confirmation, every command can run as a dry run, and every execution is audited.

**File structure**

```
api/cli/v1/handlers/<f>.cli.handler
├── header
│   └── Parse, guard, validate, plan or execute, output, audit, exit code.
├── imports
│   ├── kernel
│   │   ├── withSpan
│   │   ├── mapErrorToExitCode
│   │   ├── logInfo
│   │   └── incrementCounter
│   ├── contracts
│   │   ├── <f>.schema
│   │   └── <f>.types
│   └── feature
│       └── <f>.service (through index)
├── constants
│   ├── COMMANDS
│   ├── EXIT_CODES
│   └── OUTPUT_FORMATS = [json, table]
├── local types
│   ├── CliArgs
│   └── Io
├── dependencies
│   ├── service: <F>Service
│   ├── auditLog
│   └── environment
└── exports
    └── <F>CliHandler
```

**Function structure**

```
public
├── commands() → CommandSpec[]
└── run<Command>(argv, stdin, io) → ExitCode
    ├── withSpan("handler.cli.<f>.<command>", ctx, INTERNAL, fn)       [trace][kernel]
    │   ├── parseArgs(argv)                                            [error]
    │   ├── readInput(args, stdin)                                     [error]
    │   ├── ensureConfirmedForProduction(args, environment)            [error]
    │   ├── schema.validate<Operation>Input(plain, ctx)                [cross]
    │   ├── dispatchPlan<Operation>(input, ctx)                        (dry run)
    │   └── dispatch<Operation>(input, ctx)
    ├── emitPlan(io, plan, format) | emitResult(io, shape, format)
    ├── (error path)
    │   ├── emitError(io, err, traceId)
    │   └── mapErrorToExitCode(err)                                    [error][kernel]
    ├── recordAudit(operator, command, args, outcome, traceId)
    └── completeCommand(ctx, command, exitCode)

private
├── parsing
│   ├── parseArgs(argv) → Result<CliArgs>
│   └── readInput(args, stdin) → Result<PlainObject>
├── guards
│   └── ensureConfirmedForProduction(args, environment) → Result
├── dispatch
│   ├── dispatchPlan<Operation>(input, ctx) → Result<Plan>
│   │   └── service.plan<Operation>(input, ctx)                        [cross]
│   └── dispatch<Operation>(input, ctx) → Result
│       └── service.<operation>(input, ctx)                            [cross]
├── output
│   ├── emitPlan(io, plan, format)
│   ├── emitResult(io, shape, format)
│   │   └── schema.toApi<Entity>(entity)                               [cross]
│   ├── emitUsage(io, error)
│   ├── emitValidationErrors(io, errors)
│   └── emitError(io, err, traceId)
├── audit
│   └── recordAudit(operator, command, args, outcome, traceId)
│       └── redactArgs(args) → map
└── completion
    └── completeCommand(ctx, command, exitCode) → void
        ├── incrementCounter("cli.commands", {command, exitCode})      [metric][kernel]
        └── logInfo(ctx, "command completed", fields)                  [log][kernel]
```

How domain errors become exit codes:

- `0`: success
- `1`: `internal`
- `2`: usage error, `invalidInput`, `invalidContext`, `idempotencyConflict`, missing production confirmation
- `3`: `unauthenticated`, `forbidden`
- `4`: `notFound`
- `5`: `businessRule`
- `75`: `conflict`, `dependencyUnavailable`, `deadlineExceeded`, `rateLimited`, `overloaded` (temporary; safe to rerun with the same idempotency key)

### 2.5 H5: Internal handler

The entry point other features use, exported through the feature's `index`. An in-process call from another feature gets exactly the same validation, authorization, and error mapping as a network call, so that splitting the two features into separate deployments later changes nothing.

**File structure**

```
api/internal/v1/handlers/<f>.internal.handler
├── header
│   └── Entry point for other features: same validation and errors as
│       remote calls; inherits the caller's context.
├── imports
│   ├── kernel
│   │   ├── deriveChildContext
│   │   ├── withSpan
│   │   ├── addSpanEvent
│   │   ├── ensureDeadline
│   │   └── incrementCounter
│   ├── contracts
│   │   ├── <f>.schema
│   │   └── <f>.types
│   └── feature
│       └── <f>.service
├── constants
│   └── SPAN_PREFIX = "handler.internal.<f>"
├── local types
│   └── none
├── dependencies
│   └── service: <F>Service
└── exports
    └── <operation> (re-exported by index)
```

**Function structure**

```
public
└── <operation>(input, callerCtx) → Result<<Operation>Output, DomainError>
    ├── deriveChildContext(callerCtx, callerSpan)                      [kernel]
    ├── withSpan(SPAN_PREFIX + ".<operation>", ctx, INTERNAL, fn)      [trace][kernel]
    │   ├── ensureDeadline(ctx)                                        [error][kernel]
    │   ├── schema.validate<Operation>Input(input, ctx)                [cross]
    │   ├── (error path)
    │   │   └── addSpanEvent(span, "validation.failed")                [trace][kernel]
    │   ├── dispatch<Operation>(input, ctx)
    │   └── shapeOutput(result)
    └── completeInternalCall(ctx, callerFeature, operation, outcome)

private
├── dispatch
│   └── dispatch<Operation>(input, ctx) → Result
│       └── service.<operation>(input, ctx)                            [cross]
├── output
│   └── shapeOutput(result) → Result<<Operation>Output>
│       └── schema.toApi<Entity>(entity)                               [cross]
└── completion
    └── completeInternalCall(ctx, callerFeature, operation, outcome) → void
        └── incrementCounter("internal.calls", attrs)                  [metric][kernel]
```

---

## 3. Schema

`contracts/<f>.schema` is the anti-corruption layer between the outside world and the domain. One schema file serves all five handlers, because each handler decodes its own transport into a plain object first. The schema then validates that plain object the same way regardless of where it came from.

It has four responsibilities.

- **Validate input** for each operation, collecting every field error rather than stopping at the first.
- **Upcast events** from older versions to the current version, step by step.
- **Shape public output**, exposing only public fields.
- **Shape event payloads** for the outbox.

**File structure**

```
contracts/<f>.schema
├── header
│   └── Per-operation validation, event upcasting, public output shapes,
│       and event payload shapes.
├── imports
│   ├── kernel
│   │   ├── withSpan
│   │   ├── invalidInput
│   │   ├── setSpanAttributes
│   │   ├── addSpanEvent
│   │   └── injectTraceContext
│   └── contracts
│       └── <f>.types
├── constants
│   ├── <OPERATION>_SPEC                      (field rules, one per operation)
│   ├── CURRENT_EVENT_VERSIONS
│   └── UPCASTERS
│       └── <Event>: [v1 to v2, v2 to v3]
├── local types
│   ├── FieldSpec
│   ├── FieldError
│   └── PlainObject
├── dependencies
│   └── none
└── exports
    └── every public function
```

**Function structure**

```
public
├── validate<Operation>Input(plain, ctx) → Result<<Operation>Input, ValidationError>
│   └── withSpan("schema.<f>.validate<Operation>", ctx, INTERNAL, fn)  [trace][kernel]
│       ├── checkRequiredFields(plain, spec)
│       ├── checkFieldTypes(plain, spec)
│       ├── checkFieldRanges(plain, spec)
│       ├── checkFieldEnums(plain, spec)
│       ├── checkFieldLengths(plain, spec)
│       ├── collectFieldErrors(lists)
│       ├── (error path)
│       │   ├── invalidInput(fieldErrors)                              [error][kernel]
│       │   └── setSpanAttributes(span, {validation.errors})           [trace][kernel]
│       ├── normalize<Operation>Input(plain)
│       └── to<Operation>Input(plain)
├── validate<ExternalEvent>(plain) → Result<<ExternalEvent>Input, ValidationError>
│   └── same steps as validate<Operation>Input
├── validate<Effect>(plain) → Result<<Effect>Input, ValidationError>   [v2.2]
│   └── same steps as validate<Operation>Input
├── fromEvent(type, version, payload, ctx) → Result<PlainObject, ValidationError>
│   └── withSpan("schema.<f>.fromEvent", ctx, INTERNAL, fn)            [trace][kernel]
│       ├── ensureKnownType(type)                                      [error]
│       ├── ensureSupportedVersion(type, version)                      [error]
│       ├── upcastToCurrent(type, version, payload)
│       │   └── addSpanEvent(span, "event.upcast", {from, to})         [trace][kernel]
│       └── (error path)
│           └── invalidInput(fieldErrors)                              [error][kernel]
├── toApi<Entity>(entity) → PublicShape
└── toEvent<Event>(entity, ctx) → EventPayload                         [v2.2]

private
├── field checks
│   ├── checkRequiredFields(plain, spec) → FieldError[]
│   ├── checkFieldTypes(plain, spec) → FieldError[]
│   ├── checkFieldRanges(plain, spec) → FieldError[]
│   ├── checkFieldEnums(plain, spec) → FieldError[]
│   ├── checkFieldLengths(plain, spec) → FieldError[]
│   └── collectFieldErrors(lists) → FieldError[]
├── normalization
│   ├── normalize<Operation>Input(plain) → PlainObject
│   ├── trimStrings(plain) → PlainObject
│   └── normalizeUnits(plain) → PlainObject
├── construction
│   ├── to<Operation>Input(plain) → <Operation>Input
│   └── to<ExternalEvent>Input(plain) → <ExternalEvent>Input
├── versioning
│   ├── ensureKnownType(type) → Result
│   ├── ensureSupportedVersion(type, version) → Result
│   ├── upcastToCurrent(type, version, payload) → PlainObject
│   ├── upcast<Event>V1ToV2(payload) → PlainObject
│   └── upcast<Event>V2ToV3(payload) → PlainObject
├── public shape
│   ├── pickPublicFields(entity) → map
│   └── formatPublicValues(map) → PublicShape
└── event shape
    ├── pickEventFields(entity) → map
    └── attachEventMetadata(map, version, ctx) → EventPayload
        └── injectTraceContext(payload, ctx.span)                      [trace][kernel]
```

---

## 4. Service

`service/<f>.service` is the domain orchestrator. It never performs input or output itself; it coordinates rules, the state machine, the workflow, and ports, inside a unit of work. The contract's Invariant B allows one service file per sub-domain responsibility; within each file, public functions take one of five shapes.

- **S1 Command:** writes to the feature's own entity.
- **S2 Query:** reads, never writes.
- **S3 Reaction:** reacts to another domain's event.
- **S4 Effect:** calls a dependency after commit and feeds the outcome back as a command.
- **S5 Process:** advances a multi-step saga.

```mermaid
flowchart TD
    subgraph S1["S1 Command"]
        A1["Check idempotency"] --> A2["Load entity"]
        A2 --> A3["Authorize"]
        A3 --> A4["Transition (machine)"]
        A4 --> A5["Evaluate policy (rules)"]
        A5 --> A6["Apply change"]
        A6 --> A7["Save if version matches"]
        A7 --> A8["Enqueue event and effect"]
        A8 --> A9["Record idempotency"]
    end
    A7 -- "conflict" --> A2
```

### 4.1 File structure

```
service/<f>.service
├── header
│   └── Blueprint for every public function, grouped by shape:
│       S1 command, S2 query, S3 reaction, S4 effect, S5 process.
├── imports
│   ├── kernel
│   │   ├── withSpan
│   │   ├── ensureDeadline
│   │   ├── setSpanAttributes
│   │   ├── addSpanEvent
│   │   ├── mapPortError
│   │   ├── retryTransaction
│   │   ├── checkIdempotency
│   │   ├── hashInput
│   │   ├── withIdempotencyKey
│   │   ├── logWarn
│   │   ├── incrementCounter
│   │   ├── isEnabled
│   │   └── domain error constructors
│   ├── contracts
│   │   ├── <f>.types
│   │   └── <f>.schema (event shapes only)
│   ├── domain
│   │   ├── <f>.rules
│   │   ├── <f>.machine
│   │   └── <f>.workflow
│   └── ports
│       ├── <f>.repository.port
│       ├── <f>.<dependency>.port
│       └── <f>.<otherF>.port
├── constants
│   ├── SPAN_PREFIX = "service.<f>"
│   ├── TRANSACTION_RETRY_POLICY
│   ├── MAX_PAGE_SIZE
│   ├── FILTER_ALLOWLIST
│   └── SORT_ALLOWLIST
├── local types
│   ├── <Operation>PolicyCtx
│   ├── EffectOutcome
│   └── StepOutcome
├── dependencies
│   ├── repository: <f>.repository.port
│   ├── dependencyPort: <f>.<dependency>.port
│   ├── otherFeaturePort: <f>.<otherF>.port
│   ├── unitOfWork: UnitOfWork                                         [kernel]
│   ├── idempotency: IdempotencyStore                                  [kernel][v2.2]
│   ├── rules: <f>.rules
│   ├── machine: <f>.machine
│   ├── workflow: <f>.workflow
│   └── flags: FeatureFlags                                            [kernel]
└── exports
    └── <F>Service
```

### 4.2 Public functions

```
public
├── S1 command
│   ├── create<Entity>(input, ctx) → Result<<Entity>, DomainError>
│   └── <operation>(input, ctx) → Result<<Entity>, DomainError>
├── S2 query
│   ├── get<Entity>(input, ctx) → Result<<Entity>, DomainError>
│   └── list<Entities>(input, ctx) → Result<Page<<Entity>>, DomainError>
├── S3 reaction
│   └── on<ExternalEvent>(input, ctx) → Result<void, DomainError>
├── S4 effect
│   └── run<Effect>(effect, ctx) → Result<void, DomainError>           [v2.2]
├── S5 process
│   ├── start<Process>(input, ctx) → Result<<Process>, DomainError>
│   └── advance<Process>(outcome, ctx) → Result<<Process>, DomainError>
└── dry run
    └── plan<Operation>(input, ctx) → Result<Plan, DomainError>        (CLI, no writes)
```

### 4.3 The common frame

Every public function in the service runs inside the same frame, whatever its shape.

```
<anyPublicFunction>(input, ctx) → Result
└── withSpan(SPAN_PREFIX + ".<name>", ctx, INTERNAL, fn)               [trace][kernel]
    ├── ensureDeadline(ctx)                                            [error][kernel]
    ├── setSpanAttributes(span, {operation, entity.id})                [trace][kernel]
    ├── <shape-specific core>
    └── (error path)
        └── mapPortError(err)                                          [error][kernel]
```

### 4.4 S1: Command

```
<operation>(input, ctx) → Result<<Entity>, DomainError>
├── checkIdempotency(idempotency, key, hashInput(input), span)         [kernel][v2.2]
├── (error path)
│   └── idempotencyConflict()                                          [error][kernel]
└── retryTransaction(run<Operation>Transaction, ctx, span, policy)     [kernel]
    └── run<Operation>Transaction(input, ctx, span) → Result
        └── unitOfWork.run(tx, fn)                                     [kernel]
            ├── load<Entity>(id, tx, span)
            ├── authorize<Operation>(principal, entity, ctx)
            ├── transition<Entity>(entity, <TRANSITION>, ctx)
            ├── evaluate<Operation>Policy(entity, input, ctx)
            ├── apply<Operation>(entity, input, nextState)
            ├── save<Entity>(updated, entity.version, tx, span)
            ├── enqueue<Event>(updated, ctx, tx, span)                 [v2.2]
            ├── enqueue<Effect>(updated, ctx, tx, span)                [v2.2]
            └── recordIdempotency(key, input, updated, tx)             [v2.2]

create<Entity>(input, ctx) → Result<<Entity>, DomainError>
└── same as <operation>, with these steps replacing load and transition
    ├── ensure<Entity>NotExists(id, tx)
    ├── initial<Entity>(input, now)
    └── insert<Entity>(entity, tx, span)
```

### 4.5 S2: Query

```
get<Entity>(input, ctx) → Result<<Entity>, DomainError>
├── load<Entity>(id, none, span)                                       (cache-backed adapter)
└── authorizeRead(principal, entity, ctx)

list<Entities>(input, ctx) → Result<Page<<Entity>>, DomainError>
├── scopeQuery(input, tenant, principal)
├── applyFilterAllowlist(query)
├── applySortAllowlist(query)
├── clampPageSize(query, MAX_PAGE_SIZE)
├── decodeCursor(query.cursor)
├── find<Entities>(query, span)
└── encodeCursor(page)
```

No unit of work, no idempotency, and no outbox: a query never writes. Pagination follows D3 (keyset pagination), and reads may use a replica according to D2.

### 4.6 S3: Reaction

```
on<ExternalEvent>(input, ctx) → Result<void, DomainError>
├── checkIdempotency(idempotency, eventId, hashInput(input), span)     [kernel][v2.2]
└── retryTransaction(react<ExternalEvent>, ctx, span, policy)          [kernel]
    └── react<ExternalEvent>(input, ctx, span) → Result
        └── unitOfWork.run(tx, fn)                                     [kernel]
            ├── load<Entity>ForEvent(input, tx, span)
            ├── transition<Entity>(entity, <TRANSITION>, ctx)
            ├── evaluate<ExternalEvent>Policy(entity, input, ctx)
            ├── apply<ExternalEvent>(entity, input, nextState)
            ├── save<Entity>(updated, entity.version, tx, span)
            ├── enqueue<Event>(updated, ctx, tx, span)                 [v2.2]
            ├── recordIdempotency(eventId, input, ok, tx)              [v2.2]
            └── (error path)
                └── markRejectionAsOutcome(result, span)
```

A reaction never calls another domain synchronously. It uses the data in the event or a local copy.

### 4.7 S4 Effect and S5 Process

```
run<Effect>(effect, ctx) → Result<void, DomainError>                   [v2.2]
├── withIdempotencyKey(ctx, effect.effectId)                           [kernel]
├── call<Dependency><Action>(effect, ctx, span)
├── classifyEffectOutcome(result)
├── on<Effect>Succeeded(effect, output, ctx)                           (S1 structure)
├── (error path)
│   ├── dependencyUnavailable(retryAfter)                              [error][kernel]
│   ├── on<Effect>Failed(effect, reason, ctx)                          (S1 structure)
│   ├── logWarn(ctx, "effect failed", {type})                          [log][kernel]
│   └── incrementCounter("effects.failed", {type})                     [metric][kernel]
└── incrementCounter("effects.completed", {type})                      [metric][kernel]

start<Process>(input, ctx) → Result<<Process>, DomainError>
└── unitOfWork.run(tx, fn)                                             [kernel]
    ├── initial<Process>(input, now)
    ├── insert<Process>(process, tx)
    ├── firstStep(process)
    └── enqueueStepEffect(process, step, ctx, tx, span)                [v2.2]

advance<Process>(outcome, ctx) → Result<<Process>, DomainError>
└── retryTransaction(advance<Process>Transaction, ctx, span, policy)   [kernel]
    └── unitOfWork.run(tx, fn)                                         [kernel]
        ├── load<Process>(processId, tx)
        ├── ensureStepMatches(process, outcome.stepId)
        ├── nextStep(process, outcome)
        ├── save<Process>Progress(process, next, tx)
        ├── enqueueStepEffect(process, next, ctx, tx, span)            [v2.2]
        ├── complete<Process>(process, tx)
        ├── enqueue<Process>Completed(process, ctx, tx)                [v2.2]
        ├── mark<Process>Compensating(process, tx)
        └── enqueueCompensations(process, completedSteps, ctx, tx)     [v2.2]
```

An effect never changes the entity directly. Its outcome re-enters the service as a new command, so every state change goes through the same validation, versioning, and outbox steps.

### 4.8 Private functions, grouped by purpose

```
private
├── loading
│   ├── load<Entity>(id, tx, span) → Result<<Entity>, NotFound>
│   │   ├── repository.get(id, tx)                                     [cross]
│   │   └── addSpanEvent(span, "entity.loaded", {version})             [trace][kernel]
│   ├── load<Entity>ForEvent(input, tx, span) → Result<<Entity>>
│   ├── load<Process>(processId, tx) → Result<<Process>>
│   └── find<Entities>(query, span) → Result<Page<<Entity>>>
│       ├── repository.find(query)                                     [cross]
│       └── setSpanAttributes(span, {result.count})                    [trace][kernel]
├── authorization
│   ├── authorize<Operation>(principal, entity, ctx) → Result
│   └── authorizeRead(principal, entity, ctx) → Result
│       ├── rules.evaluate(authorizeTable, ruleCtx, ctx)               [cross]
│       └── (error path)
│           └── notFound("not_visible")                                [error][kernel]
├── lifecycle
│   └── transition<Entity>(entity, transition, ctx) → Result<State>
│       ├── machine.transition(status, transition, guardCtx)           [cross]
│       └── (error path)
│           └── businessRule("<operation>_not_allowed")                [error][kernel]
├── policy
│   ├── evaluate<Operation>Policy(entity, input, ctx) → Result
│   └── evaluate<ExternalEvent>Policy(entity, input, ctx) → Result
│       ├── rules.evaluate(policyTable, ruleCtx, ctx)                  [cross]
│       └── (error path)
│           └── businessRule(decision.code)                            [error][kernel]
├── computation (pure)
│   ├── apply<Operation>(entity, input, nextState) → <Entity>
│   ├── apply<ExternalEvent>(entity, input, nextState) → <Entity>
│   ├── initial<Entity>(input, now) → <Entity>
│   └── initial<Process>(input, now) → <Process>
├── persistence
│   ├── save<Entity>(updated, expectedVersion, tx, span) → Result
│   │   ├── repository.saveIfVersion(updated, expectedVersion, tx)     [cross][v2.2]
│   │   ├── addSpanEvent(span, "entity.saved", {version})              [trace][kernel]
│   │   └── (error path)
│   │       └── conflict()                                             [error][kernel]
│   ├── insert<Entity>(entity, tx, span) → Result
│   │   └── repository.insert(entity, tx)                              [cross]
│   ├── ensure<Entity>NotExists(id, tx) → Result
│   │   ├── repository.exists(id, tx)                                  [cross]
│   │   └── (error path)
│   │       └── conflict()                                             [error][kernel]
│   ├── insert<Process>(process, tx) → Result
│   ├── save<Process>Progress(process, next, tx) → Result
│   ├── complete<Process>(process, tx) → Result
│   └── mark<Process>Compensating(process, tx) → Result
├── messaging                                                          [v2.2]
│   ├── enqueue<Event>(entity, ctx, tx, span) → void
│   │   ├── schema.toEvent<Event>(entity, ctx)                         [cross]
│   │   ├── tx.outbox.add(event)                                       [kernel]
│   │   └── addSpanEvent(span, "event.enqueued", {type})               [trace][kernel]
│   ├── enqueue<Effect>(entity, ctx, tx, span) → void
│   │   ├── build<Effect>(entity, ctx) → Effect
│   │   ├── tx.outbox.add(effect)                                      [kernel]
│   │   └── addSpanEvent(span, "effect.enqueued", {type})              [trace][kernel]
│   ├── enqueueStepEffect(process, step, ctx, tx, span) → void
│   ├── enqueue<Process>Completed(process, ctx, tx) → void
│   └── enqueueCompensations(process, steps, ctx, tx) → void
├── idempotency                                                        [v2.2]
│   └── recordIdempotency(key, input, result, tx) → void
│       └── tx.idempotency.record(key, hashInput(input), result)       [kernel]
├── integration
│   ├── call<Dependency><Action>(effect, ctx, span) → Result
│   │   ├── build<Action>Request(effect) → <Action>Input
│   │   ├── dependencyPort.<action>(request, ctx)                      [cross]
│   │   └── addSpanEvent(span, "dependency.called", {outcome})         [trace][kernel]
│   ├── call<OtherF><Operation>(input, ctx, span) → Result
│   │   └── otherFeaturePort.<operation>(input, ctx)                   [cross]
│   └── classifyEffectOutcome(result) → Succeeded | Retryable | Failed [error]
├── process
│   ├── firstStep(process) → Step
│   │   └── workflow.first(process.definition)                         [cross]
│   ├── nextStep(process, outcome) → Next | Done | Compensate
│   │   └── workflow.next(process.state, outcome)                      [cross]
│   ├── ensureStepMatches(process, stepId) → Result                    [error]
│   └── completedSteps(process) → Step[]
├── querying
│   ├── scopeQuery(input, tenant, principal) → Query
│   ├── applyFilterAllowlist(query) → Result<Query>                    [error]
│   ├── applySortAllowlist(query) → Result<Query>                      [error]
│   ├── clampPageSize(query, max) → Query
│   ├── decodeCursor(cursor) → Result<Cursor>                          [error]
│   └── encodeCursor(page) → string
└── outcomes
    └── markRejectionAsOutcome(result, span) → Result
        └── addSpanEvent(span, "reaction.rejected", {code})            [trace][kernel]
```

---

## 5. Rules

`domain/rules/<f>.rules` holds business decisions as data. Each table is a list of rows, each with a priority, a condition, and an outcome. Evaluation is deterministic: rows are sorted by priority, any matching deny wins (deny-override), and if nothing matches the answer is deny (closed by default). Rules read time only from the context, never from a clock, so every decision can be tested exactly.

**File structure**

```
domain/rules/<f>.rules
├── header
│   └── Decision tables as data; priority order; deny-override;
│       closed by default.
├── imports
│   └── kernel
│       ├── withSpan
│       ├── setSpanAttributes
│       └── recordErrorOnce
├── constants
│   ├── authorizeTable
│   ├── <operation>PolicyTable
│   └── eligibilityTable
│       └── each row: {id, priority, when: predicate, then: Allow | Deny(code)}
├── local types
│   ├── Row
│   ├── Decision
│   ├── AuthorizeCtx
│   ├── PolicyCtx
│   └── EligibilityCtx
├── dependencies
│   └── none
└── exports
    ├── evaluate
    ├── authorizeTable
    ├── <operation>PolicyTable
    └── eligibilityTable
```

**Function structure**

```
public
└── evaluate(table, ruleCtx, ctx) → Decision
    └── withSpan("rules.<f>.<table>", ctx, INTERNAL, fn)               [trace][kernel]
        ├── sortByPriority(rows)
        ├── matchRows(rows, ruleCtx)
        ├── resolveDecision(matches)
        ├── setSpanAttributes(span, {rule.id, decision})               [trace][kernel]
        └── (error path, contract Rule 9)
            ├── recordErrorOnce(span, thrown)                          [trace][error][kernel]
            └── denyOnError()

private
├── engine
│   ├── sortByPriority(rows) → Row[]
│   ├── matchRows(rows, ruleCtx) → Row[]
│   ├── resolveDecision(matches) → Decision
│   ├── defaultDecision() → Deny("no_matching_rule")
│   └── denyOnError() → Deny("rule_error")
└── predicates (pure)
    ├── isOwner(ruleCtx) → bool
    ├── hasScope(ruleCtx, scope) → bool
    ├── isSameTenant(ruleCtx) → bool
    ├── isWithin<Window>(ruleCtx) → bool
    └── is<Condition>(ruleCtx) → bool
```

---

## 6. Ports

Ports are the outbound contracts the service depends on. They are interfaces only, with no implementation, and every method returns a `Result`. Methods that make calls on behalf of a request take the request context, so that deadlines, traces, and idempotency keys travel with the call.

**File structure** (the same for every port file)

```
infrastructure/ports/<f>.<kind>.port
├── header
│   └── Outbound contract: every method returns a Result and declares
│       the errors it can produce.
├── imports
│   ├── kernel/errors
│   │   ├── Result
│   │   ├── PortError
│   │   ├── Conflict
│   │   └── NotFound
│   └── contracts
│       └── <f>.types
├── constants
│   └── none
├── local types
│   └── query and value types used by the port
├── dependencies
│   └── none
└── exports
    └── <F><Kind>Port
```

**Function structure** (the interface of each of the six ports)

```
P1  <f>.repository.port                     system of record for <Entity>
├── get(id, tx?) → Result<<Entity>, NotFound | PortError>
├── find(query, tx?) → Result<Page<<Entity>>, PortError>
├── exists(id, tx?) → Result<bool, PortError>
├── insert(entity, tx) → Result<<Entity>, Conflict | PortError>
├── save(entity, tx?) → Result<<Entity>, PortError>
├── saveIfVersion(entity, expectedVersion, tx) → Result<<Entity>, Conflict | PortError>   [v2.2]
└── remove(id, tx?) → Result<void, PortError>

P2  <f>.cache.port                          read acceleration only
├── get(key) → Result<Value | Miss, PortError>
├── set(key, value, ttl) → Result<void, PortError>
└── delete(key) → Result<void, PortError>

P3  <f>.<dependency>.port                   an external system
└── <action>(input, ctx) → Result<<Action>Output, PortError>

P4  <f>.storage.port                        files and binary objects
├── issueUploadUrl(key, limits, ttl) → Result<SignedUrl, PortError>
├── issueDownloadUrl(key, ttl) → Result<SignedUrl, PortError>
├── head(key) → Result<ObjectInfo, NotFound | PortError>
└── delete(key) → Result<void, PortError>

P5  <f>.search.port                         search or vector index (eventually consistent)
├── upsertIfNewer(document, version) → Result<void, PortError>
├── remove(id) → Result<void, PortError>
└── query(q, tenant) → Result<SearchHit[], PortError>

P6  <f>.<otherF>.port                       another feature in the same system
└── <operation>(input, ctx) → Result<<Operation>Output, PortError>
```

P6 is how one feature depends on another without importing it. The dependency is declared in `context.yml`, can be replaced by an in-memory fake in tests, and can be pointed at a network adapter later without changing the service.

---

## 7. Adapters

Adapters implement ports and perform the actual input and output. Each one converts raw responses into domain types (the anti-corruption layer) and converts raw failures into `PortError`. They are the only place where driver, network, and client library exceptions are expected.

### 7.1 The adapter factory

Every adapter file exports one factory. The factory builds the raw adapter and wraps it in the pipeline that fits its kind, from [Design Patterns, Section 3.2](README-3-design-patterns.md#32-composition-pipelines). Adapter authors never compose decorators by hand.

```
create<F><Impl><Kind>Adapter(dependencies, config) → Port
├── new <F><Impl><Kind>Adapter(dependencies)
└── one of
    ├── composeReadPipeline(raw, config)                               [kernel]
    ├── composeWritePipeline(raw, config)                              [kernel]
    └── composeTransactionalPipeline(raw, config)                      [kernel]
```

The six adapters, one per port:

- **A1 Database:** `<f>.<db>.repository.adapter`, implements P1
- **A2 In-memory:** `<f>.memory.repository.adapter`, implements P1 for tests and local runs
- **A3 Cache:** `<f>.<cache>.cache.adapter`, implements P2
- **A4 External system:** `<f>.<dependency>.adapter`, implements P3
- **A5 Storage and search:** `<f>.<store>.storage.adapter` and `<f>.<engine>.search.adapter`, implement P4 and P5
- **A6 Cross-feature:** `<f>.<otherF>.internal.adapter`, implements P6

### 7.2 A1: Database adapter

Reads outside a transaction use the read pipeline. Everything inside a transaction uses the transactional pipeline, with a timeout only. Writes always happen inside a transaction, so they are never retried or circuit-broken per statement; the service retries the whole unit of work instead. Connection pooling follows D1, replica selection follows D2, and pagination follows D3.

**File structure**

```
infrastructure/adapters/<f>.<db>.repository.adapter
├── header
│   └── Persistence for <Entity> using FLOW_* queries only;
│       maps driver errors to PortError.
├── imports
│   ├── kernel
│   │   ├── tryCatch
│   │   ├── retryablePortError
│   │   ├── permanentPortError
│   │   ├── conflict
│   │   ├── notFound
│   │   ├── setSpanAttributes
│   │   ├── logWarn
│   │   ├── incrementCounter
│   │   ├── composeReadPipeline
│   │   └── composeTransactionalPipeline
│   ├── ports
│   │   └── <f>.repository.port
│   ├── queries
│   │   └── <f>.sql.queries
│   └── external
│       └── database driver
├── constants
│   ├── STATEMENT_TIMEOUT
│   ├── POOL_BULKHEAD_SIZE
│   ├── BREAKER_CONFIG
│   └── READ_RETRY_POLICY
├── local types
│   ├── Row
│   └── QueryParams
├── dependencies
│   └── connectionPool
└── exports
    └── create<F><Db>RepositoryAdapter
```

**Function structure**

```
public
├── create<F><Db>RepositoryAdapter(pool, config) → <F>RepositoryPort
│   ├── reads outside a transaction  → composeReadPipeline(raw, config)            [kernel]
│   └── everything in a transaction  → composeTransactionalPipeline(raw, config)   [kernel]
├── get(id, tx) → Result<<Entity>, NotFound | PortError>
│   └── tryCatch(fn, mapDbError)                                       [error][kernel]
│       ├── executeQuery(FLOW_SELECT_<ENTITY>_BY_ID, [id], tx)
│       ├── (error path)
│       │   └── notFound("<entity>")                                   [error][kernel]
│       └── mapRowTo<Entity>(row)
├── find(query, tx) → Result<Page<<Entity>>, PortError>
│   └── tryCatch(fn, mapDbError)                                       [error][kernel]
│       ├── buildFindParams(query)
│       ├── executeQuery(flow, params, tx)
│       ├── mapRowsTo<Entities>(rows)
│       └── buildNextCursor(rows, pageSize)
├── exists(id, tx) → Result<bool, PortError>
├── insert(entity, tx) → Result<<Entity>, Conflict | PortError>
│   └── tryCatch(fn, mapDbError)                                       [error][kernel]
│       ├── map<Entity>ToParams(entity)
│       └── executeCommand(FLOW_INSERT_<ENTITY>, params, tx)
├── saveIfVersion(entity, expectedVersion, tx) → Result<<Entity>, Conflict | PortError>   [v2.2]
│   └── tryCatch(fn, mapDbError)                                       [error][kernel]
│       ├── map<Entity>ToParams(entity)
│       ├── executeCommand(FLOW_UPDATE_<ENTITY>_IF_VERSION, params, tx)
│       └── (error path)
│           └── conflict()                                             [error][kernel]
├── save(entity, tx) → Result<<Entity>, PortError>
└── remove(id, tx) → Result<void, PortError>

private
├── execution
│   ├── executeQuery(flow, params, tx) → Row[]
│   ├── executeCommand(flow, params, tx) → affectedRows
│   ├── connectionFor(tx) → Connection
│   └── setSpanAttributes(span, {db.operation, db.rows})               [trace][kernel]
├── mapping
│   ├── mapRowTo<Entity>(row) → <Entity>
│   ├── mapRowsTo<Entities>(rows) → <Entity>[]
│   ├── map<Entity>ToParams(entity) → params
│   ├── buildFindParams(query) → {flow, params}
│   └── buildNextCursor(rows, pageSize) → Cursor | none
└── errors
    └── mapDbError(thrown) → PortError                                 [error]
        ├── isConnectionError(thrown) → bool
        ├── isTimeout(thrown) → bool
        ├── isSerializationFailure(thrown) → bool
        ├── isUniqueViolation(thrown) → bool
        ├── retryablePortError(code, cause)                            [error][kernel]
        ├── permanentPortError(code, cause)                            [error][kernel]
        ├── logWarn(ctx, "database error", {code, retryable})          [log][kernel]
        └── incrementCounter("adapter.db.errors", {code})              [metric][kernel]
```

### 7.3 A2: In-memory adapter

Implements the same port with an in-memory store, for tests and local runs. It must pass the same storage test kit as A1, including the conflict behavior of `saveIfVersion`; otherwise tests that use it prove nothing.

**File structure**

```
infrastructure/adapters/<f>.memory.repository.adapter
├── header
│   └── In-memory implementation with the same behavior and test kit as A1.
├── imports
│   ├── kernel/errors
│   │   ├── notFound
│   │   └── conflict
│   ├── ports
│   │   └── <f>.repository.port
│   └── contracts
│       └── <f>.types
├── constants
│   └── none
├── local types
│   └── Entry = {entity, version}
├── dependencies
│   └── none (owns its store)
└── exports
    └── create<F>MemoryRepositoryAdapter
```

**Function structure**

```
public
├── create<F>MemoryRepositoryAdapter() → <F>RepositoryPort
├── get(id, tx) → Result<<Entity>, NotFound>
│   ├── readFrom(source, id)
│   ├── (error path)
│   │   └── notFound("<entity>")                                       [error][kernel]
│   └── copyOf(entity)
├── find(query, tx) → Result<Page<<Entity>>>
│   ├── filterEntities(values, query)
│   ├── sortEntities(list, sort)
│   └── paginate(list, cursor, pageSize)
├── exists(id, tx) → Result<bool>
├── insert(entity, tx) → Result<<Entity>, Conflict>
│   ├── existsIn(source, id)
│   ├── (error path)
│   │   └── conflict()                                                 [error][kernel]
│   └── writeTo(tx, entity)
├── save(entity, tx) → Result<<Entity>>
├── saveIfVersion(entity, version, tx) → Result<<Entity>, Conflict>
│   ├── currentVersion(source, id)
│   ├── (error path)
│   │   └── conflict()                                                 [error][kernel]
│   └── writeTo(tx, entity)
├── remove(id, tx) → Result<void>
├── beginTransaction() → Tx
├── commitTransaction(tx) → void
└── rollbackTransaction(tx) → void

private
├── storage
│   ├── readFrom(source, id) → Entry | none
│   ├── writeTo(tx, entity) → void
│   ├── existsIn(source, id) → bool
│   ├── currentVersion(source, id) → int
│   └── copyOf(entity) → <Entity>
└── querying
    ├── filterEntities(values, query) → <Entity>[]
    ├── sortEntities(list, sort) → <Entity>[]
    └── paginate(list, cursor, pageSize) → Page
```

### 7.4 A3: Cache adapter

The cache fails open: if it is unavailable, the read is treated as a miss and goes to the source. It has a short timeout and a circuit breaker, and no retry, because a slow cache must never make a read slower than going directly to the database.

**File structure**

```
infrastructure/adapters/<f>.<cache>.cache.adapter
├── header
│   └── Cache access that fails open, with TTL jitter and tenant-scoped keys.
├── imports
│   ├── kernel
│   │   ├── tryCatch
│   │   ├── withTracing
│   │   ├── withCircuitBreaker
│   │   ├── withTimeout
│   │   ├── jitteredTtl
│   │   ├── setSpanAttributes
│   │   ├── logWarn
│   │   └── incrementCounter
│   ├── ports
│   │   └── <f>.cache.port
│   └── external
│       └── cache client
├── constants
│   ├── CACHE_TIMEOUT (short)
│   ├── BREAKER_CONFIG
│   └── KEY_FORMAT
├── local types
│   └── CacheEntry
├── dependencies
│   └── cacheClient
└── exports
    └── create<F><Cache>CacheAdapter
```

**Function structure**

```
public
├── create<F><Cache>CacheAdapter(client, config) → <F>CachePort
│   └── withTracing → withCircuitBreaker → withTimeout → raw           [kernel]
├── get(key) → Result<Value | Miss, PortError>
│   ├── buildCacheKey(key, tenant, schemaVersion)
│   ├── tryCatch(executeGet(cacheKey), onCacheFailure)                 [error][kernel]
│   ├── deserializeValue(bytes)
│   ├── setSpanAttributes(span, {cache.hit})                           [trace][kernel]
│   └── incrementCounter("cache.lookups", {hit})                       [metric][kernel]
├── set(key, value, ttl) → Result<void, PortError>
│   ├── serializeValue(value)
│   ├── jitteredTtl(ttl)                                               [kernel]
│   └── tryCatch(executeSet(cacheKey, bytes, ttl), onCacheFailure)     [error][kernel]
└── delete(key) → Result<void, PortError>
    └── tryCatch(executeDelete(cacheKey), onCacheFailure)              [error][kernel]

private
├── keys
│   └── buildCacheKey(key, tenant, schemaVersion) → string
├── encoding
│   ├── serializeValue(value) → bytes
│   └── deserializeValue(bytes) → Value
├── execution
│   ├── executeGet(cacheKey) → bytes | none
│   ├── executeSet(cacheKey, bytes, ttl) → void
│   └── executeDelete(cacheKey) → void
└── failure
    └── onCacheFailure(thrown) → Miss
        ├── logWarn(ctx, "cache unavailable", fields)                  [log][kernel]
        └── incrementCounter("cache.failures", attrs)                  [metric][kernel]
```

### 7.5 A4: External system adapter

The adapter with the full resilience pipeline. It propagates the trace, idempotency key, deadline, and correlation id to the dependency, translates the dependency's schema into domain types, and classifies every failure as retryable or permanent. Network behavior follows the [Networking Patterns guide](README-6-networking-patterns.md): discovery (N1), load balancing (N2), connection reuse (N5), context headers (N6), and egress control (N7).

**File structure**

```
infrastructure/adapters/<f>.<dependency>.adapter
├── header
│   └── Call <Dependency>, propagate request context, map responses,
│       and apply the full resilience pipeline.
├── imports
│   ├── kernel
│   │   ├── composeReadPipeline
│   │   ├── composeWritePipeline
│   │   ├── withClientRateLimit
│   │   ├── withFallback
│   │   ├── injectTraceContext
│   │   ├── effectiveTimeout
│   │   ├── tryCatch
│   │   ├── retryablePortError
│   │   ├── permanentPortError
│   │   ├── setSpanAttributes
│   │   ├── logWarn
│   │   └── incrementCounter
│   ├── ports
│   │   └── <f>.<dependency>.port
│   └── external
│       └── HTTP or RPC client
├── constants
│   ├── TIMEOUT
│   ├── RETRY_POLICY
│   ├── RETRY_BUDGET
│   ├── BREAKER_CONFIG
│   ├── BULKHEAD_SIZE
│   ├── CLIENT_RATE_LIMIT
│   └── PEER_SERVICE
├── local types
│   ├── ExternalRequest
│   └── ExternalResponse
├── dependencies
│   ├── client
│   ├── credentials
│   └── fallbackSource (optional)
└── exports
    └── create<F><Dependency>Adapter
```

**Function structure**

```
public
├── create<F><Dependency>Adapter(client, config) → <F><Dependency>Port
│   ├── withClientRateLimit(raw, CLIENT_RATE_LIMIT)                    [kernel]
│   ├── read actions  → composeReadPipeline(limited, config)           [kernel]
│   │                   plus withFallback(port, fallbackFn, when)      [kernel]
│   └── write actions → composeWritePipeline(limited, config)          [kernel]
│                       (retries only when an idempotency key is present)
└── <action>(input, ctx) → Result<<Action>Output, PortError>
    ├── build<Action>Request(input)
    ├── attachOutboundHeaders(request, ctx)
    ├── tryCatch(sendRequest(request, effectiveTimeout(TIMEOUT, ctx)), mapTransportError)   [error][kernel]
    ├── setSpanAttributes(span, {http.status, peer.service})           [trace][kernel]
    └── map<Action>Response(response)

private
├── request
│   ├── build<Action>Request(input) → ExternalRequest
│   └── attachOutboundHeaders(request, ctx) → ExternalRequest
│       ├── injectTraceContext(headers, span)                          [trace][kernel]
│       ├── setIdempotencyHeader(headers, ctx.idempotencyKey)
│       ├── setDeadlineHeader(headers, ctx.deadline)
│       ├── setCorrelationHeader(headers, ctx.correlationId)
│       └── setServiceAuth(headers, credentials)
├── transport
│   └── sendRequest(request, timeout) → ExternalResponse
├── response
│   └── map<Action>Response(response) → Result<<Action>Output, PortError>
│       ├── isSuccess(response) → bool
│       ├── toDomain<Action>Output(body) → <Action>Output
│       └── (error path)
│           ├── isClientError(response)     → permanent (400, 401, 403, 404, 422)
│           ├── isConflict(response)        → retryable (409)
│           ├── isRateLimited(response)     → retryable (429)
│           ├── extractRetryAfter(response) → Duration
│           ├── isServerError(response)     → retryable (5xx)
│           ├── retryablePortError(code, cause, retryAfter)            [error][kernel]
│           └── permanentPortError(code, cause)                        [error][kernel]
├── errors
│   └── mapTransportError(thrown) → PortError                          [error]
│       ├── logWarn(ctx, "<dependency> call failed", fields)           [log][kernel]
│       └── incrementCounter("adapter.<dependency>.errors", {code})    [metric][kernel]
└── fallback
    └── fallback<Action>(err, input) → Result                          (only if defined)
```

### 7.6 A5: Storage and search adapters

**File structure: storage adapter**

```
infrastructure/adapters/<f>.<store>.storage.adapter
├── header
│   └── Signed URLs and object metadata with tenant-scoped keys;
│       deletes are idempotent.
├── imports
│   ├── kernel
│   │   ├── composeReadPipeline
│   │   ├── tryCatch
│   │   ├── retryablePortError
│   │   └── permanentPortError
│   ├── ports
│   │   └── <f>.storage.port
│   └── external
│       └── storage client
├── constants
│   ├── URL_TTL_MAX
│   ├── KEY_PREFIX_FORMAT
│   ├── TIMEOUT
│   ├── BREAKER_CONFIG
│   └── RETRY_POLICY
├── local types
│   └── ObjectMeta
├── dependencies
│   └── storageClient
└── exports
    └── create<F><Store>StorageAdapter
```

**Function structure: storage adapter**

```
public
├── create<F><Store>StorageAdapter(client, config) → <F>StoragePort
├── issueUploadUrl(key, limits, ttl) → Result<SignedUrl, PortError>
│   ├── buildObjectKey(tenant, "<f>", key)
│   └── tryCatch(signUploadUrl(objectKey, limits, ttl), mapStorageError)   [error][kernel]
├── issueDownloadUrl(key, ttl) → Result<SignedUrl, PortError>
│   └── tryCatch(signDownloadUrl(objectKey, ttl), mapStorageError)     [error][kernel]
├── head(key) → Result<ObjectInfo, NotFound | PortError>
│   ├── tryCatch(executeHead(objectKey), mapStorageError)              [error][kernel]
│   └── mapObjectInfo(meta)
└── delete(key) → Result<void, PortError>
    └── tryCatch(executeDelete(objectKey), mapStorageError)            (missing object is ok)

private
├── buildObjectKey(tenant, feature, key) → string
├── signUploadUrl(objectKey, limits, ttl) → SignedUrl
├── signDownloadUrl(objectKey, ttl) → SignedUrl
├── executeHead(objectKey) → ObjectMeta
├── executeDelete(objectKey) → void
├── mapObjectInfo(meta) → ObjectInfo
└── mapStorageError(thrown) → PortError                                [error]
```

**File structure: search adapter**

```
infrastructure/adapters/<f>.<engine>.search.adapter
├── header
│   └── Eventually consistent index with version-guarded writes;
│       the tenant filter is always applied here.
├── imports
│   ├── kernel
│   │   ├── composeReadPipeline
│   │   ├── composeWritePipeline
│   │   ├── tryCatch
│   │   ├── retryablePortError
│   │   └── permanentPortError
│   ├── ports
│   │   └── <f>.search.port
│   └── external
│       └── search client
├── constants
│   ├── INDEX_ALIAS
│   ├── TIMEOUT
│   ├── BREAKER_CONFIG
│   └── RETRY_POLICY
├── local types
│   ├── IndexDoc
│   └── RawHits
├── dependencies
│   └── searchClient
└── exports
    └── create<F><Engine>SearchAdapter
```

**Function structure: search adapter**

```
public
├── create<F><Engine>SearchAdapter(client, config) → <F>SearchPort
├── upsertIfNewer(document, version) → Result<void, PortError>
│   ├── toSearchDocument(document, version)
│   └── tryCatch(executeConditionalUpsert(doc, version), mapSearchError)   [error][kernel]
├── remove(id) → Result<void, PortError>
│   └── tryCatch(executeDelete(id), mapSearchError)                    (missing document is ok)
└── query(q, tenant) → Result<SearchHit[], PortError>
    ├── addTenantFilter(q, tenant)
    ├── tryCatch(executeSearch(query), mapSearchError)                 [error][kernel]
    └── mapHits(rawHits)

private
├── toSearchDocument(document, version) → IndexDoc
├── executeConditionalUpsert(doc, version) → void
├── addTenantFilter(q, tenant) → SearchQuery
├── executeSearch(query) → RawHits
├── executeDelete(id) → void
├── mapHits(rawHits) → SearchHit[]
└── mapSearchError(thrown) → PortError                                 [error]
```

### 7.7 A6: Cross-feature adapter

Calls another feature through its public index, which leads to that feature's internal handler (H5). It translates inputs and outputs in both directions, so neither feature's types leak into the other. Because the call stays in the same process, there is no network to fail: no retry and no circuit breaker, only the deadline carried in the context.

**File structure**

```
infrastructure/adapters/<f>.<otherF>.internal.adapter
├── header
│   └── Call <otherF> through its index; translate inputs and outputs
│       in both directions.
├── imports
│   ├── other feature
│   │   └── <otherF>/index (public facade only)
│   ├── kernel/errors
│   │   ├── retryablePortError
│   │   └── permanentPortError
│   └── ports
│       └── <f>.<otherF>.port
├── constants
│   └── none
├── local types
│   └── none
├── dependencies
│   └── otherFeatureFacade
└── exports
    └── create<F><OtherF>InternalAdapter
```

**Function structure**

```
public
├── create<F><OtherF>InternalAdapter(otherFeatureFacade) → <F><OtherF>Port
└── <operation>(input, ctx) → Result<<Operation>Output, PortError>
    ├── to<OtherF><Operation>Input(input)
    ├── <otherF>.index.<operation>(otherInput, ctx)                    [cross]
    ├── from<OtherF><Operation>Output(output)
    └── (error path)
        └── mapOtherFeatureError(domainError)                          [error]

private
├── translation
│   ├── to<OtherF><Operation>Input(input) → <OtherF><Operation>Input
│   └── from<OtherF><Operation>Output(output) → <Operation>Output
└── errors
    └── mapOtherFeatureError(domainError) → PortError
        ├── notFound              → permanentPortError("not_found")    [error][kernel]
        ├── businessRule          → permanentPortError(code)           [error][kernel]
        ├── conflict              → retryablePortError("conflict")     [error][kernel]
        └── dependencyUnavailable, deadlineExceeded
                                  → retryablePortError(code)           [error][kernel]
```

Replacing A6 with `<f>.<otherF>.http.adapter`, which implements the same P6 port using the A4 structure and pipeline, is how the two features are split into separate deployments. The service does not change.

---

## 8. Cross-feature and cross-domain usage

Four kinds of call cross a boundary, and each has exactly one permitted path.

- **Within a feature:** direct calls, downward only, from handler to schema to service to rules, machine, and workflow, to ports, adapters, and queries.
- **Feature to kernel:** every layer imports the kernel directly; it is shared plumbing.
- **Feature to feature, when an answer is needed now:** the service calls its P6 port, the A6 adapter calls the other feature's index, and the other feature's internal handler (H5) calls its service. A service never imports another feature.
- **Domain to domain, when something happened:** the service enqueues an event in its outbox, the relay publishes it, and the other domain's event handler (H3) calls its reaction (S3). This path is always asynchronous.

```mermaid
flowchart LR
    subgraph FA["Feature A"]
        AS["A.service"] --> AP["A.otherF.port (P6)"]
        AP --> AA["A.otherF.internal.adapter (A6)"]
        AS --> AO["outbox"]
    end
    subgraph FB["Feature B"]
        BI["B.index"] --> BH["B.internal.handler (H5)"]
        BH --> BS["B.service"]
    end
    subgraph DC["Other domain"]
        CH["C.event.handler (H3)"] --> CS["C.service (S3)"]
    end
    AA --> BI
    AO --> RL["outbox relay"]
    RL --> LG["durable log"]
    LG --> CH
```

The trace continues across every path.

- **Within a request:** the middleware root span is the parent of the handler, service, rules, and adapter spans.
- **In-process between features:** `deriveChildContext` keeps the same trace id, deadline, and principal.
- **Asynchronously through the outbox:** the trace context is stored with the outbox row, carried in the envelope, and extracted by the receiving event handler.

---

## 9. Key rules and corrections

The rules that hold the structure together:

1. **A service never imports another feature.** It depends on a P6 port, which makes the dependency visible, testable, and replaceable.
2. **Handlers contain no business logic.** That is what lets five entry points behave identically.
3. **Rules, the state machine, and computation functions are pure.** They read time from the context and perform no input or output.
4. **Every write runs in a unit of work** with optimistic concurrency, an idempotency record, and outbox entries for its events and effects.
5. **Adapters never compose resilience decorators by hand.** They use one of the three kernel pipelines.
6. **One span per layer, one completion log per request, bounded metric labels.**
7. **Expected outcomes are results, not exceptions.** Exceptions are caught at layer boundaries and recorded once.
8. **Business rule rejections are outcomes.** They never open circuit breakers, never trigger retries, and are never dead-lettered.
9. **Every schema change is backward compatible at every step.** Breaking changes follow expand and contract (D4) and migration-safe release ordering (R7).
10. **Every release is gradual and reversible.** Canary analysis (R4), feature flags (R5), and automated rollback (R8) apply to every production change.
11. **Every file is described in two parts.** File structure for what it contains, function structure for what it does.

Two corrections compared with earlier versions of this structure:

- **Database writes are no longer retried by the adapter.** A retried statement inside a transaction may run on a connection whose transaction is already gone, breaking atomicity. A transient failure now aborts the transaction, and the service retries the entire unit of work with `retryTransaction`.
- **The cache adapter has no retry and fails open.** A slow or unavailable cache must never make a read slower than going directly to the database.

---

## 10. Open items

These items must be decided before this guide fully matches the Feature Structure Contract.

- **v2.2 amendments:** the outbox, idempotency store, versioned repository, extended request context, and the error-recording refinement to Rule 9. Every line marked `[v2.2]` depends on them.
- **Invariant C extension:** add `api/cli/v1/handlers/{f}.cli.handler` and `api/internal/v1/handlers/{f}.internal.handler` to the permitted multi-ingress layout.
- **Index change:** the feature `index` should export the internal handler (H5) rather than the raw service, so that calls from other features cannot bypass validation and authorization.
- **Resilience placement as a contract rule:** adopting [Design Patterns, Section 3](README-3-design-patterns.md#3-where-each-pattern-belongs) as a contract rule, so pattern placement is enforced rather than left to each adapter author.
- **Database and deployment standards:** decide which of D1 to D9 and R1 to R9 become mandatory platform standards, and which remain per-team choices.
- **Messaging, networking, and infrastructure standards:** decide which of K1 to K10, N1 to N10, and I1 to I9 the platform provides by default and which each team configures.
- **Library check (contract Rule 0):** before implementing the outbox relay, circuit breaker, rate limiter, or retry budget, confirm whether the stack already provides a production-grade implementation of each.

---

## 11. Related guides

1. **[Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **This guide: [Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **[Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **[Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **[Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **[Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **[Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **[Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.
