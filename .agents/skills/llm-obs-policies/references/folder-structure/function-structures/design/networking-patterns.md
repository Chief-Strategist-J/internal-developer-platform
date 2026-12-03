# Feature Implementation Guide: Networking Patterns

How calls find their destination, how they are secured, and how connections are managed.

- **Scope:** ten networking patterns, where each belongs, and a failure map.
- **Pattern identifiers:** N1 to N10.
- **Pattern format:** every pattern has the problem, the solution, when to use it, when not to, where it lives, its function structure, and a failure analysis (failures it handles, failures it causes when misused, configuration, signals, and how to test it).
- **Notation:** `name(params) → Return` is a function; indented children are the functions it calls, in execution order; `(error path)` and `(rejected path)` group functions that run only on failure or refusal. Tags: `[trace]` tracing, `[error]` errors, `[log]` logging, `[metric]` metrics, `[kernel]` shared kernel, `[cross]` another file or feature, `[v2.2]` depends on the proposed v2.2 contract amendments. Full notation is in [Foundations, Section 1](README-1-foundations.md#1-how-to-read-this-guide).
- **Language:** none assumed. Every structure here is a function structure, not code.

---

## Contents

- [1. Overview](#1-overview)
- [2. Patterns](#2-patterns)
   - [2.1 N1: Service discovery](#21-n1-service-discovery)
   - [2.2 N2: Health-aware load balancing](#22-n2-health-aware-load-balancing)
   - [2.3 N3: Edge gateway](#23-n3-edge-gateway)
   - [2.4 N4: Mutual TLS and workload identity](#24-n4-mutual-tls-and-workload-identity)
   - [2.5 N5: Connection reuse and keep-alive](#25-n5-connection-reuse-and-keep-alive)
   - [2.6 N6: Context propagation headers](#26-n6-context-propagation-headers)
   - [2.7 N7: Egress control](#27-n7-egress-control)
   - [2.8 N8: Network segmentation](#28-n8-network-segmentation)
   - [2.9 N9: DNS resilience](#29-n9-dns-resilience)
   - [2.10 N10: Service mesh](#210-n10-service-mesh)
- [3. Where each pattern belongs](#3-where-each-pattern-belongs)
- [4. Failure map](#4-failure-map)
- [5. Related guides](#5-related-guides)

---

## 1. Overview

Every ASK connection, every adapter call to an external system, and every message to the broker crosses a network. Networks drop packets, resolve names to stale addresses, run out of connections, and expose traffic to anyone on the path. The resilience patterns in the [Design Patterns guide](README-3-design-patterns.md) decide what a caller does when a call fails; the networking patterns in this guide decide how calls find their destination, how they are secured, and how connections are managed so that fewer calls fail in the first place.

There are ten networking patterns.

- **N1 Service discovery**
- **N2 Health-aware load balancing**
- **N3 Edge gateway**
- **N4 Mutual TLS and workload identity**
- **N5 Connection reuse and keep-alive**
- **N6 Context propagation headers**
- **N7 Egress control**
- **N8 Network segmentation**
- **N9 DNS resilience**
- **N10 Service mesh**

```mermaid
flowchart LR
    C["Client"] --> GW["Edge gateway (N3)"]
    GW --> LB["Load balancing (N2)"]
    LB --> S1["Service instance"]
    S1 -- "mTLS (N4), headers (N6)" --> DISC["Discovery (N1), DNS (N9)"]
    DISC --> S2["Other service"]
    S1 -- "egress proxy (N7)" --> EXT["External system"]
    SEG["Segmentation policies (N8)"] -.-> S1
    MESH["Mesh sidecars (N10)"] -.-> S1
```

---

## 2. Patterns

### 2.1 N1: Service discovery

**Problem.** Instances start, stop, and move constantly. Hard-coded addresses are wrong within minutes, and callers keep sending traffic to instances that no longer exist.

**Solution.** Callers resolve a logical service name to the current set of healthy instances through a registry (the platform's service registry or DNS-based discovery). Instances register when they become ready and deregister when they start draining, so discovery and the health checks of the Design Patterns guide (Patterns 20 and 21) stay in agreement.

- **Use when:** every service-to-service call.
- **Do not use:** hard-coded instance addresses; registration that happens before the instance is ready.
- **Lives in:** the platform (registry or orchestrator), the network client in adapters (A4), and the lifecycle hooks.

```
registerInstance(serviceName, address, metadata) → Registration
├── waitUntilReady()                                                (readiness, Pattern 20)
├── registry.register(serviceName, address, metadata)
└── startHeartbeat(registration, interval)

deregisterInstance(registration) → void                             (first step of graceful shutdown)
└── registry.deregister(registration)

resolve(serviceName, ctx) → Endpoint[]
├── cache.get(serviceName) → Endpoint[] | none
├── registry.lookup(serviceName) → Endpoint[]
├── filterHealthy(endpoints) → Endpoint[]
├── cache.set(serviceName, endpoints, shortTtl)
└── (error path)
    ├── registry unavailable → use last known endpoints (stale but usable)
    └── incrementCounter("network.discovery.stale_used", {serviceName})   [metric]
```

**Failure analysis**

- **Failures it handles**
  - Traffic sent to instances that have stopped or moved.
- **Failures it causes when misused**
  - Registering before readiness: traffic arrives at instances that cannot serve it.
  - Discovery as a hard dependency: a registry outage stops all calls instead of using cached endpoints.
- **Signals**
  - Registered instances per service, stale-cache usage, registration churn.
- **How to test**
  - Stop the registry; calls must continue using the last known endpoints.

### 2.2 N2: Health-aware load balancing

**Problem.** Round-robin across instances keeps sending traffic to an instance that is slow, overloaded, or failing, and ignores the extra latency of calling across zones.

**Solution.** Balance using live signals: prefer the instance with the fewest outstanding requests (least-request or the power of two random choices), eject instances that return consecutive errors for a short period (outlier detection), and prefer instances in the same zone while they have capacity.

- **Use when:** every multi-instance dependency.
- **Do not use:** ejection without a maximum ejection percentage; zone affinity without overflow to other zones.
- **Lives in:** the client-side balancer in adapters (A4), the mesh (N10), or the gateway (N3).

```
pickEndpoint(endpoints, ctx) → Endpoint
├── localZone(endpoints) → Endpoint[]
├── hasCapacity(localZone) → bool
├── candidates = hasCapacity ? localZone : endpoints
├── sampleTwo(candidates) → (a, b)
└── fewerOutstanding(a, b) → Endpoint

recordResult(endpoint, outcome, latencyMs) → void
├── updateOutstanding(endpoint)
├── consecutiveErrors(endpoint) → int
├── shouldEject(endpoint, policy) → bool
│   └── ejectedShare() < policy.maxEjectionPercent
├── eject(endpoint, policy.ejectionTime)
└── incrementCounter("network.lb.ejections", {service})             [metric]
```

**Failure analysis**

- **Failures it handles**
  - One slow or failing instance degrading every caller.
  - Unnecessary cross-zone latency and cost.
- **Failures it causes when misused**
  - Ejecting too many instances at once and overloading the rest.
  - Zone affinity that keeps traffic in an overloaded zone.
- **Signals**
  - Requests per endpoint, ejections, cross-zone traffic share.
- **How to test**
  - Make one instance return errors; it must be ejected and traffic must move to healthy instances without exceeding the ejection cap.

### 2.3 N3: Edge gateway

**Problem.** Without a single entry point, every service handles TLS termination, authentication, rate limiting, and request validation for external traffic, inconsistently. Internal headers sent by clients can be trusted by mistake.

**Solution.** Route all external traffic through an edge gateway that terminates TLS, authenticates, applies coarse rate limits and size limits, strips headers that only internal services may set, attaches internal context headers, and routes to the right service (and cell). Routes come from published contracts. The gateway holds no business logic.

- **Use when:** all external traffic.
- **Do not use:** business logic or response aggregation for many services in the gateway, which turns it into a bottleneck every team depends on.
- **Lives in:** the platform, configured from contracts.

```
handleAtEdge(request) → upstreamRequest | response
├── terminateTls(request)
├── enforceSizeLimits(request) → Result                             [error]
├── blockKnownBad(request, firewallRules) → Result                  [error]
├── coarseRateLimit(clientKey) → Result                             (Design Patterns, Pattern 8)
├── authenticate(request) → Principal                               [error]
├── resolveTenant(principal) → TenantId
├── matchRoute(request, publishedRoutes) → Route                    [error]
├── stripUntrustedHeaders(request)
├── attachInternalHeaders(request, principal, tenant, requestId, traceparent, deadline)
├── routeToCell(tenant) → Upstream                                  (Deployment guide, R9)
├── forward(upstream, request) → response
└── normalizeErrors(response) → response
```

**Failure analysis**

- **Failures it handles**
  - Inconsistent security at the edge, spoofed internal headers, oversized requests.
- **Failures it causes when misused**
  - The gateway as a single point of failure: it must be horizontally scaled across zones.
  - Gateway changes required for every feature release.
- **Signals**
  - Edge request rate, rejections by reason, upstream latency per route.
- **How to test**
  - Send a request with a forged internal tenant header; it must be stripped and replaced by the authenticated tenant.

### 2.4 N4: Mutual TLS and workload identity

**Problem.** Inside the network, plaintext traffic can be read or altered, and a service cannot tell which service is calling it. A compromised workload can impersonate any other.

**Solution.** Give every workload a short-lived certificate tied to its identity, issued and rotated automatically. Every service-to-service connection uses mutual TLS, so both sides prove their identity, and authorization policies decide which services may call which operations.

- **Use when:** all internal traffic.
- **Do not use:** long-lived certificates rotated by hand; network location as proof of identity.
- **Lives in:** the platform (identity issuance), the mesh (N10) or client libraries, and the auth middleware (peer authorization).

```
obtainWorkloadIdentity() → Certificate
├── requestCertificate(workloadAttestation) → Certificate
├── scheduleRotation(certificate, beforeExpiry)
└── setGauge("identity.cert.expiry_seconds", remaining)             [metric]

establishConnection(target, identity) → SecureConnection
├── presentCertificate(identity)
├── verifyPeerCertificate(peer, trustBundle) → Result               [error]
└── extractPeerIdentity(peer) → ServiceIdentity

authorizePeer(peerIdentity, operation, policy) → Result             [error]
└── policy.allows(peerIdentity, operation) → bool
```

**Failure analysis**

- **Failures it handles**
  - Eavesdropping and tampering on internal traffic.
  - One service impersonating another.
- **Failures it causes when misused**
  - Rotation failures: every connection fails when certificates expire together.
  - Trust bundle updates not distributed before new certificates are issued.
- **Signals**
  - Certificate time to expiry, handshake failures, denied peer calls.
- **How to test**
  - Call a service with an unauthorized identity; it must be rejected at the connection or authorization step.

### 2.5 N5: Connection reuse and keep-alive

**Problem.** Opening a new connection for every request adds handshake latency (especially with TLS) and exhausts ports and file handles under load. Long-idle connections silently dropped by firewalls fail on first use.

**Solution.** Reuse connections through bounded pools or multiplexed protocols (HTTP/2, gRPC), send keep-alives on idle connections, and close idle connections before intermediaries do. Recycle connections periodically so load spreads to new instances.

- **Use when:** every outbound client.
- **Do not use:** unbounded pools; a single long-lived multiplexed connection to a multi-instance service with no rebalancing.
- **Lives in:** client configuration in adapters (A4) and the kernel resilience pipeline.

```
createHttpClient(config) → Client
├── setMaxConnectionsPerHost(limit)                                 (a bulkhead, Pattern 5)
├── setIdleTimeout(lower than intermediary idle timeouts)
├── enableKeepAlive(interval)
├── setMaxConnectionAge(duration)                                   (forces periodic rebalancing)
├── preferMultiplexing(http2)
└── exportPoolMetrics(client)                                       [metric]

onStaleConnectionError(err) → retry once on a fresh connection      (idempotent requests only)
```

**Failure analysis**

- **Failures it handles**
  - Handshake latency on every call, port exhaustion, first-use failures on silently dropped connections.
- **Failures it causes when misused**
  - Load stuck on old instances because long-lived connections never rebalance after scale-out.
  - Pools so large they exhaust the server's connection limit.
- **Signals**
  - Connections per host, new connections per second, connection reset errors.
- **How to test**
  - Scale the target out; within the maximum connection age, traffic must spread to the new instances.

### 2.6 N6: Context propagation headers

**Problem.** Trace, deadline, idempotency key, correlation, and tenant information is lost at the first network hop unless every client and server carries it the same way. Headers that clients can set are trusted by mistake.

**Solution.** Define one set of headers for request context and carry them on every outbound call and message. Servers extract them in middleware. The edge strips internal-only headers from external requests and sets them from authenticated data.

- **Use when:** every inbound and outbound network call.
- **Do not use:** tenant or principal taken from a header that an external caller can set.
- **Lives in:** context middleware (inbound) and adapters (outbound).

```
outbound headers (set by attachOutboundHeaders in adapters)
├── traceparent                 → injectTraceContext
├── x-request-id                → ctx.requestId
├── x-correlation-id            → ctx.correlationId
├── x-deadline                  → ctx.deadline (absolute)
├── idempotency-key             → ctx.idempotencyKey (writes)
└── authorization / mTLS        → service identity (N4)

inbound extraction (context middleware)
├── extractTraceContext(headers)
├── resolveCorrelationId(headers)
├── resolveDeadline(headers, routeBudget)
└── resolveIdempotencyKey(headers)

edge rule (N3)
└── stripUntrustedHeaders(request) → removes x-tenant, x-principal, and similar
```

**Failure analysis**

- **Failures it handles**
  - Broken traces, deadlines that reset at each hop, retries without idempotency keys downstream.
- **Failures it causes when misused**
  - Trusting tenant headers from outside: cross-tenant access.
  - Durations instead of absolute deadlines: total time grows with each hop.
- **Signals**
  - Requests arriving without trace context, deadlines already passed on arrival.
- **How to test**
  - Follow one request across three services; it must share one trace id and the remaining deadline must shrink at each hop.

### 2.7 N7: Egress control

**Problem.** Services that can reach any address on the internet can leak data, be used for attacks against third parties, or depend on external systems nobody has reviewed.

**Solution.** Route outbound traffic through an egress proxy or gateway with an allowlist of approved destinations per service. Approved dependencies are declared in each part's manifest, and the allowlist is generated from them.

- **Use when:** every environment with external dependencies.
- **Do not use:** broad wildcard allowlists; egress rules maintained by hand separately from manifests.
- **Lives in:** the platform network configuration, generated from manifests.

```
generateEgressPolicy(manifests) → Policy
├── collectExternalDependencies(manifests) → Destination[]
└── buildAllowlist(service, destinations) → Rules

handleEgress(request, sourceService) → forwarded | denied
├── policy.allows(sourceService, request.destination) → bool
├── forward(request)
└── (error path)
    ├── deny(request)
    ├── logWarn(ctx, "egress denied", {service, destination})       [log]
    └── incrementCounter("network.egress.denied", {service})        [metric]
```

**Failure analysis**

- **Failures it handles**
  - Data exfiltration and unreviewed external dependencies.
- **Failures it causes when misused**
  - A new dependency failing in production because its allowlist entry was never added.
- **Signals**
  - Denied egress attempts per service.
- **How to test**
  - Call an undeclared destination; the call must be denied and recorded.

### 2.8 N8: Network segmentation

**Problem.** In a flat network, any compromised workload can reach every database and every service.

**Solution.** Deny all traffic by default, then allow only the connections each service needs: from the gateway to public services, between services that call each other, and from each service to its own database. Policies are generated from manifests and contracts, so they stay in step with actual dependencies.

- **Use when:** every environment.
- **Do not use:** allow-all defaults; policies written by hand that drift from real dependencies.
- **Lives in:** platform network policies, generated from manifests.

```
generateNetworkPolicies(manifests) → Policy[]
├── defaultDeny(namespace)
├── allowFromGateway(publicServices)
├── allowServiceCalls(callGraph(manifests))
├── allowDataStores(service, ownedStores(manifest))
├── allowPlatform(service, [telemetry, discovery, identity, log])
└── validatePolicies(policies, observedTraffic) → unexpected flows
```

**Failure analysis**

- **Failures it handles**
  - Lateral movement after a workload is compromised.
  - One feature reaching another feature's database directly.
- **Failures it causes when misused**
  - Legitimate new calls blocked because the manifest was not updated.
- **Signals**
  - Denied connections by source and destination.
- **How to test**
  - From one service, try to connect to another service's database; the connection must be refused.

### 2.9 N9: DNS resilience

**Problem.** DNS is involved in almost every call. Clients that cache records too long keep calling old addresses after a failover; clients that do not cache at all overload resolvers; a resolver outage stops everything.

**Solution.** Respect record time-to-live with sensible minimum and maximum bounds, cache successful lookups locally, serve a stale record when the resolver is unavailable, cache failed lookups only briefly, and run node-local resolver caches.

- **Use when:** every client that resolves names.
- **Do not use:** caching forever (common default in some runtimes); no caching at all.
- **Lives in:** runtime and client configuration, and node-local resolver caches in the platform.

```
resolveName(name) → Address[]
├── cache.get(name) → entry | none
├── entry fresh → return entry.addresses
├── resolver.lookup(name) → Address[] | Error
├── cache.set(name, addresses, clamp(ttl, minTtl, maxTtl))
└── (error path)
    ├── entry present → return stale entry, schedule refresh
    ├── negativeCache(name, shortTtl)
    └── incrementCounter("network.dns.failures", {name})            [metric]
```

**Failure analysis**

- **Failures it handles**
  - Resolver outages, failovers that change addresses.
- **Failures it causes when misused**
  - Unbounded caching: traffic keeps flowing to a dead address after failover.
  - Long negative caching: a newly created service stays unreachable.
- **Signals**
  - Resolution latency, failures, stale-record usage.
- **How to test**
  - Change a record during a failover drill; clients must follow within the maximum time-to-live.

### 2.10 N10: Service mesh

**Problem.** Implementing mutual TLS, load balancing, outlier detection, retries, and traffic splitting in every service's client libraries, in every language, leads to inconsistent behavior and slow rollout of fixes.

**Solution.** Run a proxy beside each service that handles network concerns uniformly: mutual TLS (N4), health-aware load balancing (N2), connection management (N5), traffic splitting for canaries (Deployment guide, R4), and telemetry. Application-level resilience that depends on business semantics (idempotency-aware retries, fallbacks) stays in the service's adapters, so the two layers do not both retry.

- **Use when:** many services in several languages, or when consistent mTLS and traffic control are required.
- **Do not use:** retries in both the mesh and the application; the mesh as a place for business logic.
- **Lives in:** the platform.

```
meshProxy(request) → response
├── authenticatePeer(mtls)                                          (N4)
├── authorizePeer(identity, route)
├── pickEndpoint(endpoints)                                         (N2)
├── applyTrafficSplit(route, weights)                               (canary, R4)
├── forward(endpoint, request)
├── recordTelemetry(request, response)                              [trace][metric]
└── retryPolicy → disabled for non-idempotent routes; application owns retries

configureMesh(service, manifest) → MeshConfig
├── trafficPolicy(manifest.dependencies)
├── authorizationPolicy(manifest.callers)
└── retryPolicy(manifest.operations, idempotency)                   (never double retries)
```

**Failure analysis**

- **Failures it handles**
  - Inconsistent network behavior across languages and teams.
- **Failures it causes when misused**
  - **Double retries:** mesh and application both retry, multiplying load.
  - Proxy resource use and added latency on every hop.
  - Shutdown ordering: the proxy stopping before the application finishes draining.
- **Signals**
  - Proxy latency overhead, proxy resource use, retry counts at each layer.
- **How to test**
  - Fail a dependency and count attempts; the total must match one layer's retry policy, not the product of two.

---

## 3. Where each pattern belongs

- **Edge:** N3 gateway, with N6 header stripping and attachment.
- **Every service, inbound:** N4 peer verification, N6 extraction in context middleware, N8 policies around it.
- **Every adapter, outbound:** N1 discovery, N2 load balancing, N5 connection management, N6 header propagation, N9 DNS behavior, or all of these through N10 when a mesh is used.
- **Outbound to the internet:** N7 egress control.
- **Platform:** N4 identity issuance, N8 policy generation, N10 mesh control.

---

## 4. Failure map

- **Calls go to instances that no longer exist:** N1 (discovery with readiness), N9 (bounded DNS caching).
- **One slow instance slows every caller:** N2 (least-request balancing, outlier ejection).
- **Spoofed internal headers from outside:** N3, N6 (strip at the edge).
- **Internal traffic read or impersonated:** N4 (mutual TLS, workload identity).
- **Port exhaustion or handshake latency under load:** N5 (connection reuse).
- **Load stuck on old instances after scale-out:** N5 (maximum connection age), N2.
- **Broken traces and resetting deadlines:** N6.
- **Data sent to unapproved destinations:** N7.
- **A compromised workload reaches other databases:** N8.
- **Resolver outage stops all calls:** N9 (stale serving), N1 (cached endpoints).
- **Retry storms caused by layered retries:** N10 (one retry layer), Design Patterns, Pattern 3.

---

## 5. Related guides

1. **[Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **[Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **[Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **[Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **[Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **This guide: [Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **[Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **[Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.
