# Feature Implementation Guide: Design Patterns

The 21 system design patterns the shared kernel provides, with a failure analysis for each.

- **Scope:** the 21 system design patterns, grouped into protecting outbound calls, protecting the service, data access, exactly-once effects, coordination, and lifecycle; where each pattern belongs, including resilience composition pipelines; and a failure map.
- **Pattern identifiers:** Pattern 1 to Pattern 21.
- **Pattern format:** every pattern has the problem, the solution, when to use it, when not to, where it lives, its function structure, and a failure analysis (failures it handles, failures it causes when misused, configuration, signals, and how to test it).
- **Notation:** `name(params) → Return` is a function; indented children are the functions it calls, in execution order; `(error path)` and `(rejected path)` group functions that run only on failure or refusal. Tags: `[trace]` tracing, `[error]` errors, `[log]` logging, `[metric]` metrics, `[kernel]` shared kernel, `[cross]` another file or feature, `[v2.2]` depends on the proposed v2.2 contract amendments. Full notation is in [Foundations, Section 1](README-1-foundations.md#1-how-to-read-this-guide).
- **Language:** none assumed. Every structure here is a function structure, not code.

---

## Contents

- [1. Overview](#1-overview)
- [2. Patterns](#2-patterns)
   - [2.1 Protecting outbound calls](#21-protecting-outbound-calls)
   - [2.2 Protecting the service](#22-protecting-the-service)
   - [2.3 Data access](#23-data-access)
   - [2.4 Exactly-once effects](#24-exactly-once-effects)
   - [2.5 Coordination](#25-coordination)
   - [2.6 Lifecycle](#26-lifecycle)
- [3. Where each pattern belongs](#3-where-each-pattern-belongs)
   - [3.1 Placement by location](#31-placement-by-location)
   - [3.2 Composition pipelines](#32-composition-pipelines)
- [4. Failure map](#4-failure-map)
- [5. Related guides](#5-related-guides)

---

## 1. Overview

The shared kernel provides 21 system design patterns. Each one solves a specific failure mode of distributed systems, and each one causes harm when used in the wrong place. This guide describes each pattern on its own terms; [Section 3](#3-where-each-pattern-belongs) says where each one belongs, and [Section 4](#4-failure-map) maps failures to patterns.

The patterns fall into six groups.

- **Protecting outbound calls:** 1 Timeout, 2 Retry with backoff and jitter, 3 Retry budget, 4 Circuit breaker, 5 Bulkhead, 6 Fallback, 7 Hedged requests
- **Protecting the service:** 8 Rate limiting, 9 Load shedding, 10 Backpressure
- **Data access:** 11 Cache-aside with single-flight, 12 Optimistic concurrency, 13 Unit of work
- **Exactly-once effects:** 14 Idempotency key, 15 Transactional outbox, 16 Idempotent consumer, 17 Dead-letter queue
- **Coordination:** 18 Saga, 19 Leader election with fencing
- **Lifecycle:** 20 Health checks, 21 Graceful shutdown

Each pattern is described the same way: the problem, the solution, when to use it, when not to, where it lives, its function structure, and a failure analysis covering the failures it handles, the failures it causes when misused, configuration, signals to watch, and how to test it. Database, messaging, networking, infrastructure, and deployment patterns have their own guides, listed in [Section 5](#5-related-guides).

## 2. Patterns

### 2.1 Protecting outbound calls

#### Pattern 1: Timeout

**Problem.** A dependency that hangs, rather than failing, holds a request open indefinitely. Nothing downstream ever records a failure, so nothing reacts.

**Solution.** Bound every outbound call by the smaller of a fixed limit and the time remaining before the request's deadline, and cancel the call when that time is up.

- **Use when:** every outbound call, without exception.
- **Do not use:** a fixed timeout that ignores the request deadline.
- **Lives in:** `kernel/resilience/timeout`, applied innermost in every adapter pipeline.

```
withTimeout(port, limit) → Port
└── executeWithTimeout(fn, ctx, limit) → Result
    ├── effectiveTimeout(limit, ctx) → Duration                 [kernel]
    ├── cancellationFor(ctx) → CancellationSignal               [kernel]
    ├── fn(signal)
    └── (error path)
        ├── retryablePortError("timeout")                       [error]
        ├── addSpanEvent(span, "timeout", {limitMs})            [trace]
        └── incrementCounter("resilience.timeouts", attrs)      [metric]
```

**Failure analysis**

- **Failures it handles**
  - A dependency that accepts the connection and then never responds.
  - A slow query or call that would otherwise hold a worker, a connection, and the caller's request indefinitely.
  - A request that continues working after its caller has already given up, wasting capacity on an answer nobody will read.
- **Failures it causes when misused**
  - A timeout longer than the caller's deadline: work continues after the caller has left, and capacity is consumed for nothing.
  - A timeout shorter than the dependency's normal latency: healthy calls fail, retries multiply, and load rises.
  - A timeout without cancellation: the caller stops waiting but the work keeps running in the background.
- **Configuration**
  - Set the fixed limit near the dependency's 99th-percentile latency plus a margin, never above the route's timeout budget.
  - Keep a small safety margin before the deadline so the error can still be returned in time.
- **Signals**
  - `resilience.timeouts` by dependency, and the share of calls that time out.
  - Latency percentiles approaching the limit, which indicate the limit is too tight or the dependency is degrading.
- **How to test**
  - Inject a dependency that never responds; the call must fail with `timeout` within the limit.
  - Start a call with an almost-expired deadline; it must fail with `deadlineExceeded` without calling.

#### Pattern 2: Retry with backoff and jitter

**Problem.** Many failures are transient: a dropped connection, a brief overload, a leader election in the dependency. Failing the whole request on the first transient error is unnecessary.

**Solution.** Retry, but only when all four conditions hold: the error is retryable, repeating the call is safe (a read, or a write carrying an idempotency key), there is enough time left before the deadline, and the retry budget (Pattern 3) allows it. Delays grow exponentially with random jitter, so that many callers do not retry in lockstep. A `Retry-After` hint from the dependency is always respected.

- **Use when:** reads, and writes that carry an idempotency key, outside a database transaction.
- **Do not use:** inside a database transaction, where a retried statement may run on a connection whose transaction is already gone; on writes without an idempotency key; at ingress.
- **Lives in:** `kernel/resilience/retry`.

```
createRetryPolicy(config) → RetryPolicy
    config: maxAttempts · baseDelay · maxDelay · retryOn(err)

withRetry(port, policy, budget) → Port
└── executeWithRetry(fn, policy, budget, ctx, span) → Result
    ├── fn()
    ├── shouldRetry(err, ctx, attempt, policy) → bool           [error]
    │   ├── isRetryable(err) → bool                             [kernel]
    │   ├── isSafeToRepeat(operation, ctx) → bool
    │   ├── withinMaxAttempts(attempt, policy) → bool
    │   └── remainingTime(ctx) → Duration                       [kernel]
    ├── budget.tryAcquire() → bool                              (Pattern 3)
    ├── computeBackoff(attempt, policy, err) → Duration
    │   ├── exponentialDelay(attempt, base, max) → Duration
    │   ├── fullJitter(delay) → Duration
    │   └── respectRetryAfter(err, delay) → Duration
    ├── sleepUntil(delay, ctx) → void
    ├── addSpanEvent(span, "retry", {attempt, delayMs, code})   [trace]
    ├── incrementCounter("resilience.retries", attrs)           [metric]
    └── (error path)
        └── addSpanEvent(span, "retry.exhausted" | "retry.budget_exhausted")   [trace]
```

**Failure analysis**

- **Failures it handles**
  - Dropped connections, connection resets, and brief network partitions.
  - Short overloads that return 429 or 503 and recover within seconds.
  - A dependency failover or leader election that makes a few calls fail.
- **Failures it causes when misused**
  - **Duplicate side effects:** retrying a write without an idempotency key can charge, send, or create twice.
  - **Broken atomicity:** retrying a statement inside a transaction runs it on a new connection outside the original transaction.
  - **Retry storms:** retries at several layers multiply load on a dependency that is already struggling.
  - **Lockstep retries:** without jitter, many callers retry at the same instant and recreate the overload.
  - **Retrying permanent errors:** wasted time and load for a call that can never succeed.
- **Configuration**
  - Two or three attempts is usually enough; more attempts mainly add latency.
  - Base delay of tens of milliseconds, a maximum delay well below the timeout budget, full jitter.
  - Retry only on errors classified as retryable; always honor `Retry-After`.
- **Signals**
  - `resilience.retries` by dependency and attempt number; a rising share of second and third attempts means the dependency is degrading.
  - Span events `retry.exhausted` and `retry.budget_exhausted`.
- **How to test**
  - Fail the first attempt with a retryable error; the second must succeed and exactly one side effect must occur.
  - Fail with a permanent error; no retry may happen.
  - Run a write without an idempotency key; no retry may happen.

#### Pattern 3: Retry budget

**Problem.** Fixed retry counts multiply across layers. Three retries at each of four hops can turn one request into dozens on the deepest service, which is how retry storms turn a partial outage into a total one.

**Solution.** Allow retries only up to a fixed share of normal traffic, for example ten percent, with a small minimum per second. When the budget is spent, failures are returned immediately instead of retried.

- **Use when:** together with every retry policy.
- **Do not use:** as a replacement for checking whether a retry is safe.
- **Lives in:** `kernel/resilience/retry`.

```
createRetryBudget(ratio, minPerSecond) → RetryBudget
├── recordRequest() → void
├── tryAcquire() → bool
│   ├── currentRequestRate() → number
│   ├── currentRetryRate() → number
│   └── allowedRetries(ratio, minPerSecond) → number
└── (rejected path)
    └── incrementCounter("resilience.retry_budget.exhausted", attrs)   [metric]
```

**Failure analysis**

- **Failures it handles**
  - Retry amplification across layers during a widespread outage.
  - A dependency being pushed from partial failure into total failure by retry traffic.
- **Failures it causes when misused**
  - A ratio set too low: transient errors that a retry would have hidden reach users.
  - A budget shared across unrelated dependencies: one failing dependency exhausts the budget for all.
- **Configuration**
  - A ratio around 10 percent of requests, with a small minimum per second so low-traffic services can still retry.
  - One budget per dependency.
- **Signals**
  - `resilience.retry_budget.exhausted`; sustained exhaustion means the dependency is failing broadly, not transiently.
- **How to test**
  - Fail every call to a dependency under load; retries must stop at the budget and total calls must stay close to request volume.

#### Pattern 4: Circuit breaker

**Problem.** When a dependency is clearly failing, continuing to call it wastes the caller's time and resources, and the extra load prevents the dependency from recovering.

**Solution.** Measure outcomes over a rolling window. When the failure rate passes a threshold, open the circuit and reject calls immediately. After a cooling period, allow a few probe calls through; their results decide whether to close the circuit or open it again. Only infrastructure failures (timeouts, connection errors, server errors) and very slow calls count. A business rule rejection means the dependency is working correctly and must never open the circuit.

- **Use when:** calls to external systems, caches, storage, search, and database reads outside a transaction.
- **Do not use:** per statement inside a database transaction; on in-process calls between features.
- **Lives in:** `kernel/resilience/circuitBreaker`.

```mermaid
stateDiagram-v2
    [*] --> Closed
    Closed --> Open : failure rate above threshold
    Open --> HalfOpen : open duration elapsed
    HalfOpen --> Closed : probe calls succeed
    HalfOpen --> Open : probe calls fail
```

```
createCircuitBreaker(name, config) → Breaker
    config: failureRateThreshold · minimumCalls · rollingWindow
            openDuration · halfOpenMaxCalls · slowCallThreshold

withCircuitBreaker(port, breaker) → Port
└── executeWithBreaker(fn, breaker, span) → Result
    ├── breaker.allowRequest() → Allow | Reject
    │   ├── currentState() → Closed | Open | HalfOpen
    │   ├── openDurationElapsed() → bool
    │   └── tryAcquireHalfOpenSlot() → bool
    ├── (rejected path)
    │   ├── circuitOpenError(name)                              [error]
    │   ├── addSpanEvent(span, "circuit.rejected")              [trace]
    │   └── incrementCounter("resilience.circuit.rejected")     [metric]
    ├── fn()
    └── breaker.recordOutcome(result, durationMs) → void
        ├── shouldCount(err) → bool                             (infrastructure failures only)
        ├── isSlowCall(durationMs) → bool
        ├── rollingWindow.add(outcome) → void
        └── evaluateTransition() → void
            ├── failureRate() → percent
            └── transitionTo(state) → void
                ├── onStateChange(from, to)
                ├── logWarn(ctx, "circuit state change", {name, from, to})   [log]
                ├── setGauge("resilience.circuit.state", state, {name})      [metric]
                └── addSpanEvent(span, "circuit.transition", {from, to})     [trace]
```

**Failure analysis**

- **Failures it handles**
  - A dependency that is down or severely degraded: callers fail fast instead of waiting for timeouts.
  - Thread, connection, and memory exhaustion caused by many callers waiting on a dead dependency.
  - Slow recovery of a dependency that keeps receiving full traffic while it restarts.
- **Failures it causes when misused**
  - **Counting business errors:** validation failures or business rejections open the circuit for a healthy dependency.
  - **Thresholds on tiny samples:** a few failures at low traffic open the circuit; always require a minimum number of calls.
  - **One breaker for many endpoints:** a single failing endpoint blocks every endpoint of that dependency.
  - **Breaker per statement inside a transaction:** a statement is rejected midway, the transaction aborts in an unexpected state.
  - **Half-open floods:** too many probe calls overwhelm a dependency that has just recovered.
- **Configuration**
  - Failure-rate threshold around 50 percent over a rolling window of tens of seconds, with a minimum of 20 or more calls.
  - Open duration of several seconds, a handful of half-open probes.
  - Slow-call threshold near the dependency's timeout.
- **Signals**
  - `resilience.circuit.state` per breaker, state transitions in logs, and `resilience.circuit.rejected`.
  - Frequent open and close cycles (flapping) indicate thresholds that are too sensitive.
- **How to test**
  - Fail a dependency until the threshold; the next call must be rejected without reaching the dependency.
  - Restore the dependency; after the open duration, probes must succeed and the circuit must close.
  - Return business errors at a high rate; the circuit must stay closed.

#### Pattern 5: Bulkhead

**Problem.** If one dependency slows down, calls to it pile up and consume every available worker or connection, so calls to healthy dependencies starve as well.

**Solution.** Give each dependency a fixed number of concurrent slots and a small waiting queue. When the slots are full, reject quickly instead of waiting indefinitely. A database connection pool is a bulkhead.

- **Use when:** every external dependency, and the database pool.
- **Do not use:** a single shared pool across unrelated dependencies.
- **Lives in:** `kernel/resilience/bulkhead`.

```
createBulkhead(name, maxConcurrent, maxQueue) → Bulkhead

withBulkhead(port, bulkhead) → Port
└── executeWithBulkhead(fn, bulkhead, ctx, span) → Result
    ├── acquirePermit(ctx) → Permit | Rejected
    │   └── waitForPermit(until: ctx.deadline) → Permit | Rejected
    ├── (rejected path)
    │   ├── overloaded(retryAfter)                              [error]
    │   └── incrementCounter("resilience.bulkhead.rejected")    [metric]
    ├── fn()
    ├── releasePermit(permit) → void
    └── setGauge("resilience.bulkhead.in_use", inUse, {name})   [metric]
```

**Failure analysis**

- **Failures it handles**
  - One slow dependency consuming every worker or connection and starving calls to healthy dependencies.
  - Database pool exhaustion spreading from one slow query pattern to every request.
- **Failures it causes when misused**
  - A limit too small: healthy traffic is rejected as overloaded.
  - A long waiting queue: requests wait their whole deadline in the queue and then fail anyway.
  - A pool size multiplied across many instances that exceeds what the database can accept.
- **Configuration**
  - Concurrency near peak throughput multiplied by typical latency, with headroom.
  - A short queue; waiting is always bounded by the request deadline.
  - Database pool sizes allocated from a fleet-wide budget, not chosen per service.
- **Signals**
  - `resilience.bulkhead.in_use` approaching the limit, and `resilience.bulkhead.rejected`.
- **How to test**
  - Make one dependency slow under load; calls to other dependencies must keep their normal latency.

#### Pattern 6: Fallback

**Problem.** Some failures are better answered with a degraded result than with an error: a recommendation list, a cached profile, or "accepted, will complete later."

**Solution.** When a call fails in a specific, expected way, return a substitute instead: a cached value, a safe default, or a deferred-completion acknowledgement. The fallback is always recorded so degraded responses are visible.

- **Use when:** a degraded answer is genuinely more useful than an error, and the caller can tolerate it.
- **Do not use:** for writes whose result the caller relies on; to hide failures that should be fixed.
- **Lives in:** `kernel/resilience/fallback`.

```
withFallback(port, fallbackFn, when) → Port
└── executeWithFallback(fn, fallbackFn, when, span) → Result
    ├── fn()
    ├── when(err) → bool
    ├── fallbackFn(err)
    ├── addSpanEvent(span, "fallback.used", {reason})           [trace]
    └── incrementCounter("resilience.fallbacks", attrs)         [metric]
```

**Failure analysis**

- **Failures it handles**
  - A non-essential dependency failing while the main response can still be produced.
  - A dependency outage where a slightly stale answer is acceptable.
- **Failures it causes when misused**
  - **Silent degradation:** fallbacks hide an outage for days because nothing records them.
  - **Wrong decisions:** a stale or default value is used for a decision that needed current data.
  - **Fallback on writes:** the caller believes an action happened when it did not.
- **Configuration**
  - Define explicitly which errors trigger the fallback; never fall back on validation or business errors.
  - Mark degraded responses so callers and dashboards can see them.
- **Signals**
  - `resilience.fallbacks` by dependency and reason; any sustained rate is an incident, not normal operation.
- **How to test**
  - Take the dependency down; the fallback result must be returned and recorded.
  - Return a business error; the fallback must not be used.

#### Pattern 7: Hedged requests

**Problem.** A small share of calls is much slower than the rest, and that tail latency dominates the experience of requests that make many calls.

**Solution.** If a read has not answered within a short delay (for example, its 95th-percentile latency), send a second copy to another instance and use whichever answers first, cancelling the other.

- **Use when:** idempotent reads with high tail latency, against replicated backends.
- **Do not use:** writes; dependencies that are already overloaded, because hedging can double their load.
- **Lives in:** `kernel/resilience/fallback`.

```
withHedging(port, hedgeDelay, maxHedges) → Port
└── executeHedged(fn, hedgeDelay, ctx, span) → Result
    ├── launchPrimary() → Attempt
    ├── launchHedgeAfter(hedgeDelay) → Attempt
    ├── firstSuccess(attempts) → Result
    ├── cancelOthers(attempts) → void
    └── addSpanEvent(span, "hedge.won", {attempt})              [trace]
```

**Failure analysis**

- **Failures it handles**
  - Tail latency caused by one slow replica, a garbage-collection pause, or a noisy neighbor.
- **Failures it causes when misused**
  - **Duplicate writes:** hedging a non-idempotent call performs it twice.
  - **Load amplification:** hedging against an overloaded dependency doubles its load exactly when it can least afford it.
  - **No cancellation:** the losing request keeps consuming capacity.
- **Configuration**
  - Hedge delay near the 95th-percentile latency, at most one hedge, and a cap on the share of hedged requests.
- **Signals**
  - Share of hedged requests and which attempt won; a high hedge rate means the delay is too low.
- **How to test**
  - Make one replica slow; the hedge must win, the slow call must be cancelled, and total calls must stay within the cap.

### 2.2 Protecting the service

#### Pattern 8: Rate limiting

**Problem.** One busy tenant, user, or client can consume capacity that others need. In the other direction, calling a third-party system faster than its quota allows gets the caller blocked.

**Solution.** A token bucket per key (tenant, user, or calling service) allows short bursts while enforcing an average rate. Requests over the limit are rejected with a retry hint. The same mechanism, applied on the client side, keeps outbound calls within a dependency's quota.

- **Use when:** at ingress, per tenant or caller; on outbound calls to rate-limited third parties.
- **Do not use:** as a substitute for load shedding, since rate limits protect fairness rather than capacity.
- **Lives in:** `kernel/resilience/rateLimit`.

```
createTokenBucket(rate, burst) → Bucket
createRateLimiter(policyResolver, bucketStore) → RateLimiter
├── resolveKey(principal, tenant, route) → string
├── resolvePolicy(key, rateClass) → {rate, burst}
├── tryConsume(key, cost) → Allowed | Limited(retryAfter)
│   ├── refill(bucket, now) → Bucket
│   └── consume(bucket, cost) → Allowed | Limited
├── syncWithShared(key) → void
└── (rejected path)
    ├── rateLimited(retryAfter)                                 [error]
    └── incrementCounter("ingress.rate_limited", {rateClass})   [metric]

withClientRateLimit(port, limiter) → Port
```

**Failure analysis**

- **Failures it handles**
  - One tenant or client consuming capacity intended for everyone.
  - Abusive or runaway clients (a retry loop, a misconfigured script).
  - Being blocked by a third party for exceeding its quota.
- **Failures it causes when misused**
  - Limits enforced only per instance: the real limit grows with every instance added.
  - Limits keyed on values a caller controls, which can be rotated to bypass the limit.
  - Rejections without `Retry-After`, which invite immediate retries.
- **Configuration**
  - Key on authenticated identity (tenant, principal, or calling service), never on raw headers.
  - Sync local buckets with a shared store periodically for fleet-wide accuracy.
- **Signals**
  - `ingress.rate_limited` by rate class; a single tenant dominating rejections indicates abuse or a client bug.
- **How to test**
  - Exceed the limit for one key; that key must be rejected with `Retry-After` while other keys are unaffected.

#### Pattern 9: Load shedding

**Problem.** Near full capacity, a service that accepts every request slows down for everyone, and eventually fails for everyone.

**Solution.** Track how many requests are in flight against a limit that adapts to observed latency. When the limit is reached, refuse low-priority work first, so critical work keeps completing.

- **Use when:** at ingress of every service.
- **Do not use:** a fixed concurrency number chosen by guesswork; shedding health checks.
- **Lives in:** `kernel/resilience/loadShedding`.

```
createAdaptiveLimiter(config) → Limiter
├── admit(priority) → Admitted | Shed
│   ├── currentLimit() → int
│   ├── inFlight() → int
│   └── priorityAllows(priority, inFlight, limit) → bool
├── onComplete(latencyMs, outcome) → void
│   └── adjustLimit(latencyMs) → void
└── (rejected path)
    ├── overloaded(retryAfter)                                  [error]
    └── incrementCounter("ingress.shed", {priority})            [metric]

requestPriority(route, principal) → Critical | Normal | Background
```

**Failure analysis**

- **Failures it handles**
  - Overload that would otherwise raise latency for every request until the service collapses.
  - Traffic spikes beyond provisioned capacity.
- **Failures it causes when misused**
  - Shedding health checks: the orchestrator removes healthy instances, making the overload worse.
  - Shedding critical work before background work.
  - A fixed limit that is wrong after any change in hardware or code.
- **Configuration**
  - Assign priorities per route; health and critical routes are never shed.
  - Use an adaptive limit based on observed latency rather than a fixed number.
- **Signals**
  - `ingress.shed` by priority, the current adaptive limit, and in-flight requests.
- **How to test**
  - Drive load above capacity; background requests must be shed first and critical-request latency must stay within its objective.

#### Pattern 10: Backpressure

**Problem.** An event consumer that keeps pulling messages while its downstream dependency is failing either piles up retries in memory or floods the dead-letter queue with messages that would have succeeded a minute later.

**Solution.** Bound consumer concurrency, schedule retries with backoff instead of retrying immediately, and pause consumption while a downstream circuit breaker is open. The backlog then waits safely in the durable log.

- **Use when:** every event consumer.
- **Do not use:** unbounded in-memory buffers as a substitute.
- **Lives in:** `kernel/consistency/consumer`.

```
createConsumerController(config) → Controller
├── setConcurrency(perPartition) → void
├── pauseWhen(condition) → void
│   └── downstreamCircuitOpen() → bool
├── resume() → void
├── scheduleRetry(delivery, delay) → void
├── backoffFor(attempt) → Duration
└── setGauge("messaging.consumer.paused", state)                [metric]
```

**Failure analysis**

- **Failures it handles**
  - A consumer buffering unbounded work in memory while its downstream is failing, then crashing and losing it.
  - Dead-letter queues filling with messages that would have succeeded a minute later.
  - A consumer hammering a dependency that is already down.
- **Failures it causes when misused**
  - Pausing without alerting: lag grows silently until retention expires and messages are lost.
  - Concurrency per message on ordered data: events for the same entity are processed out of order.
- **Configuration**
  - Concurrency per partition (or per key) wherever ordering matters.
  - Log retention comfortably longer than the longest pause you can tolerate.
- **Signals**
  - Consumer lag, `messaging.consumer.paused`, and the age of the oldest unprocessed message.
- **How to test**
  - Open the downstream circuit; consumption must pause, lag must grow, and processing must resume without loss once it closes.

### 2.3 Data access

#### Pattern 11: Cache-aside with single-flight

**Problem.** Reading the same data from the database again and again is slow and expensive. Naive caching introduces its own failures: when a popular entry expires, thousands of requests miss at once and hit the database together (a cache stampede).

**Solution.** Read from the cache first. On a miss, only one request per key loads from the source (single-flight); the others wait for its result. Entries expire with random jitter, so they do not all expire at the same moment. Slightly stale entries can be served while a background refresh runs. A cache failure is treated as a miss, never as an error.

- **Use when:** frequently read data that tolerates brief staleness.
- **Do not use:** on write paths; for data where a stale value would cause an incorrect decision.
- **Lives in:** `kernel/resilience/cache`.

```
withCache(port, cachePort, keyFn, ttlPolicy) → Port
└── readThrough(key, loader, ctx, span) → Result
    ├── cachePort.get(key) → Value | Miss                       [cross]
    ├── isFresh(entry, now) → bool
    ├── isStaleAllowed(entry, now) → bool
    ├── staleWhileRevalidate(key, loader) → void
    ├── singleFlight(key, loader) → Result
    │   ├── joinInFlight(key) → Pending | none
    │   └── registerInFlight(key, pending) → void
    ├── loader() → Result
    ├── cachePort.set(key, value, jitteredTtl(ttl))             [cross]
    ├── negativeCache(key, shortTtl) → void                     (for NotFound)
    ├── setSpanAttributes(span, {cache.result})                 [trace]
    └── incrementCounter("cache.lookups", {result})             [metric]

jitteredTtl(ttl) → Duration
invalidate(keys) → void
```

**Failure analysis**

- **Failures it handles**
  - Database load from repeated reads of the same data.
  - Cache stampedes when a popular entry expires.
  - Read latency during short database slowdowns, when stale values are allowed.
- **Failures it causes when misused**
  - **Stale decisions:** a cached value is used for a decision that required current data.
  - **Cache as a hard dependency:** a cache outage fails reads instead of falling through to the source.
  - **Unbounded keys:** keys built from user input fill memory and evict useful entries.
  - **Cross-tenant leaks:** keys without a tenant prefix return one tenant's data to another.
  - **Invalidation races:** updating the cache on write can store an older value after a newer one; delete instead.
- **Configuration**
  - Short TTLs with jitter; stale-while-revalidate only where staleness is explicitly acceptable.
  - Keys include tenant and schema version; invalidate by deleting after successful writes.
- **Signals**
  - `cache.lookups` by result (hit, stale, miss), `cache.failures`, and database load per read path.
- **How to test**
  - Expire a hot key under concurrent load; exactly one load must reach the source.
  - Take the cache down; reads must succeed from the source.

#### Pattern 12: Optimistic concurrency

**Problem.** Two writers read the same entity, both change it, and the second save silently overwrites the first.

**Solution.** Every entity carries a version number. A save succeeds only if the stored version still matches the version that was read, and increments it. If another writer got there first, the save reports a conflict, and the service reloads and decides again.

- **Use when:** every update to an owned entity.
- **Do not use:** last-write-wins updates on data that more than one writer can change.
- **Lives in:** the repository port and adapter (`saveIfVersion`), and `kernel/consistency/unitOfWork` for the retry.

```
saveIfVersion(entity, expectedVersion, tx) → Result<Entity, Conflict | PortError>   [v2.2]
├── executeCommand(FLOW_UPDATE_<ENTITY>_IF_VERSION, params, tx) → affectedRows
├── affectedRows == 1 → ok(entity with version + 1)
└── (error path)
    └── conflict()                                              [error]

retryTransaction(fn, ctx, span, policy) → Result                (see Pattern 13)
```

**Failure analysis**

- **Failures it handles**
  - Lost updates from concurrent writers.
  - Retries or redeliveries applying an older change on top of a newer one.
- **Failures it causes when misused**
  - Reading the version in one transaction and saving in another, which reopens the race.
  - Unbounded conflict retries on a very hot entity, which turns into a livelock.
  - Exposing conflicts to callers that the service could have resolved by reloading.
- **Configuration**
  - A small, bounded number of transaction retries, stopped by the request deadline.
  - For entities with very high write contention, redesign (split the entity or use append-only records) rather than retrying more.
- **Signals**
  - `service.conflict.retries` and `service.transaction.retries` per operation; a hot spot appears as one entity or operation dominating.
- **How to test**
  - Run two concurrent updates on the same version; exactly one must succeed, and the other must reload and reapply or report a conflict.

#### Pattern 13: Unit of work

**Problem.** A single business operation often changes several records: the entity, an outbox entry, an idempotency record. If some of those writes succeed and others fail, the system is left inconsistent.

**Solution.** Run all the writes of one operation inside a single transaction that commits or rolls back as a whole. When the transaction fails for a transient reason (a serialization failure, a lost connection, a version conflict), the service retries the **entire unit**, never a single statement.

- **Use when:** every write operation.
- **Do not use:** network calls to other systems inside the transaction; per-statement retries.
- **Lives in:** `kernel/consistency/unitOfWork`.

```
createUnitOfWork(connectionProvider) → UnitOfWork
run(fn, ctx, span) → Result
├── beginTransaction(ctx) → Tx
│   └── setStatementTimeout(tx, remainingTime(ctx)) → void
├── attachOutbox(tx) → void                                     [v2.2]
├── attachIdempotency(tx) → void                                [v2.2]
├── fn(tx)
├── commitTransaction(tx) → void
├── addSpanEvent(span, "tx.committed")                          [trace]
└── (error path)
    ├── rollbackTransaction(tx) → void
    └── addSpanEvent(span, "tx.rolled_back", {reason})          [trace]

retryTransaction(fn, ctx, span, policy) → Result
├── run(fn, ctx, span)
├── isTransientTransactionFailure(err) → bool
├── executeWithRetry(...)                                       [kernel]
├── addSpanEvent(span, "tx.retry", {attempt})                   [trace]
└── incrementCounter("service.transaction.retries", attrs)      [metric]
```

**Failure analysis**

- **Failures it handles**
  - Partial writes: the entity saved without its outbox entry or idempotency record.
  - Transient transaction failures (serialization failures, lost connections, deadlocks) that succeed on a full retry.
- **Failures it causes when misused**
  - **Network calls inside the transaction:** locks are held across a slow call, and the call cannot be rolled back.
  - **Long transactions:** lock contention, deadlocks, and replication lag grow with transaction length.
  - **Retrying single statements:** see Pattern 2.
- **Configuration**
  - A statement timeout derived from the remaining deadline.
  - Retry the whole unit only on failures classified as transient.
- **Signals**
  - Transaction duration percentiles, rollback reasons, and `service.transaction.retries`.
- **How to test**
  - Kill the connection midway through a unit; nothing must be visible, and a full retry must succeed.
  - Inject a serialization failure; the unit must be retried once and commit exactly one change.

### 2.4 Exactly-once effects

At-least-once delivery is the most any network can guarantee. These four patterns turn at-least-once delivery into an effectively-once outcome.

#### Pattern 14: Idempotency key

**Problem.** When a call times out, the caller does not know whether the action happened. Retrying without protection either loses the action or performs it twice.

**Solution.** Every write carries a key chosen by the caller. The first time a key is seen, the operation runs, and the key, a hash of the input, and the result are recorded in the same transaction as the change. Later requests with the same key and the same input receive the stored result without running again. The same key with different input is rejected as a caller error.

- **Use when:** every write, from every surface (HTTP header, event id, effect id, CLI flag).
- **Do not use:** keys generated by the server on behalf of the caller, since a retry would generate a new one.
- **Lives in:** `kernel/consistency/idempotency`.

```
get(key) → Result<Record | none, PortError>
record(tx, key, inputHash, result, ttl) → void
markInProgress(key, ttl) → Acquired | AlreadyInProgress
hashInput(input) → string

checkIdempotency(store, key, inputHash, span) → Stored | Proceed | Conflict | InProgress   [v2.2]
├── store.get(key)                                              [cross]
├── compareHash(record.hash, inputHash) → bool
├── addSpanEvent(span, "idempotency.hit" | "idempotency.miss" | "idempotency.conflict")   [trace]
├── incrementCounter("idempotency.hits", attrs)                 [metric]
└── (error path)
    └── addSpanEvent(span, "idempotency.lookup_failed")         [trace]
```

**Failure analysis**

- **Failures it handles**
  - A caller retrying after a timeout without knowing whether the first attempt succeeded.
  - Duplicate submissions from users, scripts, and message redelivery.
- **Failures it causes when misused**
  - Records that expire before the longest possible retry window, allowing a late retry to execute again.
  - Hashing only part of the input, so different requests are treated as duplicates.
  - Recording the key outside the transaction, so a crash leaves a key without a result or a result without a key.
- **Configuration**
  - Retention longer than the longest client retry window, typically at least 24 hours.
  - Mark keys as in progress so concurrent duplicates wait or receive `InProgress` instead of running twice.
- **Signals**
  - `idempotency.hits` and `idempotency.conflict` events; a high conflict rate indicates a client reusing keys incorrectly.
- **How to test**
  - Send the same request twice; one change must occur and both responses must match.
  - Send the same key with different input; the second must be rejected.

#### Pattern 15: Transactional outbox

**Problem.** Saving a change and then publishing an event are two separate operations. If the process crashes between them, the change is saved and nobody is ever told.

**Solution.** Write the event (or a scheduled effect) into an outbox table in the same transaction as the change. A separate relay reads committed outbox rows, publishes them to the durable log in order per entity, and marks them published. A crash at any point loses nothing; the relay simply resumes.

- **Use when:** every event a write produces, and every effect that must run after commit.
- **Do not use:** direct publishing to a broker from inside the service.
- **Lives in:** `kernel/consistency/outbox` and `src/infra/outbox/outbox.relay`.

```
outbox.add(tx, message) → void                                  [v2.2]
├── assignMessageId() → id
├── injectTraceContext(message, span)                           [trace]
└── insertOutboxRow(tx, message)                                (FLOW_INSERT_OUTBOX_RECORD)

startRelay(config) → RelayHandle
├── registerHealthCheck("outbox.relay", relayHealth)            [kernel]
└── loop relayCycle(ctx)

relayCycle(ctx) → void
├── withSpan("outbox.relay.cycle", ctx, PRODUCER, fn)           [trace]
│   ├── claimBatch(limit) → Row[]                               (oldest first, skip locked rows)
│   ├── groupByOrderingKey(rows) → Map<key, Row[]>
│   ├── publishGroup(key, rows) → Result                        (in sequence per key)
│   │   ├── toEnvelope(row) → Envelope
│   │   ├── linkSpan(span, row.traceparent)                     [trace]
│   │   └── producer.send(topic, key, envelope)                 [cross]
│   ├── markPublished(ids) → void
│   ├── releaseClaims(failedIds) → void
│   ├── setGauge("outbox.lag_seconds", oldestUnpublishedAge())  [metric]
│   └── (error path)
│       ├── computeBackoff(attempt) → Duration                  [kernel]
│       └── logWarn(ctx, "relay publish failed", fields)        [log]
└── idleWait(pollInterval) → void

stopRelay(handle, deadline) → void
├── stopClaiming() → void
└── finishInFlight(deadline) → void
```

**Failure analysis**

- **Failures it handles**
  - A crash between saving and publishing.
  - A broker outage: events wait in the outbox until the broker returns.
- **Failures it causes when misused**
  - A relay that publishes out of order for the same entity, so consumers see an older state last.
  - An unbounded outbox table during a long broker outage, which slows every write.
  - Several relays claiming the same rows, which multiplies duplicates (harmless only if consumers are idempotent).
- **Configuration**
  - Claim rows with skip-locked semantics, publish in sequence per ordering key, and prune published rows on a schedule.
  - Alert on outbox lag well before it threatens write performance.
- **Signals**
  - `outbox.lag_seconds` (age of the oldest unpublished row), relay publish failures, and table size.
- **How to test**
  - Kill the process between commit and publish; the event must be published exactly once after restart from the consumer's point of view.
  - Stop the broker; writes must still succeed and events must flow after it returns.

#### Pattern 16: Idempotent consumer

**Problem.** The relay and the broker both deliver at least once, so a consumer will sometimes receive the same message twice.

**Solution.** Record each processed message id in the same transaction as the state change it causes. A message whose id is already recorded is acknowledged and skipped. Old records are pruned once they are older than any possible redelivery.

- **Use when:** every event handler and every effect handler.
- **Do not use:** deduplication in memory, which is lost on restart.
- **Lives in:** `kernel/consistency/inbox`, used through the idempotency check in the service.

```
checkProcessed(tx, messageId, consumer) → bool
recordProcessed(tx, messageId, consumer) → void
pruneProcessed(olderThan) → count                               (scheduled job)
```

**Failure analysis**

- **Failures it handles**
  - At-least-once redelivery from the relay, the broker, or consumer rebalancing.
  - A consumer crash after processing but before committing its offset.
- **Failures it causes when misused**
  - Recording the message as processed in a separate transaction from the state change.
  - Pruning processed ids sooner than the broker could redeliver them.
- **Configuration**
  - Record processed ids in the same transaction; keep them longer than log retention.
- **Signals**
  - Duplicate-skip counts per consumer; a sudden rise points to rebalancing or relay problems.
- **How to test**
  - Deliver every message twice; each must cause exactly one state change.

#### Pattern 17: Dead-letter queue

**Problem.** Some messages can never be processed: malformed input, or a permanent rejection by a dependency. Retrying them forever blocks every message behind them in the same partition.

**Solution.** After a bounded number of attempts, or immediately for permanent failures, move the message to a dead-letter topic with its reason and trace, acknowledge it, and alert. A replay command can reprocess dead-lettered messages once the cause is fixed.

- **Use when:** every consumer.
- **Do not use:** for business rule rejections, which are valid outcomes and should be acknowledged normally.
- **Lives in:** `kernel/consistency/deadLetter`.

```
sendToDeadLetter(envelope, reason, attempt, ctx) → void
├── buildDeadLetterEnvelope(envelope, reason, attempt) → Envelope
├── injectTraceContext(envelope, span)                          [trace]
├── producer.send(deadLetterTopic, key, envelope)               [cross]
├── logWarn(ctx, "dead-lettered", {type, reason})               [log]
└── incrementCounter("messaging.dead_lettered", {type, reason}) [metric]

replayDeadLetters(filter, targetTopic, ctx) → count             (CLI command, audited)
├── readDeadLetters(filter) → Envelope[]
├── republish(envelope, targetTopic) → void
└── recordAudit(operator, filter, count)
```

**Failure analysis**

- **Failures it handles**
  - Poison messages blocking a partition indefinitely.
  - Permanent failures consuming retry capacity forever.
- **Failures it causes when misused**
  - **Silent data loss:** dead-lettered messages that nobody watches or replays.
  - **Dead-lettering business outcomes:** rejections that are valid results are treated as errors and lost from the normal flow.
  - Dead-lettering transient failures too early, turning a short outage into a manual recovery.
- **Configuration**
  - Dead-letter immediately only for malformed or permanently rejected messages; otherwise after the retry limit.
  - Include the reason, attempt count, original topic, and trace in every dead-letter entry.
- **Signals**
  - `messaging.dead_lettered` by type and reason; any non-zero rate should alert someone.
- **How to test**
  - Send a malformed message; it must be dead-lettered, the partition must continue, and a replay must reprocess it after a fix.

### 2.5 Coordination

#### Pattern 18: Saga

**Problem.** Some business processes span several features or systems and cannot run inside one transaction, for example reserving stock, charging a payment, and scheduling a shipment.

**Solution.** Model the process as an ordered sequence of steps, each run as its own transaction, with saved progress after every step. Each step is triggered by an effect, so a crash resumes from the last saved step. If a step fails permanently, the completed steps are compensated in reverse order. Compensation is a new business action (a refund), not an undo, because others may already have acted on earlier events.

- **Use when:** multi-step processes across features or external systems.
- **Do not use:** for work that fits in one transaction; with compensations that assume earlier steps can simply be erased.
- **Lives in:** the service (`start<Process>`, `advance<Process>`) and `domain/workflows/<f>.workflow`.

```mermaid
flowchart LR
    S["start process"] --> A["Step 1 effect"]
    A -- "succeeded" --> B["Step 2 effect"]
    B -- "succeeded" --> C["Step 3 effect"]
    C -- "succeeded" --> D["completed"]
    C -- "failed permanently" --> X2["Compensate step 2"]
    B -- "failed permanently" --> X1["Compensate step 1"]
    X2 --> X1
    X1 --> E["compensated"]
```

```
start<Process>(input, ctx) → Result<<Process>, DomainError>
advance<Process>(outcome, ctx) → Result<<Process>, DomainError>
├── load<Process>(processId, tx)
├── ensureStepMatches(process, outcome.stepId) → Result
├── nextStep(process, outcome) → Next | Done | Compensate
│   └── workflow.next(state, outcome)                           [cross]
├── save<Process>Progress(process, next, tx)
├── enqueueStepEffect(process, next, ctx, tx)                   [v2.2]
├── complete<Process>(process, tx)
├── mark<Process>Compensating(process, tx)
├── enqueueCompensations(process, completedSteps, ctx, tx)      [v2.2]
└── addSpanEvent(span, "process.advanced", {from, to})          [trace]
```

**Failure analysis**

- **Failures it handles**
  - A failure partway through a multi-step process across features or systems.
  - A crash in the middle of a process: it resumes from the last saved step.
- **Failures it causes when misused**
  - Compensations that assume earlier steps can be erased, when others have already acted on them.
  - Non-idempotent steps that run twice when an outcome is redelivered.
  - Missing timeouts on steps, leaving processes stuck forever.
  - Compensations that can themselves fail with no escalation path.
- **Configuration**
  - Every step and compensation idempotent, keyed by process id and step id.
  - A timeout per step that triggers compensation or escalation.
- **Signals**
  - Processes by state, age of the oldest running process, and compensation rates.
- **How to test**
  - Fail step 3 permanently; steps 2 and 1 must be compensated in reverse order.
  - Deliver a step outcome twice; the process must advance once.

#### Pattern 19: Leader election with fencing

**Problem.** Some work must run on exactly one instance at a time, such as scheduled jobs or singleton processors. A network partition can make two instances believe they are the leader, and both write.

**Solution.** The leader holds a lease with an expiry and renews it periodically. Each lease carries a fencing token, a number that increases with every new lease. Every write made under the lease includes the token, and storage rejects writes carrying an older token. A former leader that has lost its lease, but does not know it yet, can no longer cause damage.

- **Use when:** singleton jobs, scheduled work, single-writer roles.
- **Do not use:** a lease without fencing tokens.
- **Lives in:** `kernel/coordination`.

```mermaid
sequenceDiagram
    participant A as Instance A
    participant L as Lease store
    participant B as Instance B
    participant S as Storage
    A->>L: acquireLease (token 7)
    A->>S: write with token 7 (accepted)
    Note over A: A pauses (network partition)
    B->>L: acquireLease after expiry (token 8)
    B->>S: write with token 8 (accepted)
    A->>S: late write with token 7
    S-->>A: rejected, stale token
```

```
acquireLease(name, ttl, ctx) → Lease{holderId, fencingToken, expiresAt} | NotAcquired
renewLease(lease) → Lease | Lost
releaseLease(lease) → void
isLeaseValid(lease, now) → bool
onLeaseLost(lease, handler) → void
├── logWarn(ctx, "lease lost", {name})                          [log]
└── incrementCounter("coordination.lease_lost", attrs)          [metric]

withFencing(write, fencingToken) → write
rejectStaleToken(token, currentToken) → Result<void, Conflict>

runAsSingleton(name, job, ttl, ctx) → void
├── acquireLease(name, ttl, ctx)
├── job(ctx, fencingToken)
├── renewLease(lease)                                           (periodic)
└── releaseLease(lease)
```

**Failure analysis**

- **Failures it handles**
  - Two instances running the same singleton job.
  - A paused or partitioned former leader writing after a new leader has taken over.
- **Failures it causes when misused**
  - A lease without fencing tokens: the stale leader's writes are still accepted.
  - Lease durations shorter than normal pauses (garbage collection, network hiccups): leadership flaps constantly.
  - Long work without renewal checks: the job continues after its lease has expired.
- **Configuration**
  - Lease duration several times the renewal interval; check lease validity before each unit of work.
- **Signals**
  - `coordination.lease_lost`, leadership changes per hour, and rejected stale-token writes.
- **How to test**
  - Pause the leader past its lease; a new leader must take over and the old leader's writes must be rejected.

### 2.6 Lifecycle

#### Pattern 20: Health checks

**Problem.** Orchestrators need to know whether to restart an instance and whether to send it traffic. Conflating the two causes outages: if a liveness check also checks the database, a brief database blip restarts every instance at once.

**Solution.** Three separate checks with separate meanings. **Liveness** answers "is the process functioning?" and never checks dependencies. **Readiness** answers "should this instance receive work now?" and checks critical dependencies and draining state. **Startup** covers slow initialization. Dependency checks run in the background and are cached, so a probe never waits on a slow dependency.

- **Use when:** every deployable unit.
- **Do not use:** dependency checks in liveness; synchronous dependency calls inside a probe.
- **Lives in:** `kernel/lifecycle/health`.

```
registerHealthCheck(name, checkFn, critical) → void
runHealthChecksInBackground(interval) → void
├── for each check: checkFn() → Healthy | Unhealthy(reason)
├── cacheResult(name, result) → void
└── setGauge("health.check", status, {name})                    [metric]

liveness() → Ok
readiness() → Ready | NotReady(reasons)
├── startupComplete() → bool
├── isDraining() → bool
└── criticalChecksHealthy() → bool
startup() → Started | Starting
setReady(bool) → void
setDraining(bool) → void
```

**Failure analysis**

- **Failures it handles**
  - Traffic sent to an instance that is not ready, still starting, or shutting down.
  - Hung processes that never recover on their own.
- **Failures it causes when misused**
  - **Dependency checks in liveness:** a database blip restarts every instance at once.
  - **Synchronous checks in probes:** a slow dependency makes probes time out and marks instances unhealthy.
  - **Soft dependencies in readiness:** an optional dependency's outage removes all capacity.
- **Configuration**
  - Liveness checks the process only; readiness checks critical dependencies from cached background results.
  - Probe timeouts and failure thresholds tolerant of brief hiccups.
- **Signals**
  - `health.check` per check, readiness transitions per instance, and restarts per hour.
- **How to test**
  - Take a critical dependency down; readiness must fail and liveness must stay healthy.

#### Pattern 21: Graceful shutdown

**Problem.** Stopping an instance abruptly drops requests in flight, abandons half-processed messages, and loses buffered telemetry.

**Solution.** On a shutdown signal, stop advertising readiness, wait briefly for load balancers to notice, stop accepting new work, finish work in flight up to a deadline, commit consumer offsets, stop the relay, close ports in reverse order of opening, and flush telemetry last. The total deadline must be shorter than the orchestrator's grace period.

- **Use when:** every deployable unit.
- **Do not use:** a shutdown deadline longer than the orchestrator allows, which ends in a forced kill.
- **Lives in:** `kernel/lifecycle/shutdown`.

```
onShutdownSignal(handler) → void
gracefulShutdown(deadline) → void
├── setReady(false)
├── waitForLoadBalancerDrain(delay)
├── stopAcceptingIngress()
├── waitForInFlight(deadline)
├── stopConsumers(deadline)                                     (finish batch, commit offsets)
├── stopRelay(handle, deadline)
├── closePorts(reverseOrder)
├── logInfo(ctx, "shutdown complete", {durationMs})             [log]
└── flushTelemetry()                                            (always last)
```

**Failure analysis**

- **Failures it handles**
  - Requests dropped during deployments and scale-downs.
  - Messages processed but never acknowledged when a consumer is killed.
  - Telemetry lost at the end of an instance's life.
- **Failures it causes when misused**
  - A shutdown deadline longer than the orchestrator's grace period: the process is killed mid-drain.
  - Closing the database before finishing in-flight requests.
  - Removing readiness and stopping intake at the same moment, before load balancers notice.
- **Configuration**
  - Drain delay of a few seconds, then a total shutdown deadline comfortably below the grace period.
  - Close resources in reverse order of opening; flush telemetry last.
- **Signals**
  - Shutdown duration, requests failed during deployments, and forced-kill counts.
- **How to test**
  - Send traffic during a rolling restart; no requests may fail and no messages may be lost or duplicated in effect.

---

## 3. Where each pattern belongs

Every pattern is correct in some places and harmful in others. This section states where each one is applied, so that adapter authors do not choose patterns case by case.

### 3.1 Placement by location

- **Ingress (middleware):** rate limiting (8), load shedding (9), deadline check. Never retry at ingress; the caller decides whether to retry.
- **Database inside a transaction:** timeout (1) only. A failure aborts the whole transaction, and the service retries the entire unit of work (13). Never retry or circuit-break individual statements inside a transaction.
- **Database reads outside a transaction:** timeout (1), bulkhead (5, the connection pool), circuit breaker (4), retry (2, 3), cache-aside (11).
- **Cache:** short timeout (1), circuit breaker (4), no retry. The cache fails open: a failure is treated as a miss.
- **External systems:** timeout (1), bulkhead (5), circuit breaker (4), client-side rate limit (8), retry with budget (2, 3) only when safe to repeat, fallback (6) where a degraded answer is acceptable, hedging (7) for idempotent reads with high tail latency.
- **Other features, in-process:** the deadline only. There is no network to fail, so no retry or circuit breaker. They are added when the in-process adapter is replaced with a network adapter.
- **Storage and search:** timeout (1), circuit breaker (4), retry (2, 3). Search is never the source of truth, so its failures degrade gracefully.
- **Writes:** unit of work (13), optimistic concurrency (12), idempotency key (14), transactional outbox (15).
- **Event consumers:** backpressure (10), idempotent consumer (16), dead-letter queue (17).
- **Multi-step processes:** saga (18).
- **Singleton work:** leader election with fencing (19).
- **Every deployable unit:** health checks (20) and graceful shutdown (21).

### 3.2 Composition pipelines

Adapters never assemble decorators by hand. They use one of three pipelines from `kernel/resilience/compose`, so the order is the same everywhere. The outermost decorator is listed first.

```
composeReadPipeline(raw, config) → Port
└── withTracing → withCache → withFallback → withRetry
    → withCircuitBreaker → withBulkhead → withTimeout → raw

composeWritePipeline(raw, config) → Port                       (outside a transaction only)
└── withTracing → withRetry → withCircuitBreaker → withBulkhead → withTimeout → raw
    withRetry is active only when isSafeToRepeat(operation, ctx) holds

composeTransactionalPipeline(raw, config) → Port                (inside a unit of work)
└── withTracing → withTimeout → raw
```

The order matters for three reasons.

- **Retry wraps the circuit breaker.** When the breaker is open, each retry attempt fails instantly instead of reaching a dependency that is known to be down.
- **Cache wraps retry.** A cache hit returns without any retry or network activity.
- **Timeout is innermost.** Every attempt is individually bounded, and the remaining deadline is respected on every attempt.

---

## 4. Failure map

The same failures recur in every distributed system. This map lists each failure and the patterns that handle it, so that when an incident happens, or when a design review asks "what happens if this fails?", the answer can be found by failure rather than by pattern.

- **A dependency hangs instead of failing:** Timeout (1).
- **A dependency fails briefly:** Retry with backoff and jitter (2), within a Retry budget (3).
- **A dependency is down for minutes:** Circuit breaker (4), Fallback (6), Backpressure (10) for consumers.
- **A dependency is slow and consumes all capacity:** Bulkhead (5), Timeout (1).
- **Retries multiply into a storm:** Retry budget (3), Circuit breaker (4), jitter in (2).
- **Tail latency on reads:** Hedged requests (7), Cache-aside (11).
- **One tenant consumes everyone's capacity:** Rate limiting (8), Partitioning (D5), Cell-based deployment (R9).
- **The service itself is overloaded:** Load shedding (9), Rate limiting (8).
- **The database connection limit is reached:** Connection pooling with a fleet budget (D1), Bulkhead (5).
- **The primary database is overloaded by reads:** Read and write splitting (D2), Cache-aside (11), Read models (D6).
- **Concurrent writers overwrite each other:** Optimistic concurrency (12).
- **A write is only partly saved:** Unit of work (13).
- **A caller retries after a timeout:** Idempotency key (14).
- **A crash between saving and publishing:** Transactional outbox (15).
- **A message is delivered twice:** Idempotent consumer (16).
- **A message can never be processed:** Dead-letter queue (17).
- **A multi-step process fails halfway:** Saga (18).
- **Two instances both act as leader:** Leader election with fencing (19).
- **Traffic reaches an instance that is not ready:** Health checks (20).
- **Requests or messages are lost during deployment:** Graceful shutdown (21), Rolling deployment (R2).
- **A schema change breaks running code:** Expand and contract migrations (D4), Migration-safe release ordering (R7).
- **Deep pages time out or skip items:** Keyset pagination (D3).
- **A table outgrows one machine:** Partitioning and sharding (D5).
- **One tenant sees another tenant's data:** Row-level tenant isolation (D7).
- **Deleted data reappears in copies or caches:** Soft delete and tombstones (D8).
- **Data is corrupted or deleted and the change has replicated:** Backup and point-in-time recovery (D9).
- **A bad release reaches every user:** Canary release (R4), Cell-based deployment (R9), Automated rollback (R8).
- **A feature misbehaves after release:** Feature flags (R5).
- **A rewrite returns different results without errors:** Shadow traffic (R6).
- **Production differs from what was tested:** Immutable artifacts (R1).
- **Messages processed out of order, lost on consumer crash, or blocked by one bad message:** Messaging guide, K1, K3, and K5.
- **Calls sent to instances that no longer exist, or slowed by one bad instance:** Networking guide, N1 and N2.
- **Internal traffic read or impersonated:** Networking guide, N4.
- **Overload during peaks, or processes killed by resource limits:** Infrastructure guide, I2 and I3.
- **A zone or region is lost:** Infrastructure guide, I4 and I8.

---

## 5. Related guides

1. **[Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **[Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **This guide: [Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **[Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **[Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **[Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **[Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **[Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.
