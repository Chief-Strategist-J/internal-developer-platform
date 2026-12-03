# Feature Implementation Guide: Database Patterns

How data is stored, read, changed, scaled, isolated, deleted, and recovered.

- **Scope:** nine database design patterns, where each belongs in the feature files, and a failure map.
- **Pattern identifiers:** D1 to D9.
- **Pattern format:** every pattern has the problem, the solution, when to use it, when not to, where it lives, its function structure, and a failure analysis (failures it handles, failures it causes when misused, configuration, signals, and how to test it).
- **Notation:** `name(params) → Return` is a function; indented children are the functions it calls, in execution order; `(error path)` and `(rejected path)` group functions that run only on failure or refusal. Tags: `[trace]` tracing, `[error]` errors, `[log]` logging, `[metric]` metrics, `[kernel]` shared kernel, `[cross]` another file or feature, `[v2.2]` depends on the proposed v2.2 contract amendments. Full notation is in [Foundations, Section 1](README-1-foundations.md#1-how-to-read-this-guide).
- **Language:** none assumed. Every structure here is a function structure, not code.

---

## Contents

- [1. Overview](#1-overview)
- [2. Patterns](#2-patterns)
   - [2.1 D1: Connection pooling with a fleet budget](#21-d1-connection-pooling-with-a-fleet-budget)
   - [2.2 D2: Read and write splitting](#22-d2-read-and-write-splitting)
   - [2.3 D3: Keyset pagination](#23-d3-keyset-pagination)
   - [2.4 D4: Expand and contract migrations](#24-d4-expand-and-contract-migrations)
   - [2.5 D5: Partitioning and sharding](#25-d5-partitioning-and-sharding)
   - [2.6 D6: Read models (CQRS projections)](#26-d6-read-models-cqrs-projections)
   - [2.7 D7: Row-level tenant isolation](#27-d7-row-level-tenant-isolation)
   - [2.8 D8: Soft delete, tombstones, and retention](#28-d8-soft-delete-tombstones-and-retention)
   - [2.9 D9: Backup and point-in-time recovery](#29-d9-backup-and-point-in-time-recovery)
- [3. Where each pattern belongs](#3-where-each-pattern-belongs)
- [4. Failure map](#4-failure-map)
- [5. Related guides](#5-related-guides)

---

## 1. Overview

The patterns in the [Design Patterns guide](README-3-design-patterns.md) protect calls to the database. The patterns in this guide decide how data is stored, read, changed, and scaled. Most data incidents in large systems come from a missing database pattern rather than a missing resilience pattern: a migration that locks a table, an offset query that scans millions of rows, a replica read that returns data the user just changed.

There are nine database patterns.

- **D1 Connection pooling with a fleet budget**
- **D2 Read and write splitting**
- **D3 Keyset pagination**
- **D4 Expand and contract migrations**
- **D5 Partitioning and sharding**
- **D6 Read models (CQRS projections)**
- **D7 Row-level tenant isolation**
- **D8 Soft delete, tombstones, and retention**
- **D9 Backup and point-in-time recovery**

Each pattern follows the same format as every pattern guide.

## 2. Patterns

### 2.1 D1: Connection pooling with a fleet budget

**Problem.** Every database has a hard limit on connections. Each instance of each service opens its own pool, so pool size multiplied by instance count multiplied by service count quickly exceeds that limit. When it does, new connections fail and every service that uses the database fails together.

**Solution.** Allocate pool sizes from a fleet-wide budget, place an external connection pooler between services and the database, and treat the pool as a bulkhead (Pattern 5) with a bounded wait.

- **Use when:** every service that uses a relational database.
- **Do not use:** pool sizes chosen per service without a shared budget; unbounded waits for a connection.
- **Lives in:** `kernel/consistency/unitOfWork` (connection provider) and the adapter factory.

```
createConnectionPool(config) → Pool
├── resolvePoolSize(serviceBudget, instanceCount) → int
├── connectThroughPooler(poolerAddress, credentials) → Pool
├── setAcquireTimeout(pool, maxWait) → void
├── setMaxLifetime(pool, duration) → void
├── registerHealthCheck("db.pool", poolHealth, critical: true)      [kernel]
└── exportPoolMetrics(pool) → void
    ├── setGauge("db.pool.in_use", inUse)                           [metric]
    ├── setGauge("db.pool.waiting", waiting)                        [metric]
    └── recordDuration("db.pool.acquire", ms)                       [metric]

acquireConnection(pool, ctx) → Result<Connection, PortError>
├── effectiveTimeout(acquireTimeout, ctx)                           [kernel]
├── pool.acquire(timeout) → Connection | Timeout
└── (error path)
    ├── retryablePortError("pool_exhausted")                        [error]
    └── incrementCounter("db.pool.exhausted")                       [metric]
```

**Failure analysis**

- **Failures it handles**
  - Database connection limit exhaustion during scale-out or traffic spikes.
  - Connection storms when every instance restarts at once.
  - Stale connections after a database failover (handled by maximum lifetime).
- **Failures it causes when misused**
  - A pool too small: requests queue for connections and time out while the database is idle.
  - Transaction-level pooling with session state (prepared statements, session variables) that is lost between transactions.
- **Configuration**
  - Total connections across the fleet below the database limit, with headroom for administration and migrations.
  - Acquire timeout well below the request deadline.
- **Signals**
  - Pool in-use and waiting gauges, acquire latency, and pool exhaustion counts.
- **How to test**
  - Scale instances to the maximum planned count; total connections must stay within the budget.

### 2.2 D2: Read and write splitting

**Problem.** A single primary database handles every read and write. Read traffic usually dominates, and the primary becomes the bottleneck long before writes do.

**Solution.** Send writes and strongly consistent reads to the primary, and send reads that tolerate a small delay to replicas. Replicas lag behind the primary, so a read that follows the caller's own write must either go to the primary or wait until the replica has caught up (read-your-writes).

- **Use when:** read-heavy workloads where some reads tolerate slight staleness.
- **Do not use:** replica reads for decisions inside a write (load for update always uses the primary); replica reads immediately after the caller's own write without a consistency check.
- **Lives in:** the repository adapter, chosen per call by the service.

```
resolveReadTarget(readConsistency, ctx) → Primary | Replica
├── readConsistency == strong → Primary
├── ctx.lastWritePosition present
│   └── replicaHasCaughtUp(replica, lastWritePosition) → bool
└── otherwise → Replica

recordWritePosition(ctx, commitPosition) → void                     (for read-your-writes)

get(id, tx, readConsistency) → Result<<Entity>, NotFound | PortError>
├── tx present → use tx connection (primary)
├── resolveReadTarget(readConsistency, ctx)
├── executeQuery(FLOW_SELECT_<ENTITY>_BY_ID, [id], target)
├── setSpanAttributes(span, {db.target})                            [trace]
└── (error path)
    └── replica unavailable → retry on primary                      [error]
        └── incrementCounter("db.replica.fallback")                 [metric]
```

**Failure analysis**

- **Failures it handles**
  - Primary overload from read traffic.
  - Replica failure: reads fall back to the primary.
- **Failures it causes when misused**
  - **Stale read after own write:** a user saves a change and the next page shows the old value.
  - **Decisions on stale data:** a balance or stock check on a replica approves something the primary would reject.
  - **Replica lag spikes** during heavy writes silently making every replica read stale.
- **Configuration**
  - Default to the primary for anything inside a write path; opt in to replicas per read.
  - Remove a replica from rotation when its lag exceeds a threshold.
- **Signals**
  - Replica lag in seconds, share of reads per target, and replica fallback counts.
- **How to test**
  - Write, then read with read-your-writes; the read must return the new value even with artificial replica lag.

### 2.3 D3: Keyset pagination

**Problem.** Offset pagination (`skip N, take 20`) forces the database to read and discard every skipped row. It gets slower with every page, and rows inserted or deleted between requests cause items to be skipped or repeated.

**Solution.** Paginate by a stable, indexed sort key. Each page returns an opaque cursor encoding the last row's key; the next page asks for rows after that key. Every page costs the same, and concurrent changes do not shift the results.

- **Use when:** every list endpoint and every batch job that walks a table.
- **Do not use:** offset pagination on large or growing tables; sorting on columns that are not indexed or not unique.
- **Lives in:** the service (`list<Entities>`), the repository adapter, and `FLOW_SELECT_*` queries.

```
list<Entities>(input, ctx) → Result<Page<<Entity>>, DomainError>
├── decodeCursor(input.cursor) → Result<Cursor, InvalidInput>
│   ├── verifyCursorSignature(cursor) → bool                        [error]
│   └── ensureCursorMatchesSort(cursor, sort) → Result              [error]
├── applySortAllowlist(query) → Result<Query>                       (indexed sorts only)
├── clampPageSize(query, MAX_PAGE_SIZE) → Query
├── repository.find(queryAfter(cursor), pageSize + 1)               [cross]
├── hasMore(rows, pageSize) → bool
└── encodeCursor(lastRow.sortKey, lastRow.id) → string
    └── signCursor(payload) → string
```

**Failure analysis**

- **Failures it handles**
  - Deep pages timing out on large tables.
  - Items skipped or repeated when data changes between page requests.
- **Failures it causes when misused**
  - A non-unique sort key without a tie-breaker: rows with equal keys are skipped.
  - Unsigned cursors that clients can edit to read beyond their scope.
- **Configuration**
  - Always add the primary key as the final tie-breaker; back every allowed sort with a matching index.
- **Signals**
  - List query latency by page depth (should be flat) and rejected cursors.
- **How to test**
  - Insert rows while paging through a list; no row may be returned twice and no row present at the start may be skipped.

### 2.4 D4: Expand and contract migrations

**Problem.** A schema change that renames, retypes, or removes a column breaks every running instance that still uses the old shape. Large migrations also lock tables and block live traffic.

**Solution.** Break every breaking change into backward-compatible steps, each deployed separately. First expand (add the new structure), then write to both, then backfill old rows in small throttled batches, then switch reads, then stop writing the old structure, and finally contract (remove it). Each step works with both the previous and the next version of the code, so deployments and rollbacks are always safe. Migrations run as a separate command, never during application start-up.

- **Use when:** every schema change that is not purely additive.
- **Do not use:** renames or drops in a single step; migrations inside application start-up; long-running locks on live tables.
- **Lives in:** the migration command (CLI handler `migrate`) and the backfill job.

```mermaid
flowchart LR
    E["1. Expand<br/>add new column"] --> W["2. Deploy<br/>write old and new"]
    W --> B["3. Backfill<br/>throttled batches"]
    B --> R["4. Deploy<br/>read new"]
    R --> S["5. Deploy<br/>stop writing old"]
    S --> C["6. Contract<br/>drop old column"]
```

```
runMigrations(db, migrationSet, ctx) → Result<Applied[], MigrationError>
├── acquireMigrationLock(db) → Lock | Busy                          [error]
├── listPendingMigrations(db, migrationSet) → Migration[]
├── for each migration
│   ├── ensureBackwardCompatible(migration) → Result                [error]
│   ├── setLockTimeout(db, short) → void
│   ├── setStatementTimeout(db, bounded) → void
│   ├── applyMigration(migration) → Result                          [error]
│   ├── recordAppliedVersion(migration) → void
│   └── addSpanEvent(span, "migration.applied", {version})          [trace]
├── releaseMigrationLock(lock) → void
└── (error path)
    ├── logError(ctx, "migration failed", {version})                [log]
    └── stop; never continue past a failed migration

runBackfill(job, ctx) → Result<count, PortError>
├── runAsSingleton(job.name, ttl, ctx)                              [kernel]
├── loadCheckpoint(job.name) → Cursor
├── loop
│   ├── fetchBatch(cursor, batchSize) → Row[]
│   ├── transformBatch(rows) → Row[]
│   ├── writeBatch(rows, fencingToken) → Result
│   ├── saveCheckpoint(job.name, nextCursor) → void
│   ├── throttle(rateLimit) → void
│   └── setGauge("backfill.progress", percent, {job})               [metric]
└── markBackfillComplete(job.name) → void
```

**Failure analysis**

- **Failures it handles**
  - Running instances breaking because the schema changed underneath them.
  - Rollbacks that are impossible because the old code no longer matches the schema.
  - Table locks blocking production traffic during migrations.
- **Failures it causes when misused**
  - Skipping a step (dropping the old column before every reader has switched) brings back the original breakage.
  - Backfills without throttling saturate the database and slow every request.
  - Two instances running the same migration at once without a lock.
- **Configuration**
  - Short lock timeouts so a migration fails fast instead of queueing behind live traffic.
  - Backfill batch sizes small enough to keep each transaction short.
- **Signals**
  - Migration duration, lock wait time, backfill progress, and database load during backfills.
- **How to test**
  - Run the previous and next code versions against the schema at every step; both must work.

### 2.5 D5: Partitioning and sharding

**Problem.** A single table or database eventually outgrows one machine: queries slow down, maintenance takes hours, and one hot tenant affects everyone.

**Solution.** Partition large tables by a key that matches the main access pattern (time for append-heavy data, tenant or entity for lookups), so queries and maintenance touch only the relevant partitions. When one database is no longer enough, shard by the same key across several databases, with a routing function that maps each key to its shard.

- **Use when:** tables or tenants that grow without bound, or data with time-based retention.
- **Do not use:** before measurements show it is needed; partition keys that most queries do not filter on; cross-shard transactions.
- **Lives in:** the repository adapter (routing) and the migration command (partition management).

```
resolveShard(partitionKey) → ShardId
├── hashKey(partitionKey) → int
├── lookupShardMap(hash) → ShardId                                  (directory or hash ring)
└── setSpanAttributes(span, {db.shard})                             [trace]

connectionForShard(shardId) → Pool

managePartitions(table, policy, ctx) → void                         (scheduled job)
├── runAsSingleton("partitions.<table>", ttl, ctx)                  [kernel]
├── createUpcomingPartitions(table, policy.ahead) → void
├── detachExpiredPartitions(table, policy.retention) → void
└── archiveDetachedPartitions(partitions) → void

moveTenantToShard(tenant, fromShard, toShard, ctx) → Result
├── copyTenantData(tenant, fromShard, toShard)
├── replicateChanges(tenant) until lag ≈ 0
├── freezeWrites(tenant) → void
├── verifyCounts(tenant, fromShard, toShard) → Result               [error]
├── updateShardMap(tenant, toShard) → void
└── unfreezeWrites(tenant) → void
```

**Failure analysis**

- **Failures it handles**
  - Tables too large to query or maintain efficiently.
  - One tenant's load affecting all tenants.
  - Slow deletion of old data (dropping a partition replaces deleting millions of rows).
- **Failures it causes when misused**
  - Queries without the partition key scan every partition or every shard.
  - Hot partitions when the key is skewed (one huge tenant, or every write going to "today").
  - Cross-shard joins and transactions that cannot be made atomic.
- **Configuration**
  - Choose the key from the dominant query pattern; create time partitions well ahead of time.
- **Signals**
  - Load per partition or shard, queries without partition filters, and partition creation failures.
- **How to test**
  - Move a tenant between shards under write load; no write may be lost and reads must stay correct throughout.

### 2.6 D6: Read models (CQRS projections)

**Problem.** The shape that makes writes safe (normalized, versioned entities) is often the wrong shape for reads (lists, dashboards, search, joins across features). Complex read queries against the write model slow down writes and couple features together.

**Solution.** Keep the write model as the source of truth, and build separate read models from its events: denormalized tables, search indexes, or caches shaped for specific queries. Read models are eventually consistent and can be rebuilt from scratch at any time by replaying events.

- **Use when:** read patterns that differ substantially from the write shape; reads that combine data from several features.
- **Do not use:** read models for decisions that need current data; a read model as anyone's source of truth.
- **Lives in:** an event handler (H3) and a reaction (S3) that update the projection.

```
project<Event>(event, ctx) → Result
├── checkProcessed(tx, event.eventId, "projection.<name>")          [kernel]
├── upsertIfNewer(readModel, toReadRow(event), event.entityVersion) [cross]
├── recordProcessed(tx, event.eventId, "projection.<name>")         [kernel]
└── setGauge("projection.lag_seconds", now − event.occurredAt)      [metric]

rebuildProjection(name, ctx) → Result
├── runAsSingleton("projection.rebuild.<name>", ttl, ctx)           [kernel]
├── createShadowReadModel(name) → ReadModel
├── replayEvents(fromStart, into: shadow)
├── verifyShadow(shadow, sampleChecks) → Result                     [error]
└── swapReadModel(name, shadow) → void
```

**Failure analysis**

- **Failures it handles**
  - Expensive read queries slowing down the write path.
  - Corrupted or outdated read data: rebuild from events.
- **Failures it causes when misused**
  - Users seeing stale data right after their own change, unless the interface accounts for eventual consistency.
  - Projections that silently stop updating when their consumer fails.
- **Configuration**
  - Alert on projection lag; make every projection rebuildable.
- **Signals**
  - `projection.lag_seconds` per projection and rebuild duration.
- **How to test**
  - Rebuild a projection from scratch; it must match the incrementally maintained one.

### 2.7 D7: Row-level tenant isolation

**Problem.** In a shared database, every query must filter by tenant. A single query that forgets the filter, written in a hurry during an incident, leaks one tenant's data to another.

**Solution.** Enforce tenant filtering in two independent places: the repository adds the tenant filter to every query automatically, and the database enforces row-level security policies keyed on a session variable set at the start of each transaction. Either one alone is enough to prevent a leak; together they survive a mistake in either.

- **Use when:** any shared-schema multi-tenant data.
- **Do not use:** tenant ids taken from request input instead of the authenticated context; administrative queries that bypass policies without auditing.
- **Lives in:** the unit of work (session variable), the repository adapter (filter), and migrations (policies).

```
beginTenantTransaction(ctx) → Tx
├── beginTransaction(ctx)                                           [kernel]
├── setSessionTenant(tx, ctx.tenant) → void
└── ensureTenantSet(tx) → Result                                    [error]

scopeToTenant(query, ctx.tenant) → Query                            (repository, every query)

enableRowLevelSecurity(table) → Migration                           (migration)
└── createTenantPolicy(table, "tenant_id = session tenant") → void

runAdministrativeQuery(query, reason, ctx) → Result                 (bypasses policies)
├── ensureOperatorScope(ctx.principal, "admin.cross_tenant")        [error]
├── recordAudit(operator, query, reason, ctx.traceId)
└── executeWithoutPolicies(query)
```

**Failure analysis**

- **Failures it handles**
  - Cross-tenant data leaks from a missing filter in application code.
- **Failures it causes when misused**
  - Connection pooling that reuses a connection with the previous tenant's session variable still set.
  - Background jobs running without a tenant and either seeing nothing or bypassing policies.
- **Configuration**
  - Set the tenant per transaction (not per connection) and reset it on release.
- **Signals**
  - Queries executed without a tenant set, and administrative bypass counts.
- **How to test**
  - For every endpoint, request another tenant's resource with a valid token; the response must be not found.

### 2.8 D8: Soft delete, tombstones, and retention

**Problem.** Physically deleting rows immediately loses the ability to undo mistakes, breaks references held elsewhere, and leaves consumers of copies and caches unaware that the entity is gone. Keeping everything forever violates retention and privacy requirements.

**Solution.** Mark deleted entities with a deletion timestamp and publish a deletion event (a tombstone) so that copies, caches, and indexes remove them too. A scheduled purge job physically removes rows after the retention period. Personal data that must be erased everywhere, including backups, is encrypted with a per-subject key that is destroyed on erasure.

- **Use when:** user-facing deletes, data with legal retention rules, data copied to other features.
- **Do not use:** soft delete without filtering deleted rows from every query; retention without a purge job.
- **Lives in:** the service (delete command), the repository (default filter), and a scheduled purge job.

```
delete<Entity>(input, ctx) → Result<void, DomainError>              (S1 shape)
├── load<Entity>(id, tx, span)
├── authorize<Operation>(principal, entity, ctx)
├── markDeleted(entity, ctx.now) → <Entity>
├── save<Entity>(deleted, entity.version, tx, span)
├── enqueue<Entity>Deleted(deleted, ctx, tx, span)                  [v2.2]
└── recordIdempotency(key, input, ok, tx)                           [v2.2]

excludeDeleted(query) → Query                                       (repository default)

purgeExpired(policy, ctx) → count                                   (scheduled job)
├── runAsSingleton("purge.<f>", ttl, ctx)                           [kernel]
├── loop
│   ├── fetchExpiredBatch(policy.retention, batchSize) → Row[]
│   ├── hardDeleteBatch(rows) → void
│   └── throttle(rateLimit) → void
└── recordPurge(count, policy)                                      [log][metric]

eraseSubject(subjectId, ctx) → Result                               (privacy erasure)
├── destroySubjectKey(subjectId) → void
└── enqueueSubjectErased(subjectId, ctx)                            [v2.2]
```

**Failure analysis**

- **Failures it handles**
  - Accidental deletes that need to be undone.
  - Stale copies and caches still showing deleted entities.
  - Data kept longer than the law or policy allows.
- **Failures it causes when misused**
  - Deleted rows reappearing in queries that forget the filter.
  - Unique constraints blocking re-creation of an entity with the same natural key after a soft delete.
- **Configuration**
  - Default the repository to exclude deleted rows; include deletion status in unique indexes where re-creation is allowed.
- **Signals**
  - Rows awaiting purge, purge job duration, and erasure requests completed.
- **How to test**
  - Delete an entity; it must disappear from the owner, every copy, cache, and search index.

### 2.9 D9: Backup and point-in-time recovery

**Problem.** Replication protects against losing a machine, not against losing data. A bad migration, a buggy deployment, or an accidental delete is replicated to every replica within seconds.

**Solution.** Take regular full backups and continuously archive the write-ahead log, so the database can be restored to any moment within the retention window. Restores are tested on a schedule, and the ability to restore a single tenant or table is planned before it is needed.

- **Use when:** every database that holds data you cannot regenerate.
- **Do not use:** replicas as the backup strategy; backups that have never been restored.
- **Lives in:** platform operations, with a CLI command for verified restores.

```
scheduleBackups(policy) → void
├── takeFullBackup(db) → BackupId                                   (daily)
├── archiveWriteAheadLog(db) → void                                 (continuous)
├── verifyBackupIntegrity(backupId) → Result                        [error]
└── setGauge("backup.age_hours", age)                               [metric]

restoreToPointInTime(target, timestamp, ctx) → Result               (CLI command, audited)
├── ensureConfirmedForProduction(args, environment)                 [error]
├── restoreBaseBackup(target, nearestBefore(timestamp))
├── replayWriteAheadLog(target, until: timestamp)
├── verifyRestoredData(target, checks) → Result                     [error]
└── recordAudit(operator, target, timestamp, outcome)

restoreTenant(tenant, timestamp, ctx) → Result
├── restoreToPointInTime(scratchDatabase, timestamp, ctx)
├── extractTenantRows(scratchDatabase, tenant) → Rows
└── mergeIntoProduction(tenant, rows, conflictPolicy) → Result

drillRestore(schedule) → Report                                     (scheduled exercise)
└── measure actual recovery time and recovery point
```

**Failure analysis**

- **Failures it handles**
  - Data corruption or deletion that has already been replicated everywhere.
  - Loss of an entire database or region.
- **Failures it causes when misused**
  - Backups that fail silently for weeks.
  - Restores that take far longer than anyone assumed, discovered during an incident.
- **Configuration**
  - Retention long enough to catch problems noticed late; restore drills at least quarterly.
- **Signals**
  - Backup age, backup failures, and measured restore duration from drills.
- **How to test**
  - Restore to a timestamp just before a simulated bad migration; the data must match that moment.

---

## 3. Where each pattern belongs

- **Connection provider and adapter factory:** D1 connection pooling with a fleet budget.
- **Repository adapter (A1):** D2 read and write splitting, D3 keyset pagination, D5 shard routing, D7 tenant filter, D8 default exclusion of deleted rows.
- **Unit of work:** D7 tenant session variable set per transaction.
- **Service (S1, S2):** D3 cursor handling in list operations, D8 delete commands that publish tombstones.
- **Event handlers and reactions (H3, S3):** D6 read model projections.
- **Migration command (H4) and jobs:** D4 expand and contract steps, D5 partition management, D7 row-level policies, D8 purge jobs.
- **Platform operations:** D9 backups, point-in-time recovery, and restore drills.

---

## 4. Failure map

- **Database connection limit reached:** D1.
- **Primary overloaded by reads:** D2, D6, and cache-aside from the Design Patterns guide.
- **User does not see their own change:** D2 (read-your-writes).
- **Deep pages time out or skip items:** D3.
- **A schema change breaks running code or locks a table:** D4.
- **A table or tenant outgrows one machine:** D5.
- **Complex read queries slow down writes:** D6.
- **One tenant sees another tenant's data:** D7.
- **Deleted data remains in copies, caches, or indexes:** D8.
- **Data kept longer than allowed:** D8 (purge and erasure).
- **Corruption or deletion has replicated everywhere:** D9.

---
## 5. Related guides

1. **[Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **[Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **[Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **This guide: [Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **[Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **[Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **[Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **[Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.
