# Observability and Debuggability Contract v4.0

Nov 30, 2026 · @Chief

## Header and Scope

This contract makes every request, message and background run produce a complete, navigable runtime tree: every layer as a span, every span tagged with the exact function, file, line and build that produced it, and every error stamped where it started with its full stack. It replaces the Universal Distributed Tracing & Structured Telemetry Contract 3.0.

```yaml
---
agent_role: "Observability and Debuggability Enforcer"
trigger: "ON_FEATURE_CREATION | ON_API_CREATION | ON_SERVICE_CREATION | ON_CODEGEN | ON_OBSERVABILITY_AUDIT"
scope: "Traces, span trees, code location, error capture, span events, logs, metrics exemplars, profiles, export pipeline"
mode: "Zero-compromise. MUST blocks merge and deploy; no SHOULD rules"
contract_version: "4.0.0"
supersedes: ["Universal Distributed Tracing & Structured Telemetry Contract 3.0"]
companions: ["Package & Feature Structure Contract 3.0.0", "Integration Contract 1.0.0", "Integration Measurement Contract 1.0.0", "Data Contract 2.0.0"]
default_depth: "D3 (maximum detail), lowered later by configuration only (Part I)"
---
```

**Priority order of this contract:** safety first, debuggability second, performance third. Detail is maximal by default; Part XI states how to reduce it later, by configuration, without touching code.

### What changed from 3.0

| Area | 3.0 | 4.0 | Why |
| --- | --- | --- | --- |
| Code location | Not captured | `code.function.name`, `code.file.path`, `code.line.number` and the build revision on every span (Part III) | You read traces, not code; the trace must point at the line |
| Span depth | Fixed four tiers | Depth levels D0 to D3, default D3: every layer, every rule evaluation, every retry attempt, every query (Parts I, II) | A four-tier tree hides where inside a layer things break |
| Error capture | Record on span at origin | Record once at origin with full stack and origin line; every parent marks ERROR without duplicating the exception; error chain preserved (Part IV) | Stops both missing and duplicated exceptions |
| Values | Not captured | Sanitized value snapshots as span events at D3 (Part V) | Seeing the inputs that caused a failure, without leaking data |
| Async | Headers on messages | Span links for batches, outbox carries trace context, lifecycle runs as their own roots with links (Part VI) | Trees no longer break at queues and workers |
| Sampling | Not specified | Every error trace and every debug-flagged trace kept by tail sampling (Part VIII) | A complete tree is useless if sampling dropped it |
| Proof | Manual Grafana check | Golden span-tree tests and production completeness metrics (Part X) | "Complete" is measured, not assumed |

### Contradictions resolved

| # | 3.0 said | Conflicts with | 4.0 rule |
| --- | --- | --- | --- |
| 1 | Every phase, including rule evaluation, gets a span | Structure Contract O-01: pure rules carry no tracing dependency | Rules stay pure; spans are created by an instrumentation wrapper around them, never inside them (Part II.3) |
| 2 | `X-Tenant-Id` header carries tenant identity | Structure Contract M-01 step 7 and Data Contract DC-103: tenant comes from verified identity only | The header is a diagnostic echo in responses; the tenant attribute is set from the verified principal (Part VII) |
| 3 | 4xx marks the server span ERROR | OpenTelemetry HTTP semantic conventions leave server spans for 4xx unset, so error-rate SLOs count only server faults | Server span follows the convention; the span where the rejection happened carries `error.type` and an ERROR status, and tail sampling keeps every trace with `error.type` set (Parts IV, VIII) |
| 4 | Diagnose within 60 seconds | No way to measure it | Kept as a target and measured as time-to-origin (Part X) |

## Part 0: What a Trace Can and Cannot Tell You

A span tree shows only code that creates spans. To get from "this request failed" to "this line, with these inputs, in this build" without opening the code, four signals must be joined on the same trace and span IDs.

### 0.1 The four signals

```text
QUESTION                                   SIGNAL                         WHERE IT COMES FROM
├── which steps ran, in what order,        SPAN TREE                      instrumentation wrappers at every layer
│   how long each took                                                    (Part II)
├── which function, file and line          CODE LOCATION ATTRIBUTES       code.function.name, code.file.path,
│   each step is                                                          code.line.number + build revision (Part III)
├── which exact line failed, and the       EXCEPTION AT ORIGIN            exception event with type, message and
│   call chain that led there                                             full stack trace, recorded once (Part IV)
├── which inputs and decisions led there   SPAN EVENTS AND SNAPSHOTS      sanitized values, rule decisions, state
│                                                                         transitions, retry attempts (Part V)
└── where time went inside a slow span     SPAN PROFILES                  CPU profiles labelled with span IDs (Part VII)
```

### 0.2 Honest limits

- **A line number on a span is where the span starts**, not every line it runs. The exact failing line comes from the exception's stack trace at its origin (Part IV).
- **Code that never fails and is never instrumented is invisible** in traces. Depth D3 instruments every layer and every port call; anything below that (private helpers inside one function) is visible only through stack traces on failure and through span profiles when slow.
- **Span profiles are sampled.** Profilers sample stacks at intervals, so very short spans are not captured; Grafana's documentation notes that a CPU profiler sampling 100 times per second misses spans shorter than about 10 ms ([source](https://grafana.com/docs/pyroscope/v2.3.x/configure-client/trace-span-profiles/go-span-profiles.md)) and recommends span profiles for spans longer than 20 ms ([source](https://grafana.com/docs/pyroscope/v2.3.x/configure-client/trace-span-profiles.md)).
- **A dropped trace explains nothing.** Every error trace must survive sampling (Part VIII).

### 0.3 The diagnosis path this contract guarantees

```text
alert or user report
│
└──► trace ID (from the response header, the log line or the alert exemplar)
       └──► root span: route, tenant, outcome, total time
              └──► first span with status ERROR, deepest in the tree  ◄── the origin (Part IV)
                     ├── code.function.name / code.file.path / code.line.number   where
                     ├── exception.stacktrace                                       exact line and call chain
                     ├── span events                                                inputs, decisions, attempts
                     ├── service.version / build revision                           which code was running
                     └── linked logs and span profile                               what was said and where time went
```

### 0.4 Scope of the guarantee (OB-06, MUST)

This contract guarantees two things and claims nothing beyond them:

```text
GUARANTEED
├── every failure is traceable to the exact line where it started, with its call chain,
│   because every error carries a stack captured where it was created or where it entered our code
└── every declared layer of every request, message and background run is visible as a span,
    with the function, file, line and build that created it

NOT CLAIMED
├── a span for every line or every function
└── visibility of code that neither fails nor belongs to a declared layer, except:
    ├── through the stack trace when something below it fails
    └── through span profiles when it is slow
```

**Rule for code below the declared layers.** A function gets its own span, through the instrumentation library, when any of these holds; otherwise it stays inside its caller's span:

- it calls anything outside the process (database, cache, broker, network, file system, another service);
- its measured duration can exceed the declared threshold `obs.span_threshold` (a parameter derived like every other, Integration Contract 0.6);
- it makes a business decision that changes the outcome (a branch on a rule, a state, a permission);
- it loops over input whose size is not bounded by a declared limit.

A function that meets a condition but is deliberately left without a span needs a recorded exception in the feature's `context.yml`, with a reason.

## Part I: Debug Depth Levels

Detail is controlled by one runtime setting, not by code. All instrumentation goes through one wrapper library that checks the active depth; raising or lowering detail is a configuration change that takes effect without a deploy.

### I.1 Levels (OB-01, MUST)

| Level | Spans created | Extra detail | Intended use |
| --- | --- | --- | --- |
| D0 Off | Ingress span only | None | Never in production; local benchmarks only |
| D1 Boundaries | Ingress, service operation, every I/O call (database, cache, broker, HTTP, vendor) | Code location, exceptions at origin | Mature, stable, high-volume paths after Part XI's criteria are met |
| D2 Layers | D1 plus middleware steps, router, handler, schema mapping, rules, machine, workflow steps, ports, adapters, each retry attempt | Rule decisions and state transitions as events | Standard production depth once stable |
| D3 Full (default) | D2 plus every lifecycle iteration, every outbox and inbox step, cache lookups, every query with its statement template | Sanitized value snapshots (Part V), span profiles linked | Current default for every service, per your stated priority |

At every level, errors are captured at origin with full stack traces (Part IV), and every error trace is kept (Part VIII). Lowering depth never lowers error capture.

### I.2 Where depth is set (OB-02, MUST)

The most specific setting wins:

```text
global default  (configuration service)
└── service      (per deployment)
    └── route or consumer
        └── tenant
            └── single request: debug flag from an AUTHORIZED principal only
                (e.g. an operator role), carried in tracestate so every service in the path honours it
```

- A debug flag from an unauthenticated or unauthorized caller is ignored and logged, because forcing D3 is a cost and data-exposure lever.
- The active depth is recorded on the root span (`debug.depth`), so a reader knows which spans to expect.

### I.3 One instrumentation library (OB-03, MUST)

- Every span, event, snapshot and error record is created through `src/infra/observability/instrument` (Structure Contract layer 1). Feature code never calls the tracing SDK directly.
- Each wrapper declares the minimum depth at which it creates a span. Below that depth it does nothing except pass errors through to its parent's capture.
- This makes removal a configuration change: lowering depth disables wrappers; deleting the library later replaces it with no-op wrappers of the same signatures, with no change to feature code.

### I.4 Rules (OB-04, OB-05, MUST)

- **OB-04** The depth check costs one read of an in-memory value per wrapper call. The configuration is pushed to instances; wrappers never fetch it on the request path.
- **OB-05** If the configuration service is unreachable, instances keep their last-known depth (Integration Contract I-172); a fresh instance with no configuration starts at D3, because missing detail is worse than extra cost.

### I.5 Proven status (OB-07, MUST)

Configuring a depth is not the same as having it. Each service carries an observability status, recorded in its registry entry:

```text
NOT INSTRUMENTED     the instrumentation library is not in use
└── INSTRUMENTED     library in use; golden trees pass in CI
    └── PROVEN       a drill has passed on this service:
                     ├── a failure is seeded in a declared layer and in an external dependency
                     ├── an engineer who did not write the code goes from the alert to the failing line
                     │   using only the trace, its events, logs and linked profile
                     ├── time to origin meets the target (E-O5)
                     └── E-O1 to E-O3 meet their limits for the drill's traces
```

- Only a PROVEN service may be described as fully traceable, internally or to customers.
- A service drops back to INSTRUMENTED when its golden tree changes, when the instrumentation library changes version, or when a real incident on it could not be traced to its line; the drill is then repeated.

## Part II: The Complete Span Tree

At D3 every layer of the Structure Contract's request flow is one span, every outbound call and every attempt is one span, and every span sits under its true parent. A reader can follow the tree from ingress to the failing query without opening a file.

### II.1 Reference tree for one HTTP request (D3)

```text
POST /v1/{resource}                                   SERVER    ingress      (middleware chain)
├── middleware.recover                                INTERNAL  D2
├── middleware.deadline                               INTERNAL  D2   event: deadline set
├── middleware.authenticate                           INTERNAL  D2   attr: principal (id only)
├── middleware.tenant                                 INTERNAL  D2   attr: tenant.id (from verified identity)
├── middleware.authorize                              INTERNAL  D2   event: decision
├── middleware.idempotency                            INTERNAL  D2   event: replay | new
└── {feature}.{operation}.handler                     INTERNAL  D2   (R02)
    ├── {feature}.schema.from_api                     INTERNAL  D2   (R03) event: validation result
    └── {feature}.service.{operation}                 INTERNAL  D1   (R06)
        ├── {feature}.rules.{table}                   INTERNAL  D2   (R07) wrapper; event: rule.id, decision
        ├── {feature}.machine.transition              INTERNAL  D2   (R08) event: from, to, guard result
        ├── {feature}.workflow.{process}.{step}       INTERNAL  D2   (R09) one span per step
        ├── {feature}.uow                             INTERNAL  D2   transaction boundary
        │   ├── {feature}.repository.save             INTERNAL  D2   (R10/R11)
        │   │   └── db.{operation} {table}            CLIENT    D1   attr: statement template, rows affected
        │   └── {feature}.outbox.append               INTERNAL  D3   attr: event type, event id
        └── {feature}.port.{capability}               INTERNAL  D2   (R10)
            └── {feature}.adapter.{vendor}.{op}       INTERNAL  D2   (R11) decorators as events
                ├── cache.get {key family}            CLIENT    D3   event: hit | miss | tombstone
                ├── attempt 1                         CLIENT    D1   status ERROR: timeout
                └── attempt 2                         CLIENT    D1   status OK
```

&#91;embedded content: span tree for one HTTP request · 14 spans, error origin marked\]

Read top to bottom: the red span is where the error started, and its stack points at the failing line; the spans above it only carry the failure upward.

### II.2 Naming and kinds (OB-10, MUST)

| Layer | Span name | Kind |
| --- | --- | --- |
| HTTP ingress | `{METHOD} {route template}` (never the raw path with IDs) | SERVER |
| Message consumer | `process {topic or queue}` | CONSUMER |
| Middleware step | `middleware.{name}` | INTERNAL |
| Feature layers | `{feature}.{role}.{operation}` using Structure Contract role names | INTERNAL |
| Database | `db.{operation} {table}` with the statement template, never parameter values | CLIENT |
| Cache | `cache.{operation} {key family}`, never the full key | CLIENT |
| Broker publish | `publish {topic}` | PRODUCER |
| Outbound HTTP or vendor | `{METHOD} {vendor} {operation}`; one child per attempt | CLIENT |
| Lifecycle iteration | `{feature}.lifecycle.{name}.run` | INTERNAL root with links (Part VI) |

Names are low-cardinality templates. Identifiers go into attributes, and only identifiers that are not personal data (Part IX).

### II.3 Spans around pure code (OB-11, MUST)

Rules, machines and workflow step definitions stay free of tracing imports (Structure Contract O-01). The service calls them through instrumentation wrappers generated from the role declaration in `context.yml`; the wrapper opens the span, records the decision as an event, and closes it. A pure function never sees a span.

### II.4 Retries and decorators (OB-12, MUST)

- Every attempt is its own child span with `attempt.number`; the parent adapter span shows the final outcome. A trace shows exactly how many attempts happened and why each failed.
- Decorator outcomes that create no I/O are events on the adapter span: `cache.hit`, `breaker.open` (call refused), `bulkhead.rejected`, `retry.budget_exhausted`.

### II.5 Span completeness rules (OB-13, MUST)

- Every span is ended on every path, by the wrapper's own cleanup, so it cannot be forgotten.
- Every span starts from the context it was given. A span started from a background or empty context becomes an orphan root and fails the completeness check (Part X).

## Part III: Code Location on Every Span

Every span says which function created it, in which file and on which line, in which build. With those four facts a reader goes from a span straight to the source line in the exact revision that ran.

### III.1 Attributes (OB-20, MUST)

| Attribute | Value | Source |
| --- | --- | --- |
| `code.function.name` | Fully qualified function or method name without arguments | OpenTelemetry code conventions, stable since semantic conventions v1.33.0 ([migration guide](https://opentelemetry.io/docs/specs/semconv/non-normative/code-attrs-migration/)) |
| `code.file.path` | File path relative to the repository root (never a build machine's absolute path) | Same ([spec](https://opentelemetry.io/docs/specs/semconv/code)) |
| `code.line.number` | Line of the call that started the span | Same; this attribute is opt-in in the convention, and this contract opts in for every span |
| `service.name`, `service.version` | Service and its released version | Resource attributes, set once at startup |
| `app.build.revision` | Exact source-control revision of the running build | Resource attribute set from the build pipeline; organization-prefixed because it is ours |
| `app.feature`, `app.role` | Structure Contract feature and role (R01 to R19) | Set by the wrapper from the role it wraps |

The older attribute names (`code.function`, `code.filepath`, `code.lineno`, `code.namespace`) are forbidden in new code; they were replaced in the stable convention.

### III.2 How the wrapper captures location (OB-21, MUST)

The wrapper reads its caller's frame once, at span start, using the runtime's own mechanism; feature code never passes location by hand.

- The wrapper uses the runtime's own facility for inspecting its caller (a stack-frame or call-site API); every supported runtime has one.
- The number of frames the wrapper skips is fixed inside the library, never chosen by feature code.
- Builds keep the line information this requires; a build that strips it cannot be deployed.

The skip depth is fixed by the wrapper and covered by a test that asserts the recorded line equals the calling line (Part X).

### III.3 From span to source (OB-22, MUST)

- The trace viewer has a data link built from `app.build.revision`, `code.file.path` and `code.line.number` that opens the source line at that revision in the code host.
- Builds are reproducible from their revision; a build with uncommitted changes cannot be deployed above development, so every revision in a trace exists in the repository.
- Generated code (Structure Contract role 19) records the location in the generated file, plus `app.generated_from` pointing to its source (contract or schema).

## Part IV: Error Capture at the Line of Origin

An error is recorded once, with its full stack, on the deepest span where it appeared. Every span it then passes through is marked failed and points back to that origin, so the first red span from the bottom is always where the problem started.

### IV.1 Record once, at origin (OB-30, MUST)

The span where an error is created, or first received from a library or remote call, records one exception event:

| Attribute on the exception event | Value |
| --- | --- |
| `exception.type` | Language type or error kind |
| `exception.message` | Message, after redaction (Part IX) |
| `exception.stacktrace` | Full stack trace captured where the error was created |
| `code.function.name`, `code.file.path`, `code.line.number` | Top frame of that stack: the failing line |

The span also gets `error.type` (stable error kind from Structure Contract E-01: `validation`, `not_found`, `conflict`, `unavailable`, `throttled`, `rejected`, `internal`) and status ERROR.

### IV.2 Mark every ancestor, never duplicate (OB-31, MUST)

```text
handler          status ERROR   error.type=unavailable   app.error.origin_span_id=<adapter attempt span>
└── service      status ERROR   error.type=unavailable   app.error.origin_span_id=<same>
    └── adapter  status ERROR   error.type=unavailable   app.error.origin_span_id=<same>
        └── attempt 2   status ERROR   ◄── ORIGIN: exception event with stack and failing line
```

&#91;embedded content: error capture · one origin, three ancestors\]

The picture is the rule in the code block above: record once with the stack, flag everywhere else.

- The instrumentation library wraps the error once it is recorded, so ancestors know it is already recorded. They set status and `error.type` and add `app.error.origin_span_id`, but never record a second exception event.
- Exception: an HTTP SERVER span answering 4xx keeps status unset as the OpenTelemetry HTTP conventions require, but still carries `error.type` so it is searchable and kept by sampling (Part VIII).

### IV.3 Stacks for every error, including errors from outside our code (OB-32, MUST)

- **Errors we create.** Feature code creates errors only through the instrumentation library's constructors, which capture the stack at creation. Language-native error constructors that do not capture a stack are forbidden in feature code.
- **Errors that enter from outside (OB-32a).** An error returned by a third-party library, the language runtime, a driver or a remote call is wrapped at the first line of our code that receives it, by the adapter or wrapper at that boundary. The wrap captures the stack at that point and records the external error as the cause. The origin line is then the boundary line in our code, and the cause carries the library's own detail.
- **Wrapping keeps the origin.** Every later wrap keeps the original as its cause; the stack captured first is never replaced by a later one.
- **Unwrapped errors are detected.** An exception event without a stack captured by the library is counted (E-O3 drops below 1) and reported with the span that recorded it, so the missing boundary wrap is found and fixed.

### IV.4 Panics, crashes and lost errors (OB-33, OB-34, MUST)

- **OB-33** Recover middleware and every concurrent task launched by the instrumentation library catch panics and uncaught exceptions, record them at the span active at that moment with the full stack, mark the root ERROR, and then let the process behave as declared (return 500, or crash and restart).
- **OB-34** Swallowing is forbidden: empty catch blocks, discarded error values (`_ = err`), and logging without returning or recording are rejected by lint.

### IV.5 Recovered errors (OB-35, MUST)

When an error is handled (a retry succeeds, a fallback serves, a cache miss falls through), the failing child keeps status ERROR and the parent records an `error.recovered` event with the origin span ID, while ending OK. The tree then shows both the failure and the recovery.

### IV.6 Error levels (OB-36, MUST)

| error.type | Log level | Span status at origin | Typical HTTP |
| --- | --- | --- | --- |
| validation, rejected | WARN | ERROR | 400, 422 |
| not\_found | WARN | ERROR | 404 |
| conflict | WARN, with current and expected version or fencing token | ERROR | 409 |
| throttled | WARN | ERROR | 429 |
| unavailable, timeout | ERROR | ERROR | 503, 504 |
| internal, panic | ERROR | ERROR | 500 |

### IV.7 Error index (OB-37, MUST)

Every error gets `app.error.fingerprint` = hash of `error.type`, origin `code.function.name` and origin `code.line.number`. An error index groups occurrences by fingerprint with first seen, last seen, count, affected tenants (counts only), build revisions and links to example traces. This is the place to answer "is this new?" and "which release introduced it?".

## Part V: Span Events and Value Snapshots

At D2 and above, decisions and state changes become span events; at D3, the values that drove them are attached as sanitized snapshots, so a reader sees why a branch was taken without seeing data they are not allowed to see.

### V.1 Event catalogue (OB-40, MUST)

| Event | Emitted by | Attributes |
| --- | --- | --- |
| `validation.result` | Schema wrapper (R03) | outcome, failing field paths (names only) |
| `rule.decision` | Rules wrapper (R07) | `rule.table`, `rule.id` matched, decision, deny-override applied |
| `state.transition` | Machine wrapper (R08) | from, to, event, guard result, version before and after |
| `workflow.step` | Workflow wrapper (R09) | step id, outcome, compensation planned |
| `cache.lookup` | Cache wrapper | key family, outcome (hit, miss, tombstone), entry version |
| `retry.scheduled` | Retry decorator | attempt number, delay, reason (error.type) |
| `breaker.state` | Breaker decorator | state, failure ratio, window size |
| `idempotency.check` | Idempotency middleware | outcome (new, replay, mismatch) |
| `outbox.appended` | Outbox writer | event type, event id |
| `error.recovered` | Any parent of a handled error | origin span id, recovery kind |

### V.2 Value snapshots at D3 (OB-41, MUST)

A snapshot is a span event `snapshot.{point}` with the values at a point in the flow. Snapshot points:

```text
handler      typed input after validation (never the raw request body)
rules        the fields of the input each rule read
machine      entity state and version before the transition
port call    request shape and response summary: status, size, count, error kind
repository   statement template, parameter TYPES and count, rows affected
```

Every value passes the redaction policy of Part IX by its declared data class (Data Contract DC-11):

| Data class | In a snapshot |
| --- | --- |
| public | Value, truncated to the declared attribute length limit |
| internal | Value, truncated |
| personal | Keyed hash (HMAC with a rotating key), never the value, so equal values can be correlated without being readable |
| secret | Never present, not even hashed |

### V.3 Limits (OB-42, MUST)

- Snapshots never contain whole payloads, documents or collections: they record counts and the first N identifiers that are not personal data, N declared.
- Event count per span and attribute size are capped by SDK limits (Part IX); a span that hits the cap records `snapshot.truncated`.
- Snapshots are taken only at D3 or when the request carries an authorized debug flag (Part I.2).

## Part VI: Continuity Across Async Boundaries

A request that writes an event, which a relay publishes, which a consumer processes, stays one readable tree: context travels inside the outbox row and the message headers, and every later step attaches to the step that caused it.

### VI.1 Propagation rules (OB-50, MUST)

- **Concurrent work.** Work started inside a request is started only through the instrumentation library's launch helpers, which carry the current context into the new task. Starting concurrent work with a bare language primitive loses the parent and is rejected by lint.
- **HTTP and RPC.** Client wrappers inject W3C `traceparent` and `tracestate`; server middleware extracts them (W3C Trace Context Level 1, as in 3.0).
- **Messages.** Trace context lives in message headers or attributes, never inside the business payload (as in 3.0).

### VI.2 Through the outbox and the broker (OB-51, MUST)

```text
REQUEST TRACE
{feature}.outbox.append ─────────────── stores traceparent in the outbox row's headers column
        │
        ┆ (asynchronous)
        ▼
RELAY RUN (lifecycle root span, D3)        links ──► each row's stored context
└── publish {topic}   PRODUCER   parent = the row's stored context, so it hangs under outbox.append
        │
        ┆ (broker)
        ▼
CONSUMER
process {topic}       CONSUMER   parent = context from message headers ──► continues the same tree
└── {feature}.{operation}.handler ... (full D3 subtree, Part II)
```

&#91;embedded content: async continuity · outbox and inbox paths\]

The request trace, the relay run and the consumer are separate runs in time, yet one search by trace ID follows the whole chain because each step stores the previous step's context.

- A consumer that processes one message makes its processing span a child of the message's context, so the request's tree continues across the queue.
- A consumer that processes a batch creates one batch span with a link to every message's context, plus one child span per message whose parent is that message's context.

### VI.3 Inbox, webhooks and scheduled work (OB-52, MUST)

- Webhook ingress stores the ingress span context in the inbox row; the worker's processing span is its child (Integration Contract Part V).
- A scheduled lifecycle run (Structure Contract L-04) is a root span named `{feature}.lifecycle.{name}.run`, with links to the events or rows it processes and a child span per item.
- Background jobs triggered by a request (backfills, exports) carry the triggering context as a link and the job's own operation ID as `app.operation.id`.

### VI.4 Sagas and long processes (OB-53, MUST)

- Each saga step execution is its own trace, because a process spanning minutes or days does not fit one viewable trace. Each step's root carries `app.saga.id`, `app.saga.step`, and a link to the previous step's span.
- `correlation_id` (Data Contract DC-20) is set on every root, so a search by saga ID or correlation ID returns the whole process in order.

### VI.5 Retries across time (OB-54, MUST)

A retry scheduled for later (queue mode, reconciliation) starts a new trace with a link to the failed attempt's span and the same `app.operation.id`. In-request retries stay as sibling attempt spans in the same tree (Part II.4).

## Part VII: Logs, Metrics and Profiles on the Same Tree

Every log line, metric exemplar and profile sample carries the trace and span it belongs to, so each signal opens the same tree from a different direction.

### VII.1 Log schema (OB-60, MUST)

The 3.0 schema is kept and extended; every field below is filled by the instrumentation library's logger from the active context, never by hand.

```json
{
  "timestamp": "<RFC 3339 UTC>",
  "level": "<DEBUG | INFO | WARN | ERROR>",
  "service": "<service.name>",
  "service_version": "<service.version>",
  "build_revision": "<app.build.revision>",
  "message": "<constant message template>",
  "trace_id": "<32 hex>",
  "span_id": "<16 hex>",
  "tenant_id": "<from verified identity>",
  "code": { "function": "<code.function.name>", "file": "<code.file.path>", "line": "<code.line.number>" },
  "error": { "type": "<error.type>", "fingerprint": "<app.error.fingerprint>", "origin_span_id": "<span id>" },
  "attributes": { "<redacted per Part IX>": "<value>" }
}
```

- `message` is a constant template; variable parts go in `attributes`, so identical events group together.
- `tenant_id` comes from the verified principal. The `X-Tenant-Id` header is never a source of identity; responses may echo the tenant for diagnosis.
- Responses carry `X-Trace-Id` (as in 3.0), so a user or partner can quote it.
- The Loki derived field for trace IDs from 3.0 is kept.

### VII.2 Logs versus spans (OB-61, MUST)

- Structured logs are written for every WARN and ERROR (as in 3.0's three-step failure invariant) and for lifecycle milestones.
- At D3, routine progress is recorded as span events, not logs, so the tree holds the detail and log volume stays bounded.
- Unstructured prints remain forbidden (3.0 guardrail 2).

### VII.3 Metric exemplars (OB-62, MUST)

Latency histograms and error counters attach exemplars carrying the trace ID of a sampled observation, so a spike on a dashboard opens a matching trace directly. Exemplars point only at traces the sampling policy keeps (Part VIII).

### VII.4 Span profiles (OB-63, MUST at D3 for services in a supported language)

Continuous CPU profiling is labelled with span IDs, so a slow span opens a flame graph of the code that ran inside it, down to function and line. Grafana Pyroscope provides this linking for several runtimes ([source](https://grafana.com/docs/pyroscope/v2.2.x/configure-client/trace-span-profiles.md)). Only CPU profiles are linked this way, and short spans are not captured (Part 0.2), so profiles answer "where did time go", never "why did it fail".

## Part VIII: Export Pipeline and Sampling

Applications send every span; the collector decides what to keep after a trace is complete, keeping every trace that contains an error, a debug flag or a slow path. Telemetry never blocks or breaks the application.

### VIII.1 Pipeline

```text
APPLICATION (SDK)
├── sampler: parent-based, always-on at the head ── every span is exported; decisions happen later
├── batch processor: bounded queue, background export ── queue full ──► drop + count, never block
└── OTLP export (gRPC 4317 or HTTP 4318)
        │
        ▼
COLLECTOR TIER 1 (stateless, horizontally scaled)
├── span metrics computed HERE, before sampling (RED per route, per error.type)
└── load-balancing exporter: routes by trace ID ── every span of a trace reaches ONE tier-2 instance
        │
        ▼
COLLECTOR TIER 2 (tail sampling)
├── buffer each trace for decision_wait, then decide:
│   ├── keep: any span with status ERROR
│   ├── keep: any span with error.type set (covers 4xx on server spans, Part IV.2)
│   ├── keep: debug flag in tracestate or debug.depth = D3 by request
│   ├── keep: root duration above the route's latency budget (Measurement M-41)
│   └── keep: declared baseline fraction of the rest
└── export to trace storage; logs, metrics and profiles to their stores
```

&#91;embedded content: export and sampling pipeline · tail sampling keeps every error\]

The decision sits at the highlighted step because only there the whole trace, including its errors, is known.

### VIII.2 Rules (OB-70 to OB-74, MUST)

- **OB-70 Same instance per trace.** Tail sampling decides correctly only when all spans of a trace reach the same collector instance ([collector docs](https://pkg.go.dev/github.com/open-telemetry/opentelemetry-collector-contrib/processor/tailsamplingprocessor)); tier 1 routes by trace ID to guarantee it ([guide](https://dzone.com/articles/tail-based-opentelemetry-collector-sampling)).
- **OB-71 Metrics before sampling.** Request rate, error rate and duration metrics are computed in tier 1 from all spans. Metrics computed from tail-sampled traces are biased toward errors and slow requests ([Dynatrace](https://docs.dynatrace.com/managed/ingest-from/opentelemetry/collector/use-cases/sampling)).
- **OB-72 Decision wait from measurement.** `decision_wait` is at least the measured q-quantile of trace duration (first span to last span) for the services feeding the instance; spans arriving after the decision are counted as late (Part X, E-O4).
- **OB-73 Telemetry never blocks.** Export runs in background with bounded memory; a telemetry outage drops data and raises an alert, it never slows or fails requests (3.0 guardrail 6). Dropped-span counters are themselves monitored.
- **OB-74 Retention by class.** Error and debug traces are retained longer than baseline traces; retention periods are declared with sources (Integration Contract Part 0.6), and traces containing personal-data hashes follow Data Contract Part XIII.

### VIII.3 Collector sketch

```yaml
# tier 2, illustrative structure; every value is a declared parameter
processors:
  tail_sampling:
    decision_wait: <declared, from OB-72>
    num_traces: <declared, from E-O6>
    expected_new_traces_per_sec: <measured>
    policies:
      - { name: errors,      type: status_code,      status_code: { status_codes: [ERROR] } }
      - { name: error-type,  type: string_attribute, string_attribute: { key: error.type, values: [".+"], enabled_regex_matching: true } }
      - { name: debug,       type: string_attribute, string_attribute: { key: debug.depth, values: [D3] } }
      - { name: slow,        type: latency,          latency: { threshold_ms: <route budget> } }
      - { name: baseline,    type: probabilistic,    probabilistic: { sampling_percentage: <declared> } }
```

## Part IX: Telemetry Safety

Maximum detail is allowed only because nothing sensitive can reach telemetry: values are filtered by data class before export, filtered again in the collector, and access to telemetry is controlled and audited like access to production data.

### IX.1 Two redaction layers (OB-80, MUST)

```text
value ──► LAYER 1: instrumentation library (in process)
          ├── attribute allow-list per data class (Part V.2): secret never, personal as keyed hash
          ├── URL query strings and fragments stripped; paths recorded as route templates
          ├── SQL recorded as statement template with parameter types only
          ├── headers: allow-list only (Authorization, Cookie, API keys never recorded)
          └── exception messages passed through the same scrubber as attributes
      ──► LAYER 2: collector redaction processor
          ├── pattern scrub for bearer tokens, JWTs, private keys, card numbers, declared secret formats
          ├── drops any attribute not on the platform allow-list
          └── counts every redaction by attribute key, so leaks at layer 1 are found and fixed
```

A redaction counted at layer 2 is an S2 defect in the service that produced it (Integration Contract 0.5).

### IX.2 Limits and cardinality (OB-81, MUST)

- SDK span limits are set for attribute count, attribute value length, event count and link count; values come from Part XI's volume budget, and every truncation is counted.
- Span names, metric labels and log message templates are low-cardinality templates (Part II.2); identifiers live in attributes only.
- Personal identifiers never appear as metric labels (Measurement M-151).

### IX.3 Access (OB-82, MUST)

- Telemetry stores follow the role model of Data Contract XIII-A: read access per team and environment, audited, with no shared accounts.
- Data residency (Data Contract DC-78) applies to traces, logs and profiles of a tenant.
- The debug flag (Part I.2) and any change of depth are audited with who, when and why.
- Telemetry vendors and self-hosted stores are registered integrations (Integration Contract I-185).

## Part X: Proving Traces Are Complete

"Complete" is checked twice: in CI, by comparing every route's actual span tree with its expected tree; in production, by six measures that catch broken parents, missing layers, missing stacks and late spans.

### X.1 Golden span-tree tests (OB-90, MUST)

- **Declared layers decide the expected tree.** Each feature's `context.yml` declares the layers it actually has (handler, schema, service, rules, machine, workflow steps, ports, adapters, lifecycles) and which branches are optional (a cache hit skips the database). The golden tree for each route, consumer and lifecycle is generated from that declaration, so features with fewer layers have smaller, still exact, trees.
- **Undeclared features are non-compliant, not skipped.** A feature without a layer declaration, including any written before this contract, is listed as non-compliant by the completeness checker until its declaration exists. Nothing is silently exempt.
- **Real code, real spans.** End-to-end tests run the real code with the SDK's in-memory span exporter and assert that the actual tree matches the golden tree in names, kinds and parent relations. The exporter only captures spans; nothing in the code under test is faked.
- **Location is checked too.** The same tests assert that every span has `code.function.name`, `code.file.path` and `code.line.number`, and that the recorded line equals the line that called the wrapper (Part III.2).

### X.2 Error-path tests (OB-91, MUST)

For every port, an injected failure (real dependency stopped, real timeout, real constraint violation) must produce:

```text
✓ exactly one exception event, on the deepest span where the error appeared
✓ exception.stacktrace present; its top frame equals the origin span's code.line.number
✓ every ancestor up to the handler has status ERROR, error.type and app.error.origin_span_id
✓ no ancestor has its own exception event for the same error
✓ the trace is kept by the tail-sampling policy run in the test collector
✓ the WARN or ERROR log line carries the same trace_id, span_id and error fingerprint
```

### X.3 Production completeness measures (OB-92, MUST)

**E-O1 Orphan-span ratio.** Spans whose parent ID is not in their trace, over all spans:

```latex
r_{orphan} = \frac{N_{\text{spans with missing parent}}}{N_{\text{spans}}} \le r_{orphan,max}
```

- **Variables:** counts from the trace store over a window (MEASURED); r\_orphan,max DECLARED.
- **Use:** orphans mean context was lost (bare goroutines, missing propagation); find the services contributing most. **Limit:** spans dropped by queue overflow also look like missing parents; read with E-O4 and dropped-span counters.

**E-O2 Tree completeness ratio.** Traces at D3 whose actual tree contains every span in the route's golden tree:

```latex
C = \frac{N_{\text{traces matching golden tree}}}{N_{\text{D3 traces checked}}} = 1
```

- **Variables:** sampled D3 traces compared with golden trees by a scheduled checker (MEASURED).
- **Use:** any value below 1 means a layer stopped being instrumented; the checker reports which span is missing and from which build. **Limit:** branches not taken (a cache hit skips the database) are declared as optional in the golden tree.

**E-O3 Error capture ratio.** Error origins carrying both a stack trace and a code line:

```latex
K = \frac{N_{\text{origin spans with exception.stacktrace and code.line.number}}}{N_{\text{origin spans}}} = 1
```

- **Variables:** origin spans are those with an exception event (MEASURED).
- **Use:** this is the measure of "I can find the failing line without reading code"; anything below 1 is an S2 defect. **Limit:** errors swallowed before any span records them are invisible to it; OB-34 lint covers that case.

**E-O4 Late-span ratio.** Spans that reached tail sampling after their trace's decision:

```latex
r_{late} = \frac{N_{\text{late spans}}}{N_{\text{spans}}} \le r_{late,max}
```

- **Variables:** collector late-span counters (MEASURED).
- **Use:** a rising value means `decision_wait` is shorter than real trace durations (OB-72); raise it from the measured duration quantile. **Limit:** long async chains (Part VI) are separate traces by design and do not count.

**E-O5 Time to origin.** From an alert or report to naming the failing line, measured in drills on seeded faults:

```latex
T_{origin} = t_{\text{line identified}} - t_{\text{alert}}, \qquad Q_q(T_{origin}) \le T_{origin,target}
```

- **Variables:** drill timings (MEASURED); the target is DECLARED (3.0 stated 60 seconds).
- **Use:** the single measure of debuggability; run it with engineers who did not write the code. **Limit:** drills on seeded faults are easier than real incidents.

**E-O6 Tail-sampling buffer size.** By Little's law (Data Contract E-01), traces held at once equal new traces per second times the time each waits:

```latex
N_{buffer} \ge \lambda_{traces,peak}\; \texttt{decision\_wait}
```

- **Variables:** λ\_traces,peak = new traces per second at one tier-2 instance (MEASURED); `decision_wait` from OB-72.
- **Use:** sets `num_traces`; an undersized buffer evicts traces before their decision, silently losing errors. **Limit:** memory per trace varies with depth; size memory from the measured bytes per trace at D3.

## Part XI: Lowering Detail Later

D3 is the starting point, not a permanent cost. A route moves to a lower depth only when evidence shows it no longer needs the detail, and only through configuration; error capture and error retention never go down.

### XI.1 When a route may move from D3 to D2, or D2 to D1 (OB-100, MUST)

All of these hold over a DECLARED observation window:

```text
✓ E-O2 tree completeness = 1 and E-O3 error capture = 1 for the route
✓ no S1 or S2 incident involving the route
✓ no new error fingerprint introduced by the route's last releases (Part IV.7)
✓ a drill at the lower depth still meets the time-to-origin target (E-O5)
✓ the measured cost of the current depth exceeds its budget (E-O7, E-O8), or the owner requests it
```

A route returns to D3 automatically when a new fingerprint appears, an S1 or S2 incident touches it, or a release changes its golden tree.

### XI.2 Cost equations

**E-O7 Telemetry volume.** Bytes per second leaving the services for traces:

```latex
V = \lambda \cdot S(d) \cdot \bar{B}_{span}
```

- **Variables:** λ = requests per second (MEASURED, peak); S(d) = mean spans per request at depth d (MEASURED from the golden trees and real traces); B̄\_span = mean bytes per span including events and snapshots (MEASURED).
- **Use:** compare V with the declared ingest budget; lowering depth reduces S(d), dropping snapshots reduces B̄\_span. **Limit:** retries and fan-out raise S(d) during incidents, exactly when detail matters; budget for the incident peak, not the average.

**E-O8 Request overhead of instrumentation.** Measured, never estimated:

```latex
\Delta L_q(d) = Q_q\big(L \mid d\big) - Q_q\big(L \mid D1\big)
```

- **Variables:** latency quantiles from the same load test at depth d and at D1 (MEASURED, Measurement M-71 method).
- **Use:** if ΔL\_q(d) fits inside the route's hop budget (Measurement M-41), detail stays; if not, lower depth for that route only. **Limit:** overhead grows with spans per request, so re-measure after adding layers.

**E-O9 Kept storage.** With kept fraction k from tail sampling and retention R per class:

```latex
S_{store} = \sum_{\text{class}} V\, k_{class}\, R_{class}
```

- **Variables:** k\_class = kept fraction per class (errors, debug, slow, baseline) (MEASURED from sampler counters); R\_class DECLARED.
- **Use:** sizes trace storage and shows which class drives cost. **Limit:** an incident multiplies the error class's k; keep headroom for it.

### XI.3 Removing a layer of instrumentation entirely (OB-101, MUST)

1. Lower the depth by configuration first and run for the declared window.
2. Confirm E-O2 golden trees for the new depth, and E-O5 drill results.
3. Change the wrapper's minimum depth in the instrumentation library (one place), not feature code.
4. Update golden trees and keep the change behind the same review as any boundary change (two-person rule).

Error capture (Part IV), code location on remaining spans (Part III), redaction (Part IX) and keep-all-errors sampling (Part VIII) are never removed.

### XI.4 Automatic safety limit (OB-102, MUST)

Detail is the default, but it must never be what takes a system down. Two ceilings are declared per service, each with its source (Integration Contract 0.6):

| Ceiling | Measured by | Declared from |
| --- | --- | --- |
| `obs.ingest_ceiling` | Telemetry bytes per second from the service (E-O7), and collector queue fill | Collector and storage capacity at their maximum safe utilization (Measurement M-71) |
| `obs.overhead_ceiling` | Added latency from instrumentation (E-O8), measured continuously by comparing sampled requests at the active depth and at D1 | The share of the route's hop budget allowed for telemetry (Measurement M-41) |

```text
ceiling exceeded for longer than obs.breach_window
│
├── 1  lower depth ONE level for the affected routes only (D3 → D2, then D2 → D1)
├── 2  keep, at every level: error capture at origin, code location, redaction, keep-all-errors sampling
├── 3  alert the service owner with the measured values and the routes changed
├── 4  record the change on root spans (debug.depth) and in the audit log
└── 5  restore the previous depth automatically when both measures stay below the ceilings
       for obs.recovery_window; never silently stay lowered
```

The automatic step-down never goes below D1, never disables the instrumentation library, and never overrides an authorized per-request debug flag (Part I.2).

## Part XII: Rules for AI Code Generators and Pre-Merge Checks

When most code is written by agents, the trace is how humans review behaviour. Agents therefore never write instrumentation by hand; they use the library, and CI proves the result with golden trees.

### XII.1 Agent rules (OB-110, MUST)

```text
AN AGENT WRITING OR CHANGING CODE MUST
├── use only src/infra/observability/instrument for spans, events, snapshots, errors, logs and task launches
├── never import the tracing SDK, logger or exporter directly in feature code
├── create errors only through the library's constructors (stack at creation, Part IV.3)
├── wrap every new role file (R01 to R19) so its span appears in the golden tree
├── update the feature's golden span tree in the same change and run the golden-tree test
├── add one error-path test per new port or adapter (Part X.2)
├── classify every new attribute by data class before recording it (Part IX)
└── stop and ask when a requirement would need an attribute that the redaction policy forbids

AN AGENT MUST NOT
├── remove, lower or skip a wrapper to make a test pass
├── catch an error without recording or returning it (OB-34)
├── start concurrent work with bare language primitives (Part VI.1)
└── put identifiers, user input or values into span names or log message templates
```

### XII.2 Pre-merge checklist (OB-111, MUST)

- [ ] All spans created through the instrumentation library; SDK imports only in `src/infra/observability/`
- [ ] Golden span trees updated and passing for every changed route, consumer and lifecycle
- [ ] Every span carries `code.function.name`, `code.file.path`, `code.line.number`; resource carries `service.version` and `app.build.revision`
- [ ] Error-path tests pass: one exception at origin with stack, ancestors flagged, no duplicates, trace kept
- [ ] No swallowed errors; no bare concurrency; no prints
- [ ] New attributes classified; redaction tests pass; no new layer-2 redaction counts in the test collector
- [ ] Async hops carry context through outbox rows and message headers; consumer spans attach to their message's context
- [ ] Log lines use constant templates and carry trace, span, code and error fields

### XII.3 CI gates (OB-112, MUST)

| Check | How | Fails on |
| --- | --- | --- |
| SDK import boundary | Import lint (Structure Contract T-02 tooling) | Tracing or logging SDK imported outside the observability library |
| Golden trees | End-to-end tests with in-memory exporter | Missing, extra or re-parented span; missing code attributes |
| Error paths | Injected real failures per port | Any X.2 assertion |
| Swallowed errors and bare concurrency | Language lint rules | Empty catch, discarded error, bare concurrency primitive |
| Redaction | Attribute fuzzing with declared secret patterns | Any secret pattern reaching the exporter |
| Old attribute names | Lint | `code.lineno`, `code.filepath`, `code.function`, `code.namespace` |

## Part XIII: Edge Cases That Break Span Trees

| Situation | What you see | Resolution | Rule |
| --- | --- | --- | --- |
| Work started with a bare concurrency primitive | Orphan spans or a tree that stops halfway | Launch helpers that carry context; lint for bare primitives | VI.1, E-O1 |
| Async/await or callback loses the active context | Child spans appear as new roots | Context passed explicitly into the wrapper; tests assert parentage | II.5, X.1 |
| A proxy or gateway strips `traceparent` | Every request at a service starts a new trace | Gateway allow-lists trace headers; completeness check flags the hop | E-O2 |
| Services sample differently at the head | Parent kept, child dropped, or the reverse | Head sampling always-on, parent-based; decisions only at the tail | VIII.1 |
| Spans of one trace reach different tail-sampling instances | Partial traces; errors sometimes dropped | Trace-ID load balancing in tier 1 | OB-70 |
| Trace longer than `decision_wait` | Late spans missing from kept traces | Raise `decision_wait` from measured durations; long processes split into linked traces | OB-72, VI.4 |
| Very large trace (batch job, deep fan-out) | Trace viewer truncates or rejects it | One child span per item up to a declared limit, then counters; batch runs as linked traces per chunk | VI.3 |
| Span never ended | Spans missing or unbounded durations; memory growth | Wrapper ends spans on every path; leak counter | II.5 |
| Same error recorded at every layer | Many exception events, unclear origin | Record once, mark recorded, ancestors only flag | IV.2 |
| Error converted to a value and returned as success | Green trace for a failed request | Typed results; lint for swallowed errors; status follows result kind | IV.4 |
| Panic in a background task | Process crash without a trace, or a silent failure | Task wrappers recover, record with stack, mark root | OB-33 |
| Clock skew between hosts | Child spans appear to start before parents | Durations from each host's monotonic clock; skew monitored (Measurement M-113) | VIII |
| Recursion or loops creating spans per iteration | Huge traces | Loop bodies get one span per batch plus counts, unless a declared exception | II.2 |
| Generated code or library frames on top of the stack | Error origin points at library code | Top application frame recorded as origin location; full stack kept | IV.1 |
| Inlined or optimized frames | Stack line slightly off | Builds keep line tables; release builds tested by the location test | III.2 |
| Retries hide the first failure | Only the final success is visible | Each attempt is a span; recovered errors are events on the parent | II.4, IV.5 |
| Telemetry backend outage | Missing data during an incident | Bounded buffers, drop counters and alerts; never block requests | OB-73 |
| Secret appears in an exception message | Leak into trace storage | Exception messages pass the same scrubber; layer-2 counters | IX.1 |

### XIII.2 Production cases

| Situation | What you see | Resolution | Rule |
| --- | --- | --- | --- |
| A trace exceeds the trace store's or viewer's span or size limit | Trace rejected or truncated exactly when the request was complex | Per-trace span budget enforced by the library: beyond it, children become counters on their parent and the root records `trace.truncated`; error spans are always kept inside the budget | II.2, VIII |
| Sampling policy changed during an incident | Some error traces missing for the change window | Policy changes are audited and versioned; keep-all-errors cannot be removed by a change; the error index flags gaps in kept traces | VIII.2, IV.7 |
| Collector restarts while traces wait for a decision | Pending traces lost, including errors | Graceful shutdown flushes pending traces as kept; restarts are rolling; lost-trace counters alert | OB-70, OB-73 |
| Trace store unavailable during an incident | Nothing to look at when it matters | Collector buffers to disk within a declared limit; structured logs carry trace, span, code and error fields so they alone lead to the failing line | VII.1 |
| A user report without a trace ID | No direct link into traces | Every response carries `X-Trace-Id`; user-facing errors show a short reference that maps to it; search by tenant, route and time window, then by error fingerprint | VII.1, IV.7 |
| One trace contains two builds (deploy during a request) | Spans from different code versions | Each span carries its own `service.version` and `app.build.revision`; the source link uses the span's revision, not the root's | III.1, III.3 |
| An attribute starts carrying unique values | Index and storage cost explode | Attribute allow-list and cardinality counters; offending key dropped in the collector and reported | IX.2 |
| Error messages contain identifiers | Every occurrence gets a new fingerprint; the error index floods | Fingerprint uses error type and origin location only, never the message; message templates are constant | IV.7, VII.1 |
| Debug flag used by many requests at once | Telemetry load surge | Debug flags are rate-limited per principal and counted against the ingest ceiling | I.2, XI.4 |
| A batch span covers several tenants | Cross-tenant data visible to a tenant-scoped viewer | Batch spans carry counts only; per-item child spans carry their own tenant; viewers filter by tenant | VI.2, IX.3 |
| Telemetry for a tenant must stay in a region | Spans exported to a central store elsewhere | Collectors and stores are regional; routing follows the tenant's allowed regions (Data Contract DC-78) | IX.3 |

## Appendix

### A.1 Instrumentation library interface

The one library (OB-03) exposes these operations in every runtime, with the same names and behaviour. Feature code uses nothing else for telemetry.

| Operation | Does | Contract rules |
| --- | --- | --- |
| `span(name, minDepth, fn)` | Opens a span if the active depth allows, records code location, runs `fn`, records or flags its error, ends the span on every path | OB-03, OB-13, OB-20, OB-21, OB-30, OB-31 |
| `wrapRole(role, fn)` | Same as `span`, named and attributed from the feature's declared role | OB-11, OB-90 |
| `newError(type, message, cause?)` | Creates an error with the stack captured here | OB-32 |
| `fromExternal(err)` | Wraps an error entering from a library, runtime or remote call, capturing the stack at this boundary | OB-32a |
| `event(name, attrs)` | Adds a span event after redaction | OB-40, OB-80 |
| `snapshot(point, values)` | Adds a value snapshot at D3, redacted by data class | OB-41, OB-42 |
| `launch(fn)` | Starts concurrent work carrying the current context; records panics | OB-33, OB-50 |
| `log(level, template, attrs)` | Writes a structured log carrying trace, span, code and error fields | OB-60 |
| `activeDepth()` | Returns the depth in force for this request | OB-01, OB-02 |

How each runtime implements these (frame inspection, context carrier, cleanup) is an internal detail of the library, tested by Part X.

### A.3 Changes needed in Testing Contract 3.0 to match this contract

| Testing Contract 3.0 says | Conflicts with | Change needed |
| --- | --- | --- |
| Never use synthetic mock adapters | Structure Contract Invariant A allows fake adapters that pass the port's conformance suite | Fakes allowed in unit tiers only, and only after passing the same conformance suite as the real adapter; integration tiers use real infrastructure |
| Polling loops sleep a fixed second | Its own rule: bounded retry with exponential backoff | Harness polling uses backoff and a declared total timeout |
| Fixed numbers: unit tests under 1 ms, p95 under 250 ms, 0.00% errors | Integration Contract 0.6: no assumed values | Each becomes a declared parameter with a source (Measurement M-R2) |
| Harness calls `127.0.0.1` | Its own SSRF rule against loopback | Harness resolves the declared test hostname, as its Part IV table already requires |
| No telemetry tier | This contract, Part X | Add a telemetry tier: golden span trees and error-path telemetry tests, run with the end-to-end tier |
| Load tests report p50, p95, p99 only | Measurement M-02, M-03 | Report quantiles with confidence bounds and the sample size used |