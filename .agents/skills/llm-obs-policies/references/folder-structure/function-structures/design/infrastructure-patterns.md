# Feature Implementation Guide: Infrastructure Patterns

How services are provisioned, sized, scaled, placed, configured, and observed.

- **Scope:** nine infrastructure patterns, where each belongs, and a failure map.
- **Pattern identifiers:** I1 to I9.
- **Pattern format:** every pattern has the problem, the solution, when to use it, when not to, where it lives, its function structure, and a failure analysis (failures it handles, failures it causes when misused, configuration, signals, and how to test it).
- **Notation:** `name(params) → Return` is a function; indented children are the functions it calls, in execution order; `(error path)` and `(rejected path)` group functions that run only on failure or refusal. Tags: `[trace]` tracing, `[error]` errors, `[log]` logging, `[metric]` metrics, `[kernel]` shared kernel, `[cross]` another file or feature, `[v2.2]` depends on the proposed v2.2 contract amendments. Full notation is in [Foundations, Section 1](README-1-foundations.md#1-how-to-read-this-guide).
- **Language:** none assumed. Every structure here is a function structure, not code.

---

## Contents

- [1. Overview](#1-overview)
- [2. Patterns](#2-patterns)
   - [2.1 I1: Infrastructure as code and declarative reconciliation](#21-i1-infrastructure-as-code-and-declarative-reconciliation)
   - [2.2 I2: Horizontal autoscaling](#22-i2-horizontal-autoscaling)
   - [2.3 I3: Resource requests, limits, and quality of service](#23-i3-resource-requests-limits-and-quality-of-service)
   - [2.4 I4: Zone spreading and disruption budgets](#24-i4-zone-spreading-and-disruption-budgets)
   - [2.5 I5: Configuration and secrets management](#25-i5-configuration-and-secrets-management)
   - [2.6 I6: Observability pipeline](#26-i6-observability-pipeline)
   - [2.7 I7: Sidecar](#27-i7-sidecar)
   - [2.8 I8: Multi-region failover](#28-i8-multi-region-failover)
   - [2.9 I9: Scheduled and one-off jobs](#29-i9-scheduled-and-one-off-jobs)
- [3. Where each pattern belongs](#3-where-each-pattern-belongs)
- [4. Failure map](#4-failure-map)
- [5. Related guides](#5-related-guides)

---

## 1. Overview

Infrastructure patterns decide how services are provisioned, sized, scaled, placed, configured, and observed. They are owned mostly by the platform team, but every feature depends on them: a service with wrong resource limits is killed under load, a service without zone spreading goes down with one zone, and a service whose configuration is edited by hand drifts from what was reviewed.

There are nine infrastructure patterns.

- **I1 Infrastructure as code and declarative reconciliation**
- **I2 Horizontal autoscaling**
- **I3 Resource requests, limits, and quality of service**
- **I4 Zone spreading and disruption budgets**
- **I5 Configuration and secrets management**
- **I6 Observability pipeline**
- **I7 Sidecar**
- **I8 Multi-region failover**
- **I9 Scheduled and one-off jobs**

```mermaid
flowchart TB
    GIT["Declared state in version control (I1)"] --> REC["Reconciler applies it"]
    REC --> WL["Workloads<br/>sized (I3), spread (I4), scaled (I2)"]
    CFG["Config and secrets (I5)"] --> WL
    WL --> SC["Sidecars (I7)"]
    SC --> OBS["Observability pipeline (I6)"]
    REC --> JOBS["Jobs (I9)"]
    WL --> REG["Regions (I8)"]
```

---

## 2. Patterns

### 2.1 I1: Infrastructure as code and declarative reconciliation

**Problem.** Infrastructure changed by hand drifts from what anyone reviewed. Nobody can say exactly what is running, reproduce an environment, or roll back an infrastructure change.

**Solution.** Declare all infrastructure (clusters, workloads, topics, network policies, alerts) in version control. A reconciler continuously compares the declared state with the actual state and applies the difference. Changes go through review like code, and manual changes are reverted automatically or flagged as drift.

- **Use when:** all infrastructure, in every environment.
- **Do not use:** manual changes in production except during a declared incident, followed by a change in version control.
- **Lives in:** the platform repository and the reconciliation controller.

```
reconcile(environment) → Report
├── loadDeclaredState(repository, environment) → State
├── loadActualState(environment) → State
├── diff(declared, actual) → Change[]
├── validateChanges(changes, policies) → Result                     [error]
├── applyChanges(changes, order) → Result
├── reportDrift(changes not applied) → void
│   ├── logWarn(ctx, "drift detected", {resources})                 [log]
│   └── setGauge("infra.drift.resources", count)                    [metric]
└── recordReconciliation(environment, revision, outcome)

proposeChange(change) → PullRequest
├── renderPlan(change) → Plan                                       (what will change)
├── policyChecks(plan) → Result                                     [error]
└── requireReview(plan)
```

**Failure analysis**

- **Failures it handles**
  - Undocumented manual changes, irreproducible environments, unreviewed infrastructure changes.
- **Failures it causes when misused**
  - A bad change propagated to every environment at once; promote infrastructure changes gradually like code.
  - Reconciliation fighting an emergency manual fix during an incident.
- **Signals**
  - Drifted resources, reconciliation failures, time since last successful reconciliation.
- **How to test**
  - Change a resource by hand; the reconciler must detect and revert or report it.

### 2.2 I2: Horizontal autoscaling

**Problem.** Fixed instance counts are either too many (wasted cost) or too few (overload during peaks). Scaling on CPU alone misses services limited by queue backlog or concurrency, and aggressive scaling down causes instance churn.

**Solution.** Scale the number of instances on the signal that reflects each service's real bottleneck: CPU or concurrency for request-driven services, consumer lag for event consumers, queue depth for workers. Scale up quickly and down slowly, with minimum and maximum bounds, and keep the maximum within downstream capacity such as database connection budgets.

- **Use when:** every service whose load varies.
- **Do not use:** a maximum that exceeds what dependencies (database connections, broker partitions) can absorb; scaling consumers beyond the partition count.
- **Lives in:** the platform autoscaler, configured per service.

```
computeDesiredReplicas(service, signals) → int
├── metricFor(service.kind) → signal                                (cpu | concurrency | lag | queueDepth)
├── desired = ceil(current × signal / target)
├── clamp(desired, service.min, service.max)
├── capByDownstream(desired, connectionBudget, partitionCount) → int
├── scaleUp → apply immediately
├── scaleDown → apply only after stabilizationWindow
└── setGauge("infra.replicas.desired", desired, {service})          [metric]
```

**Failure analysis**

- **Failures it handles**
  - Overload during traffic peaks, wasted capacity off-peak, growing consumer lag.
- **Failures it causes when misused**
  - **Connection storms:** scale-out exceeding database connection limits (Database guide, D1).
  - **Flapping:** rapid scale up and down without stabilization.
  - **Useless consumers:** more consumer instances than partitions.
  - Scaling too slowly for sudden spikes; combine with load shedding (Design Patterns, Pattern 9).
- **Signals**
  - Desired versus actual replicas, time to scale, scaling events per hour.
- **How to test**
  - Apply a load ramp; replicas must grow before latency objectives are breached and shrink only after the stabilization window.

### 2.3 I3: Resource requests, limits, and quality of service

**Problem.** Without resource requests, the scheduler packs too many workloads onto a node and they starve each other. Without memory limits, one leaking process takes down its neighbors. With CPU limits set too low, latency-sensitive services are throttled even when the node has idle CPU.

**Solution.** Set CPU and memory requests from measured usage so scheduling is accurate. Set memory limits to protect neighbors. Configure the runtime to respect the container's limits (heap size, worker threads). Set CPU limits deliberately, because throttling raises tail latency.

- **Use when:** every workload.
- **Do not use:** requests guessed rather than measured; runtimes that size themselves from the host instead of the container.
- **Lives in:** the workload declarations (I1) and the service's runtime bootstrap.

```
sizeWorkload(service, measurements) → Resources
├── cpuRequest = percentile(measurements.cpu, 90)
├── memoryRequest = percentile(measurements.memory, 95)
├── memoryLimit = memoryRequest × headroom
├── cpuLimit = policy(service.latencySensitive) → none | multiple of request
└── validateAgainstNodeSizes(resources) → Result                    [error]

applyRuntimeLimits(container) → void                                (process bootstrap)
├── setWorkerThreadsFromCpuLimit(container.cpu)
├── setHeapFromMemoryLimit(container.memory, headroom)
└── setGauge("process.memory.limit_ratio", used / limit)            [metric]
```

**Failure analysis**

- **Failures it handles**
  - Noisy neighbors, unexpected out-of-memory kills of unrelated services, poor scheduling.
- **Failures it causes when misused**
  - CPU throttling that raises tail latency without any visible CPU saturation.
  - Memory limits below real peak usage: repeated out-of-memory restarts.
- **Signals**
  - CPU throttling time, memory usage against limit, out-of-memory kills.
- **How to test**
  - Run a load test at peak; the service must not be throttled or killed, and usage must stay below limits with headroom.

### 2.4 I4: Zone spreading and disruption budgets

**Problem.** If all instances of a service land in one availability zone, losing that zone takes the service down. During node maintenance, the orchestrator may evict too many instances at once.

**Solution.** Spread instances evenly across zones and nodes with topology constraints, and declare a disruption budget that limits how many instances can be voluntarily evicted at the same time. Keep enough capacity that losing one zone leaves the service within its objectives.

- **Use when:** every production service with more than one instance.
- **Do not use:** a disruption budget that allows zero evictions, which blocks all node maintenance.
- **Lives in:** workload declarations (I1).

```
declarePlacement(service) → Placement
├── spreadAcross(zones, maxSkew: 1)
├── spreadAcross(nodes, maxSkew: 1)
├── disruptionBudget(maxUnavailable: 1 | percent)
└── capacityForZoneLoss(replicas, zones) → Result                   [error]
    └── replicas × (zones − 1) / zones ≥ required capacity
```

**Failure analysis**

- **Failures it handles**
  - Zone outages, node failures, maintenance evicting too many instances.
- **Failures it causes when misused**
  - Budgets that block every drain, stalling cluster upgrades.
  - Even spread with too few replicas: a zone loss still removes too much capacity.
- **Signals**
  - Instances per zone, blocked evictions, capacity after simulated zone loss.
- **How to test**
  - Cordon one zone in a drill; the service must stay within its objectives.

### 2.5 I5: Configuration and secrets management

**Problem.** Configuration scattered across files, environment variables, and dashboards is hard to review and easy to break. Secrets stored in code or images leak. Secrets that never rotate stay valid long after they leak.

**Solution.** Keep configuration in versioned, reviewed sources, layered from defaults to environment to service, validated against each part's configuration schema before use. Store secrets in a secret store, granted to workloads by identity, never written to images or logs, and rotated automatically with an overlap period in which both old and new values are valid.

- **Use when:** every service.
- **Do not use:** secrets in environment variables visible to every process on a node without need; long-lived static credentials.
- **Lives in:** `kernel/config`, the secret store, and workload identity (Networking guide, N4).

```
loadConfiguration(service, environment) → Config
├── layer(defaults, platformDefaults, environment, service, instance)
├── validateConfig(config, schema) → errors                         [error]
├── fingerprint(config) → configVersion
└── setGauge("config.version", configVersion)                       [metric]

getSecret(name, identity) → Secret
├── secretStore.read(name, identity) → Secret                       [error]
├── cacheWithTtl(secret)
└── recordAccess(identity, name)

rotateSecret(name) → void                                           (scheduled)
├── createNewVersion(name)
├── distribute(newVersion)
├── waitForAllConsumersUpdated(name) → Result                       [error]
└── revokeOldVersion(name, afterOverlap)
```

**Failure analysis**

- **Failures it handles**
  - Invalid configuration reaching production, leaked secrets staying valid.
- **Failures it causes when misused**
  - Revoking the old secret before every consumer has the new one: an outage at rotation time.
  - Secret store as a hard dependency at every request instead of cached.
- **Signals**
  - Configuration validation failures, secret age, rotation failures, access denials.
- **How to test**
  - Rotate a secret under load; no request may fail.

### 2.6 I6: Observability pipeline

**Problem.** Sending traces, metrics, and logs directly from every service to the backend couples services to the backend's availability, makes sampling and redaction inconsistent, and lets one noisy service overwhelm the backend.

**Solution.** Send all telemetry to a collector (a sidecar or node agent, then a gateway tier) that buffers, batches, samples, redacts, enforces cardinality limits, and forwards to backends. Services use one standard library (`kernel/telemetry`); the pipeline makes policy decisions centrally.

- **Use when:** every service.
- **Do not use:** direct export from services to backends; unbounded buffers in services.
- **Lives in:** the platform, with collectors configured centrally.

```
collectorPipeline(batch) → forwarded
├── receive(batch)
├── redactSensitive(batch, rules)
├── enforceCardinality(batch, limits) → dropped labels
├── sample(traces, policy)                                          (keep errors and slow traces)
├── buffer(batch, boundedQueue)
├── export(backend, batch)
└── (error path)
    ├── backend unavailable → retry with backoff, drop oldest when full
    └── incrementCounter("telemetry.dropped", {reason})             [metric]
```

**Failure analysis**

- **Failures it handles**
  - Backend outages affecting services, inconsistent redaction, cardinality explosions.
- **Failures it causes when misused**
  - Head sampling that drops the traces of the very requests that failed; prefer sampling that keeps errors and slow requests.
  - Collectors without resource limits competing with the service they observe.
- **Signals**
  - Dropped telemetry by reason, collector queue size, export latency.
- **How to test**
  - Stop the telemetry backend; services must be unaffected and telemetry must resume after recovery.

### 2.7 I7: Sidecar

**Problem.** Cross-cutting capabilities (network proxying, telemetry collection, secret refresh, log shipping) duplicated inside every service, in every language, drift apart and slow down upgrades.

**Solution.** Run a helper container beside each service instance that provides the capability over a local interface. The sidecar shares the instance's lifecycle, so it must start before the service is ready and stop after the service has drained.

- **Use when:** capabilities that are independent of business logic and needed by many services.
- **Do not use:** sidecars for logic that belongs in the service; sidecars without resource limits.
- **Lives in:** workload declarations, owned by the platform.

```
declareSidecar(service, capability) → ContainerSpec
├── resources(limits)                                               (I3)
├── startupOrder(before: service)
├── shutdownOrder(after: service drained)                           (Design Patterns, Pattern 21)
└── healthCheck(capability)

instanceLifecycle()
├── startSidecars() → wait until ready
├── startService() → wait until ready
├── onShutdown
│   ├── drainService(deadline)
│   └── stopSidecars()
```

**Failure analysis**

- **Failures it handles**
  - Inconsistent implementations of cross-cutting capabilities.
- **Failures it causes when misused**
  - The service starting before its proxy is ready: early calls fail.
  - The sidecar stopping before the service finishes draining: in-flight calls fail during shutdown.
  - Sidecar resource use multiplied by every instance.
- **Signals**
  - Sidecar resource use, start-up and shutdown ordering errors.
- **How to test**
  - Restart instances under load; no request may fail because of sidecar ordering.

### 2.8 I8: Multi-region failover

**Problem.** A whole region can become unavailable. Without a prepared, tested plan, recovery depends on improvisation during the worst possible moment.

**Solution.** Choose a posture per service: active-passive (a standby region takes over), or active-active with each tenant homed in one region. Replicate data continuously, define how much data loss (recovery point) and downtime (recovery time) is acceptable, fence the old region before promoting the new one, and practise failover on a schedule.

- **Use when:** services whose availability objectives exceed what one region provides, or tenants with residency requirements.
- **Do not use:** active-active writes to the same data in several regions without a conflict resolution design; failover plans that have never been run.
- **Lives in:** platform infrastructure, data replication, and the routing layer.

```
failoverRegion(from, to, ctx) → Result                              (audited, usually human-confirmed)
├── confirmRegionUnhealthy(from, sustainedFor) → Result             [error]
├── fenceRegion(from) → Result                                      (stop writes first)
├── promoteReplicas(to) → Result                                    [error]
├── switchRouting(tenants(from), to)
├── reconcileInFlight(outbox, messaging) → Result
├── recordDataLossWindow(from, to) → Duration
└── logWarn(ctx, "region failover", {from, to})                     [log]

drillFailover(schedule) → Report
└── measure recovery time and recovery point against objectives
```

**Failure analysis**

- **Failures it handles**
  - Regional outages, regional network partitions.
- **Failures it causes when misused**
  - **Split brain:** promoting the new region before fencing the old one, so both accept writes.
  - Replication lag larger than the acceptable data loss, discovered during failover.
- **Signals**
  - Replication lag between regions, failover drill results.
- **How to test**
  - Run a scheduled failover drill in production; measured recovery time and data loss must meet objectives.

### 2.9 I9: Scheduled and one-off jobs

**Problem.** Background work (migrations, backfills, purges, reports) run from a long-lived service instance runs once per instance, competes with live traffic, and is lost when the instance restarts.

**Solution.** Run scheduled and one-off work as separate jobs with their own resources, an explicit concurrency policy (forbid overlapping runs, or replace the previous run), a deadline, and retry limits. Jobs that must run on exactly one instance use leader election with fencing (Design Patterns, Pattern 19). Migrations run as jobs before the code that needs them (Deployment guide, R7).

- **Use when:** every scheduled or batch task, and every migration.
- **Do not use:** timers inside request-serving instances; jobs without deadlines or concurrency policies.
- **Lives in:** workload declarations (I1) and the CLI handler (H4) that the job invokes.

```
declareJob(name, spec) → JobSpec
├── schedule(cron | once)
├── concurrencyPolicy(forbid | replace)
├── activeDeadline(duration)
├── retryLimit(count)
├── resources(limits)                                               (I3)
└── command(cli: "<f> <command> --idempotency-key <run id>")        (H4)

runJob(spec, ctx) → ExitCode
├── runAsSingleton(spec.name, ttl, ctx)                             (Pattern 19, when required)
├── invoke(spec.command)
├── recordRun(spec.name, outcome, duration)
├── setGauge("jobs.last_success_age", age, {job})                   [metric]
└── (error path)
    └── alertOn(missedSchedule | exceededDeadline | consecutiveFailures)
```

**Failure analysis**

- **Failures it handles**
  - Duplicate runs per instance, work lost on restart, background work starving live traffic.
- **Failures it causes when misused**
  - Overlapping runs of the same job corrupting each other's work.
  - Silent failures: a nightly job broken for weeks.
- **Signals**
  - Time since last success, run duration, failure counts.
- **How to test**
  - Trigger a run while one is in progress; the concurrency policy must prevent overlap.

---

## 3. Where each pattern belongs

- **Platform repository:** I1 for everything below; I5 configuration sources; I6 collector configuration.
- **Every workload declaration:** I2 scaling signal and bounds, I3 resources, I4 placement and disruption budget, I7 sidecars where used.
- **Every service bootstrap:** I3 runtime limits, I5 configuration validation and secret retrieval.
- **Cross-region:** I8 for services with regional availability or residency requirements.
- **Background work:** I9 for all scheduled tasks, migrations, backfills, and purges.

---

## 4. Failure map

- **Infrastructure differs from what was reviewed:** I1.
- **Overload during peaks or growing consumer lag:** I2 (with load shedding from the Design Patterns guide).
- **One process starves or kills its neighbors:** I3.
- **Latency spikes without visible CPU saturation:** I3 (CPU throttling).
- **One zone outage takes a service down:** I4.
- **Maintenance evicts too many instances:** I4 (disruption budgets).
- **Invalid configuration or leaked secrets:** I5.
- **Telemetry backend outage affects services:** I6.
- **Requests fail at start-up or shutdown because of helper ordering:** I7.
- **A region is lost:** I8.
- **Background jobs run twice, overlap, or fail silently:** I9.

---

## 5. Related guides

1. **[Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **[Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **[Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **[Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **[Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **[Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **This guide: [Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **[Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.
