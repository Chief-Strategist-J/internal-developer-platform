# Feature Implementation Guide: Deployment Patterns

How code reaches production: gradually, measurably, and reversibly.

- **Scope:** nine deployment design patterns, where each belongs in the build, release, and traffic layers, and a failure map.
- **Pattern identifiers:** R1 to R9.
- **Pattern format:** every pattern has the problem, the solution, when to use it, when not to, where it lives, its function structure, and a failure analysis (failures it handles, failures it causes when misused, configuration, signals, and how to test it).
- **Notation:** `name(params) → Return` is a function; indented children are the functions it calls, in execution order; `(error path)` and `(rejected path)` group functions that run only on failure or refusal. Tags: `[trace]` tracing, `[error]` errors, `[log]` logging, `[metric]` metrics, `[kernel]` shared kernel, `[cross]` another file or feature, `[v2.2]` depends on the proposed v2.2 contract amendments. Full notation is in [Foundations, Section 1](README-1-foundations.md#1-how-to-read-this-guide).
- **Language:** none assumed. Every structure here is a function structure, not code.

---

## Contents

- [1. Overview](#1-overview)
- [2. Patterns](#2-patterns)
   - [2.1 R1: Immutable artifacts and externalized configuration](#21-r1-immutable-artifacts-and-externalized-configuration)
   - [2.2 R2: Rolling deployment](#22-r2-rolling-deployment)
   - [2.3 R3: Blue-green deployment](#23-r3-blue-green-deployment)
   - [2.4 R4: Canary release with automated analysis](#24-r4-canary-release-with-automated-analysis)
   - [2.5 R5: Feature flags for release](#25-r5-feature-flags-for-release)
   - [2.6 R6: Shadow traffic](#26-r6-shadow-traffic)
   - [2.7 R7: Migration-safe release ordering](#27-r7-migration-safe-release-ordering)
   - [2.8 R8: Automated rollback](#28-r8-automated-rollback)
   - [2.9 R9: Cell-based deployment](#29-r9-cell-based-deployment)
- [3. Where each pattern belongs](#3-where-each-pattern-belongs)
- [4. Failure map](#4-failure-map)
- [5. Related guides](#5-related-guides)

---

## 1. Overview

How code reaches production decides how often a defect reaches users, and how quickly it can be undone. These patterns make every release gradual, measured, and reversible.

There are nine deployment patterns.

- **R1 Immutable artifacts and externalized configuration**
- **R2 Rolling deployment**
- **R3 Blue-green deployment**
- **R4 Canary release with automated analysis**
- **R5 Feature flags for release**
- **R6 Shadow traffic**
- **R7 Migration-safe release ordering**
- **R8 Automated rollback**
- **R9 Cell-based deployment**

## 2. Patterns

### 2.1 R1: Immutable artifacts and externalized configuration

**Problem.** If the artifact is rebuilt for each environment, or configuration is baked into it, what was tested is not what is deployed. Differences between environments become the source of production-only bugs.

**Solution.** Build one immutable, versioned artifact per commit and promote that same artifact through every environment. Everything that differs between environments (endpoints, limits, secrets) comes from configuration and secret stores at start-up, validated before the service accepts traffic.

- **Use when:** every deployable unit.
- **Do not use:** environment-specific builds; secrets inside artifacts or images.
- **Lives in:** the build pipeline and `kernel/config`.

```
buildArtifact(commit) → Artifact{version, digest}
├── compile(commit)
├── runTests(commit) → Result                                       [error]
├── scanDependencies(artifact) → Result                             [error]
├── signArtifact(artifact) → Signature
└── publishArtifact(artifact, registry)

promote(artifact, fromEnvironment, toEnvironment) → Result
├── verifySignature(artifact) → Result                              [error]
├── ensurePassedIn(artifact, fromEnvironment) → Result              [error]
└── deploy(artifact.digest, toEnvironment)                          (never rebuild)

startService(artifact, environment) → Result
├── getConfig(namespace)                                            [kernel]
├── validateConfig(config, schema) → errors                         [error]
├── loadSecrets(identity) → Secrets                                 [error]
└── refuse to become ready on any error
```

**Failure analysis**

- **Failures it handles**
  - Production-only bugs caused by different builds.
  - Unknown versions running in production.
- **Failures it causes when misused**
  - Configuration that is invalid in one environment only, discovered at deploy time; validate at start-up and in CI.
- **Signals**
  - Running version per instance, and configuration validation failures.
- **How to test**
  - Deploy the same artifact to two environments with different configuration; behavior must differ only where configuration differs.

### 2.2 R2: Rolling deployment

**Problem.** Replacing every instance at once makes the service unavailable during the switch and exposes all users to a defect at the same moment.

**Solution.** Replace instances in small batches. Each new instance must pass readiness before the next batch begins, and each old instance drains gracefully (Pattern 21) before it stops.

- **Use when:** the default for stateless services whose old and new versions can run side by side.
- **Do not use:** when old and new versions cannot coexist (incompatible contracts or schemas); see R7.
- **Lives in:** the orchestrator configuration and the release pipeline.

```
rollingDeploy(artifact, service, policy) → Result
├── for each batch of size policy.maxUnavailable
│   ├── startNewInstances(batch, artifact)
│   ├── waitForReadiness(newInstances, timeout) → Result            [error]
│   ├── drainOldInstances(batch)                                    (graceful shutdown)
│   ├── checkReleaseHealth(service, window) → Healthy | Degraded
│   └── Degraded → pauseRollout() → rollback(service)               (R8)
└── markRolloutComplete(service, artifact.version)
```

**Failure analysis**

- **Failures it handles**
  - Downtime during deployment.
  - A defect that crashes on start-up: the first batch never becomes ready and the rollout stops.
- **Failures it causes when misused**
  - Defects that appear only under load spread to every instance before anyone notices; pair with R4.
  - Version skew: old and new instances serving the same users with different behavior.
- **Signals**
  - Rollout progress, readiness failures, and error rate per version.
- **How to test**
  - Roll out a version that fails readiness; the rollout must halt with old instances still serving.

### 2.3 R3: Blue-green deployment

**Problem.** Some releases need an instant, complete switch and an equally instant way back, without a period of mixed versions.

**Solution.** Run two complete environments. Deploy the new version to the idle one, verify it with smoke tests, then switch all traffic at the router. The previous environment stays running, ready to take traffic back immediately.

- **Use when:** releases that must not run mixed versions; services where rollback speed matters more than infrastructure cost.
- **Do not use:** when the database schema is not compatible with both versions (R7 applies here as well).
- **Lives in:** the router or load balancer configuration and the release pipeline.

```
blueGreenDeploy(artifact, service) → Result
├── idle = idleEnvironment(service)
├── deploy(artifact, idle)
├── waitForReadiness(idle) → Result                                 [error]
├── runSmokeTests(idle) → Result                                    [error]
├── switchTraffic(service, to: idle)
├── checkReleaseHealth(service, window) → Healthy | Degraded
├── Degraded → switchTraffic(service, to: previous)                 (instant rollback)
└── retireAfter(previous, stabilityWindow)
```

**Failure analysis**

- **Failures it handles**
  - Mixed-version behavior during a release.
  - Slow rollbacks: switching back is a routing change.
- **Failures it causes when misused**
  - Long-lived connections or in-flight messages stranded on the old environment at switch time.
  - Double cost if the idle environment is kept running indefinitely.
- **Signals**
  - Traffic share per environment, and error rate immediately after switch.
- **How to test**
  - Switch to a broken version; the automated check must switch traffic back within the agreed time.

### 2.4 R4: Canary release with automated analysis

**Problem.** Many defects only show up with real traffic: unusual inputs, real load, real dependencies. A full rollout exposes every user before the defect is noticed.

**Solution.** Send a small share of real traffic to the new version, compare its error rate, latency, and saturation against the current version over the same period, and promote in steps only while the comparison stays within thresholds. Any significant regression stops the rollout and rolls back automatically.

- **Use when:** every production release of a user-facing or high-traffic service.
- **Do not use:** comparisons against a fixed threshold instead of against the current version under the same conditions; canaries too small to produce meaningful numbers.
- **Lives in:** the release pipeline and the traffic router.

```mermaid
flowchart LR
    D["Deploy canary"] --> C1["1 percent traffic"]
    C1 --> A1{"Analysis passes?"}
    A1 -- "yes" --> C2["10 percent"]
    C2 --> A2{"Analysis passes?"}
    A2 -- "yes" --> C3["50 percent"]
    C3 --> A3{"Analysis passes?"}
    A3 -- "yes" --> F["100 percent"]
    A1 -- "no" --> RB["Automated rollback"]
    A2 -- "no" --> RB
    A3 -- "no" --> RB
```

```
canaryRelease(artifact, service, plan) → Result
├── deployCanary(artifact, service) → CanaryGroup
├── for each step in plan.steps                                     (1%, 10%, 50%, 100%)
│   ├── shiftTraffic(service, canary, step.percent)
│   ├── observe(service, step.duration)
│   ├── analyzeCanary(canary, baseline, step.duration) → Pass | Fail | Inconclusive
│   │   ├── compareErrorRates(canary, baseline) → score
│   │   ├── compareLatency(canary, baseline, percentiles) → score
│   │   ├── compareSaturation(canary, baseline) → score
│   │   ├── checkSloBurn(service) → score
│   │   └── combineScores(scores, thresholds) → verdict
│   ├── Fail → rollback(service)                                    (R8)
│   └── Inconclusive → extend observation or hold
└── promoteCanary(service, artifact)
```

**Failure analysis**

- **Failures it handles**
  - Defects that only appear with real traffic, limited to a small share of users.
- **Failures it causes when misused**
  - Low-traffic services where a 1 percent canary sees too few requests to detect anything.
  - Canaries that receive different traffic than the baseline (only internal users, one region), producing misleading comparisons.
- **Configuration**
  - Step durations long enough to collect enough requests; route the canary a representative traffic mix.
- **Signals**
  - Canary versus baseline error rate, latency, and saturation, and the analysis verdict per step.
- **How to test**
  - Release a version with an injected error rate increase; analysis must fail and roll back at the first step.

### 2.5 R5: Feature flags for release

**Problem.** Deploying code and releasing behavior are tied together. Every new feature becomes visible the moment its code ships, and turning it off means another deployment.

**Solution.** Ship new behavior behind a flag that is off by default. Release it gradually by turning the flag on for internal users, then a percentage of users, then everyone. Turning it off is instant and needs no deployment. Remove the flag and the old code path once the release is complete.

- **Use when:** user-visible changes, risky logic changes, and kill switches for expensive features.
- **Do not use:** flags that are never removed; flags for configuration that belongs in config.
- **Lives in:** `kernel/config` (`isEnabled`, `getVariant`) and the service.

```
isEnabled(flag, ctx) → bool                                         [kernel]
├── readLocalSnapshot(flag) → Rules                                 (no network call per request)
├── evaluateTargeting(rules, ctx.tenant, ctx.principal) → match
├── evaluatePercentage(rules, stableHash(flag, subjectId)) → bool
├── (error path)
│   └── defaultValue(flag)                                          (safe default)
└── recordExposure(flag, variant, ctx)                              [metric]

flagLifecycle(flag) → void
├── createFlag(flag, owner, expiresOn)
├── rollout(flag, steps: internal → 1% → 10% → 50% → 100%)
├── removeOldCodePath(flag)
├── deleteFlag(flag)
└── failBuildIfExpired(flag)                                        (CI check)
```

**Failure analysis**

- **Failures it handles**
  - A released feature misbehaving: turn it off in seconds.
  - Big-bang releases: exposure grows gradually.
- **Failures it causes when misused**
  - Flag debt: hundreds of stale flags and untested combinations.
  - Kill switches whose safe default is "on," so a flag service outage enables the risky path.
  - Per-request remote flag evaluation adding latency and a new dependency.
- **Configuration**
  - Release flags default to off; kill switches default to the safe state; every flag has an owner and an expiry date.
- **Signals**
  - Exposures per variant, error rate per variant, and the number of expired flags.
- **How to test**
  - Make the flag service unavailable; every flag must evaluate to its safe default.

### 2.6 R6: Shadow traffic

**Problem.** Some changes, such as a rewritten query engine or a new storage backend, cannot be safely tested with a canary because any difference in results matters, even if no errors appear.

**Solution.** Copy real requests to the new version in the background, discard its responses, and compare them with the current version's responses. Users only ever see the current version's results.

- **Use when:** rewrites and replacements where correctness must be compared result by result.
- **Do not use:** for writes unless the shadow version writes to an isolated store; when the copied load could harm shared dependencies.
- **Lives in:** a traffic mirroring layer and a comparison job.

```
mirrorRequest(request, ctx) → void
├── shouldMirror(request, sampleRate) → bool
├── sendToShadow(request, ctx) → Response                           (asynchronous, never blocks)
└── recordPair(requestId, primaryResponse, shadowResponse)

compareShadowResults(pairs) → Report
├── normalize(response) → comparable                                (ignore timestamps, ids)
├── diff(primary, shadow) → Difference | Same
├── categorize(differences) → categories
└── setGauge("shadow.mismatch_rate", rate)                          [metric]
```

**Failure analysis**

- **Failures it handles**
  - Silent correctness regressions that produce no errors.
- **Failures it causes when misused**
  - Shadow writes reaching shared storage or sending real notifications.
  - Extra load on shared dependencies from mirrored traffic.
- **Signals**
  - Mismatch rate by category, and shadow latency.
- **How to test**
  - Mirror traffic with a deliberately changed result; the comparison must report the mismatch.

### 2.7 R7: Migration-safe release ordering

**Problem.** Code and schema change on different schedules. If a deployment requires a schema that does not exist yet, or a migration removes something the running code still uses, the release fails no matter which deployment pattern is used.

**Solution.** Order every release so that each step is compatible with both its neighbors. Additive migrations run before the code that uses them; destructive migrations run only after no running code uses the old structure (D4). Contract changes follow the same rule: providers add before consumers use, and consumers stop using before providers remove.

- **Use when:** every release that includes a schema or contract change.
- **Do not use:** a migration and its dependent code change in one step.
- **Lives in:** the release pipeline.

```
planRelease(changes) → OrderedSteps
├── classifyChange(change) → additive | destructive | code
├── additive migrations → before code that depends on them
├── destructive migrations → after every reader has switched
├── ensureEachStepCompatible(steps) → Result                        [error]
└── emit OrderedSteps

executeRelease(steps, ctx) → Result
├── for each step
│   ├── step is migration → runMigrations(db, step.set, ctx)        (D4)
│   ├── step is code → canaryRelease(artifact, service, plan)       (R4)
│   └── verifyStep(step) → Result                                   [error]
└── (error path)
    └── halt; roll back only code steps, never destructive migrations
```

**Failure analysis**

- **Failures it handles**
  - Releases that fail because code and schema are out of step.
  - Rollbacks that are impossible because the schema has already changed.
- **Failures it causes when misused**
  - Treating a rename as a single step; it is always several (D4).
- **Signals**
  - Release step durations and halted releases by reason.
- **How to test**
  - Roll the code back after each step of a release; every rollback must leave a working system.

### 2.8 R8: Automated rollback

**Problem.** When a release goes wrong, every minute spent noticing and deciding is a minute of user impact. Manual rollbacks at night are slow and error-prone.

**Solution.** Define release health signals in advance (error rate, latency, objective burn rate, crash loops). When they breach thresholds during or shortly after a release, roll back automatically to the last known good version and notify the owning team. Rollback restores code and flags, never destructive schema changes.

- **Use when:** every automated release.
- **Do not use:** rollback for data problems; those need repair or point-in-time recovery (D9).
- **Lives in:** the release pipeline.

```
watchRelease(service, version, window) → Healthy | Breached(reason)
├── checkErrorRate(service, version) → score
├── checkLatency(service, version) → score
├── checkSloBurnRate(service) → score
├── checkCrashLoops(service, version) → score
└── combine(scores, thresholds) → verdict

rollback(service, reason, ctx) → Result
├── lastKnownGood(service) → Version
├── deploy(lastKnownGood, service, strategy: fastest safe)
├── revertFlags(changedDuring: release) → void
├── waitForReadiness(service) → Result                              [error]
├── recordAudit("rollback", service, reason, version)
├── logWarn(ctx, "automated rollback", {service, reason})           [log]
└── notifyOwner(service, reason)
```

**Failure analysis**

- **Failures it handles**
  - Bad releases staying live while people investigate.
- **Failures it causes when misused**
  - Rollback loops when the previous version is also broken (for example, after a schema change it cannot use).
  - Rolling back unrelated changes because health signals are not scoped to the release.
- **Configuration**
  - Thresholds relative to the pre-release baseline; a cap of one automated rollback per release before paging a person.
- **Signals**
  - Automated rollbacks per week and time from breach to recovery.
- **How to test**
  - Release a version that breaches thresholds; it must be rolled back automatically within the agreed time.

### 2.9 R9: Cell-based deployment

**Problem.** When every customer is served by the same deployment, any bad release, bad configuration change, or noisy tenant affects everyone at once.

**Solution.** Divide the system into cells, each a complete, independent copy of the services and their data serving a subset of tenants. A thin routing layer maps each tenant to its cell. Releases go to one cell at a time, so a defect affects only that cell's tenants, and large or regulated tenants can have dedicated cells.

- **Use when:** large multi-tenant platforms where blast radius matters, or tenants with isolation or residency requirements.
- **Do not use:** before the operational tooling to create, release, and move tenants between cells is automated.
- **Lives in:** the routing layer, the tenant directory, and the release pipeline.

```
routeToCell(request, ctx) → Endpoint
├── resolveTenant(ctx) → TenantId                                   [kernel]
├── lookupTenantCell(tenant) → CellId                               (cached directory)
└── endpointFor(cellId, ctx.region) → Endpoint

releaseByCell(artifact, cells, plan) → Result
├── orderCells(cells) → [internal, low-risk, …, high-risk]
├── for each cell
│   ├── canaryRelease(artifact, cell, plan)                         (R4)
│   ├── watchRelease(cell, version, bakeTime)                       (R8)
│   └── Breached → rollback(cell) and halt
└── markReleased(artifact, all cells)

moveTenantToCell(tenant, fromCell, toCell, ctx) → Result
└── same structure as moveTenantToShard (D5), plus updateTenantCell(tenant, toCell)
```

**Failure analysis**

- **Failures it handles**
  - A bad release, configuration change, or noisy tenant affecting every customer.
  - Residency and isolation requirements for specific tenants.
- **Failures it causes when misused**
  - Cross-cell dependencies that let a failure in one cell spread to others.
  - Manual cell operations that drift apart over time.
- **Signals**
  - Health per cell, tenants per cell, and load per cell.
- **How to test**
  - Break one cell; tenants in other cells must be unaffected.

---

## 3. Where each pattern belongs

- **Build pipeline:** R1 immutable, signed artifacts.
- **Release pipeline:** R2 or R3 as the rollout mechanism, R4 canary analysis on top, R7 release ordering for schema and contract changes, R8 automated rollback watching every release.
- **Service code:** R5 flags around new behavior, evaluated through `kernel/config`.
- **Traffic layer (gateway or mesh):** R4 traffic splitting, R6 mirroring, R9 routing to cells.
- **Platform:** R9 cell creation and tenant placement.

---

## 4. Failure map

- **Production differs from what was tested:** R1.
- **Downtime during deployment:** R2, R3.
- **A defect reaches every user at once:** R4, R9.
- **A released feature misbehaves:** R5 (turn it off without deploying).
- **A rewrite returns different results without errors:** R6.
- **A release fails because code and schema are out of step:** R7.
- **A bad release stays live while people investigate:** R8.
- **A bad release or noisy tenant affects every customer:** R9.

---
## 5. Related guides

1. **[Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **[Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **[Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **[Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **[Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **[Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **[Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **This guide: [Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.
