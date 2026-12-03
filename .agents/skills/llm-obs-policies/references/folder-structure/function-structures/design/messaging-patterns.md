# Feature Implementation Guide: Messaging Patterns (Kafka)

Patterns for producing to and consuming from a partitioned durable log such as Kafka.

- **Scope:** ten messaging patterns specific to a partitioned log, where each belongs, and a failure map. General messaging patterns (outbox, idempotent consumer, dead-letter queue, backpressure) are in the Design Patterns guide.
- **Pattern identifiers:** K1 to K10.
- **Pattern format:** every pattern has the problem, the solution, when to use it, when not to, where it lives, its function structure, and a failure analysis (failures it handles, failures it causes when misused, configuration, signals, and how to test it).
- **Notation:** `name(params) → Return` is a function; indented children are the functions it calls, in execution order; `(error path)` and `(rejected path)` group functions that run only on failure or refusal. Tags: `[trace]` tracing, `[error]` errors, `[log]` logging, `[metric]` metrics, `[kernel]` shared kernel, `[cross]` another file or feature, `[v2.2]` depends on the proposed v2.2 contract amendments. Full notation is in [Foundations, Section 1](README-1-foundations.md#1-how-to-read-this-guide).
- **Language:** none assumed. Every structure here is a function structure, not code.

---

## Contents

- [1. Overview](#1-overview)
- [2. Patterns](#2-patterns)
   - [2.1 K1: Topic and partition key design](#21-k1-topic-and-partition-key-design)
   - [2.2 K2: Reliable producer](#22-k2-reliable-producer)
   - [2.3 K3: Commit after processing](#23-k3-commit-after-processing)
   - [2.4 K4: Rebalance-safe consumers](#24-k4-rebalance-safe-consumers)
   - [2.5 K5: Non-blocking retry topics](#25-k5-non-blocking-retry-topics)
   - [2.6 K6: Transactional read-process-write](#26-k6-transactional-read-process-write)
   - [2.7 K7: Compacted topics for state](#27-k7-compacted-topics-for-state)
   - [2.8 K8: Schema registry, compatibility, and envelope](#28-k8-schema-registry-compatibility-and-envelope)
   - [2.9 K9: Log-based outbox (change data capture)](#29-k9-log-based-outbox-change-data-capture)
   - [2.10 K10: Replay and reprocessing](#210-k10-replay-and-reprocessing)
- [3. Where each pattern belongs](#3-where-each-pattern-belongs)
- [4. Failure map](#4-failure-map)
- [5. Related guides](#5-related-guides)

---

## 1. Overview

A durable log such as Kafka is the backbone of the TELL connection style: events and effects leave a service through the outbox, travel through the log, and arrive at consumers in other features and domains. The log gives ordering within a partition, durability through replication, and the ability to replay history. It does not give exactly-once delivery to the outside world, ordering across partitions, or protection against a consumer that commits offsets too early. Those come from how producers, topics, and consumers are designed.

The general messaging patterns (transactional outbox, idempotent consumer, dead-letter queue, backpressure) are described in the [Design Patterns guide](README-3-design-patterns.md). This guide covers the patterns specific to working with a partitioned log.

There are ten messaging patterns.

- **K1 Topic and partition key design**
- **K2 Reliable producer**
- **K3 Commit after processing**
- **K4 Rebalance-safe consumers**
- **K5 Non-blocking retry topics**
- **K6 Transactional read-process-write**
- **K7 Compacted topics for state**
- **K8 Schema registry, compatibility, and envelope**
- **K9 Log-based outbox (change data capture)**
- **K10 Replay and reprocessing**

```mermaid
flowchart LR
    OB["Outbox<br/>(service database)"] --> RL["Relay or CDC (K9)"]
    RL --> PR["Producer (K2)"]
    PR --> TP["Topic, partitioned by key (K1)<br/>schema checked (K8)"]
    TP --> CG["Consumer group (K3, K4)"]
    CG --> SV["Service handler"]
    CG -- "transient failure" --> RT["Retry topics (K5)"]
    RT --> CG
    CG -- "permanent failure" --> DL["Dead-letter topic"]
    TP --> CT["Compacted topic (K7)"]
    TP --> RP["Replay (K10)"]
```

---

## 2. Patterns

### 2.1 K1: Topic and partition key design

**Problem.** Ordering in a log only exists within one partition. If events for the same entity land in different partitions, consumers can see them out of order. If one key carries most of the traffic, one partition becomes a hot spot that no amount of scaling fixes. And because changing the partition count reshuffles keys, a bad initial choice is expensive to undo.

**Solution.** Name topics after the domain fact they carry (`<f>.events`, one topic per entity type or bounded context), partition by the key whose order matters (usually the entity id), and choose the partition count from projected peak throughput and maximum consumer parallelism, sized for years rather than today.

- **Use when:** creating any topic.
- **Do not use:** random or round-robin keys for data whose order matters; a single topic for unrelated event types with different retention and consumers; partition counts chosen for today's load.
- **Lives in:** the event contract (`partitionKey`), the producer, and topic provisioning (infrastructure as code).

```
designTopic(contract) → TopicSpec
├── topicName(domain, entityType) → "<domain>.<entity>.events"
├── partitionKey(contract) → field                                  (entity id by default)
├── partitionCount(peakEventsPerSecond, perPartitionThroughput, maxConsumers) → int
├── replicationFactor() → 3
├── minInSyncReplicas() → 2
├── retention(contract.replayWindow, worstOutage) → Duration
└── cleanupPolicy(kind) → delete | compact                          (K7 for compact)

partitionFor(key, partitionCount) → int
└── stableHash(key) mod partitionCount

detectHotPartition(topic) → Report
├── loadPerPartition(topic) → map
├── skew(load) → ratio
└── setGauge("messaging.partition.skew", ratio, {topic})            [metric]
```

**Failure analysis**

- **Failures it handles**
  - Out-of-order processing of events for the same entity.
  - Consumers unable to scale because there are fewer partitions than consumers.
- **Failures it causes when misused**
  - **Hot partitions:** one tenant or entity dominating a key, so one consumer lags while others idle.
  - **Repartitioning:** increasing partitions later breaks per-key ordering for messages in flight.
  - **Over-partitioning:** thousands of partitions increase broker memory, file handles, and rebalance time.
- **Configuration**
  - Replication factor 3, minimum in-sync replicas 2.
  - Retention longer than the longest consumer outage you must survive.
- **Signals**
  - Load and lag per partition, partition skew.
- **How to test**
  - Produce events for one entity concurrently from several producers; the consumer must see them in version order.

### 2.2 K2: Reliable producer

**Problem.** A producer that acknowledges a write before it is replicated loses messages when a broker fails. A producer that retries without idempotence writes duplicates. A producer that buffers without limit runs out of memory during a broker outage.

**Solution.** Produce with acknowledgement from all in-sync replicas, enable idempotent production so broker-side retries do not create duplicates, bound the buffer, and treat a send as complete only when the acknowledgement arrives. In this architecture the producer is driven by the outbox relay, so a failed send leaves the row in the outbox and is retried later.

- **Use when:** every producer.
- **Do not use:** fire-and-forget sends for events that matter; unbounded in-memory buffers.
- **Lives in:** `kernel/consistency/outbox` relay and the messaging client configuration.

```
createProducer(config) → Producer
├── setAcks(all)
├── enableIdempotence(true)
├── setMaxInFlight(perConnection ≤ 5)                               (keeps ordering with idempotence)
├── setDeliveryTimeout(bounded)
├── setBufferLimit(bytes)
├── setBatching(linger, batchSize)
├── setCompression(codec)
└── registerHealthCheck("messaging.producer", producerHealth, critical: false)   [kernel]

send(topic, key, envelope, ctx) → Result<Offset, PortError>
├── injectTraceContext(envelope.headers, span)                      [trace][kernel]
├── producer.send(topic, key, envelope) → Ack | Error
├── setSpanAttributes(span, {messaging.topic, messaging.partition}) [trace][kernel]
└── (error path)
    ├── isRetriableSendError(err) → retryablePortError              [error]
    ├── isFatalSendError(err) → permanentPortError                  [error]
    └── incrementCounter("messaging.produce.errors", {topic, code}) [metric]
```

**Failure analysis**

- **Failures it handles**
  - Broker failure after acknowledgement: data is already on several replicas.
  - Network retries between producer and broker creating duplicates.
- **Failures it causes when misused**
  - `acks` lower than all: silent loss on leader failure.
  - Minimum in-sync replicas of 1: a single surviving replica accepts writes and can lose them.
  - Unbounded buffers during an outage leading to out-of-memory crashes.
- **Configuration**
  - Acks all, idempotence on, bounded delivery timeout, compression for throughput.
- **Signals**
  - Produce error rate, request latency, buffer usage, and outbox lag.
- **How to test**
  - Kill the partition leader during production; no acknowledged message may be lost and none duplicated.

### 2.3 K3: Commit after processing

**Problem.** A consumer that commits its offset before finishing the work loses that work if it crashes in between. A consumer that commits automatically on a timer can commit messages it has not processed yet.

**Solution.** Disable automatic commits. Commit an offset only after the message has been processed successfully or has been sent to the dead-letter or retry topic. Within a partition, commit the highest offset below which everything is complete, so that concurrent processing never commits past an unfinished message.

- **Use when:** every consumer.
- **Do not use:** automatic commits; committing before the state change is durable.
- **Lives in:** the event handler (H3) and `kernel/consistency/consumer`.

```
consumeLoop(consumer, handler, ctx) → void
├── poll(maxRecords, timeout) → Record[]
├── for each partition: process records in order
│   ├── handler.onMessage(record) → AckDecision
│   ├── markComplete(partition, offset) → void
│   └── committableOffset(partition) → offset                       (highest contiguous complete)
├── commitOffsets(committableOffsets)
├── setGauge("messaging.consumer.lag", lag, {group, partition})     [metric]
└── (error path)
    ├── commit failure → retry commit; never re-poll past uncommitted work
    └── logWarn(ctx, "offset commit failed", {group})               [log]
```

**Failure analysis**

- **Failures it handles**
  - Crash between processing and commit: the message is redelivered (and deduplicated by the idempotent consumer).
- **Failures it causes when misused**
  - Committing before processing: messages silently lost on crash.
  - Parallel processing without contiguous commits: an unfinished message is skipped after restart.
- **Configuration**
  - Automatic commit off; commit after each batch or on a short interval.
- **Signals**
  - Consumer lag, commit latency, commit failures, redelivery counts.
- **How to test**
  - Kill the consumer after processing and before commit; the message must be redelivered and produce exactly one effect.

### 2.4 K4: Rebalance-safe consumers

**Problem.** When consumers join or leave a group, partitions move between them. During a naive rebalance every consumer stops, in-flight work can be processed twice or abandoned, and frequent restarts cause rebalance storms that stop consumption entirely.

**Solution.** Use cooperative (incremental) rebalancing so only moved partitions pause, give consumers stable identities so a quick restart does not trigger a rebalance, and on revocation finish or abandon in-flight work for the revoked partitions and commit before releasing them.

- **Use when:** every consumer group.
- **Do not use:** long processing inside the poll loop that exceeds the maximum poll interval.
- **Lives in:** the consumer configuration and `kernel/consistency/consumer`.

```
configureConsumer(config) → Consumer
├── setAssignmentStrategy(cooperative)
├── setStaticMemberId(instanceId)                                   (stable identity across restarts)
├── setSessionTimeout(bounded)
└── setMaxPollInterval(longer than worst-case batch)

onPartitionsRevoked(partitions, ctx) → void
├── stopFetching(partitions)
├── finishInFlight(partitions, deadline)
├── commitOffsets(committableOffsets(partitions))
├── addSpanEvent(span, "rebalance.revoked", {count})                [trace]
└── incrementCounter("messaging.rebalances", {group})               [metric]

onPartitionsAssigned(partitions, ctx) → void
├── resumeFrom(committedOffsets(partitions))
└── warmPartitionState(partitions)                                  (local state, if any)
```

**Failure analysis**

- **Failures it handles**
  - Consumption stopping for the whole group during deployments.
  - Duplicate processing when partitions move mid-batch.
- **Failures it causes when misused**
  - Processing that exceeds the maximum poll interval: the consumer is evicted and a rebalance starts in a loop.
  - Static identities reused by two instances at once.
- **Signals**
  - Rebalances per hour, time spent rebalancing, partitions per consumer.
- **How to test**
  - Roll the consumer deployment under load; consumption must continue on unaffected partitions and no message may be lost.

### 2.5 K5: Non-blocking retry topics

**Problem.** Retrying a failed message in place blocks every message behind it in the same partition. If the failure lasts minutes, the whole partition stops, even for entities that would succeed.

**Solution.** On a transient failure, commit the original message and publish it to a retry topic with a delay (for example 1 minute, then 10 minutes, then 1 hour). A retry consumer processes each tier after its delay. After the last tier, the message goes to the dead-letter topic. The trade-off is ordering: a retried message is processed after later messages for the same key. Where per-key order matters, use blocking retries with backpressure instead, or pause only that key.

- **Use when:** consumers whose messages are independent, where throughput matters more than per-key order.
- **Do not use:** where events for the same entity must be applied in order; for permanent failures, which go directly to the dead-letter topic.
- **Lives in:** the event handler (H3) acknowledgement decision and `kernel/consistency/deadLetter`.

```
routeFailure(envelope, err, attempt, ctx) → AckDecision
├── isRetryable(err) → bool                                         [kernel]
├── orderingRequired(envelope.type) → bool
├── orderingRequired → blocking retry (backoff + pause partition)   (Design Patterns, Pattern 10)
├── nextRetryTier(attempt) → Tier | none
├── Tier → publishToRetryTopic(envelope, tier, attempt + 1)
│   ├── setHeader(envelope, "retry-attempt", attempt + 1)
│   ├── setHeader(envelope, "not-before", now + tier.delay)
│   └── injectTraceContext(envelope.headers, span)                  [trace]
├── none → sendToDeadLetter(envelope, reason, attempt, ctx)         [kernel]
└── commitOffset(original)

retryConsumer(tier) → void
├── poll(tier.topic)
├── waitUntil(envelope.notBefore)                                   (pause partition, not sleep in loop)
└── handler.onMessage(envelope)
```

**Failure analysis**

- **Failures it handles**
  - One failing message blocking a whole partition.
  - Short downstream outages: messages succeed on a later tier.
- **Failures it causes when misused**
  - Out-of-order application of events for the same entity.
  - Retry topics without a final dead-letter: messages cycle forever.
- **Configuration**
  - Two or three tiers with growing delays; the total delay shorter than any business deadline for the message.
- **Signals**
  - Messages per retry tier, success rate per tier, dead-letter rate.
- **How to test**
  - Fail a message transiently twice; it must succeed on the second tier while other messages in its partition continue.

### 2.6 K6: Transactional read-process-write

**Problem.** A stream processor that reads from one topic and writes to another can crash after writing the output but before committing the input offset, producing duplicate outputs on restart.

**Solution.** Use the log's transactions to write the output messages and commit the input offsets atomically. Downstream consumers read only committed messages. This gives exactly-once processing within the log. It does not extend to side effects outside the log (databases, external calls), which still need idempotency.

- **Use when:** pure stream transformations from topic to topic (enrichment, aggregation, routing).
- **Do not use:** as a substitute for idempotency when the processing writes to a database or calls another system.
- **Lives in:** stream processing services, not in request-driven features.

```
processTransactionally(inputBatch, ctx) → Result
├── producer.beginTransaction()
├── for each record
│   ├── transform(record) → OutputRecord[]
│   └── producer.send(outputTopic, key, output)
├── producer.sendOffsetsToTransaction(inputOffsets, consumerGroup)
├── producer.commitTransaction()
└── (error path)
    ├── producer.abortTransaction()
    ├── seekToCommitted(inputPartitions)
    └── incrementCounter("messaging.transactions.aborted")          [metric]

configureTransactionalConsumers() → void
└── setIsolationLevel(read_committed)
```

**Failure analysis**

- **Failures it handles**
  - Duplicate outputs after a processor crash.
- **Failures it causes when misused**
  - Assuming exactly-once for database writes or external calls made during processing.
  - Consumers reading uncommitted data because isolation was not set.
  - Long transactions delaying all downstream consumers.
- **Signals**
  - Transaction aborts, transaction duration, consumer lag on outputs.
- **How to test**
  - Kill the processor between sending output and committing; downstream must see each output once.

### 2.7 K7: Compacted topics for state

**Problem.** Some data is a current state, not a history: reference data, configuration, the latest value per entity. Keeping every historical message forever wastes space, and new consumers must read the whole history to learn the current state.

**Solution.** Use a compacted topic, where the log keeps at least the latest message per key. A consumer can build the full current state by reading the topic from the beginning. Deleting a key is done by producing a tombstone (a message with the key and no value).

- **Use when:** latest-value-per-key data that consumers load into local state (lookup tables, entity snapshots).
- **Do not use:** for event histories whose every message matters; as a database for ad hoc queries.
- **Lives in:** topic provisioning and the consumers that build local state from it.

```
publishState(key, value, ctx) → Result
└── producer.send(stateTopic, key, value)

publishTombstone(key, ctx) → Result
└── producer.send(stateTopic, key, null)

buildLocalState(stateTopic) → LocalTable
├── seekToBeginning(stateTopic)
├── for each record
│   ├── value present → table.put(key, value)
│   └── tombstone → table.remove(key)
├── markCaughtUp(table)                                             (readiness waits for this)
└── setGauge("messaging.state.entries", size, {topic})              [metric]
```

**Failure analysis**

- **Failures it handles**
  - New consumers needing current state without replaying all history.
  - Lookups that would otherwise call another service per message.
- **Failures it causes when misused**
  - Reading a compacted topic before it has caught up and serving incomplete data; readiness must wait.
  - Expecting every intermediate value to be kept.
- **Signals**
  - Time to catch up on start-up, table size, compaction lag.
- **How to test**
  - Start a new consumer; its table must equal the latest value per key, with deleted keys absent.

### 2.8 K8: Schema registry, compatibility, and envelope

**Problem.** Producers and consumers deploy independently. Without enforced schemas, a producer change breaks consumers in production. Without a standard envelope, every consumer parses trace, correlation, and type information differently.

**Solution.** Register every message schema in a schema registry with a compatibility rule (backward or full), checked in CI and at produce time. Wrap every message in one standard envelope carrying id, type, version, source, subject, entity version, time, correlation and causation ids, tenant, and trace context, as headers or envelope fields.

- **Use when:** every topic.
- **Do not use:** schemaless JSON on shared topics; breaking changes without a new major type or topic.
- **Lives in:** the schema file (`toEvent`, `fromEvent`), the producer, and CI.

```
registerSchema(subject, schema) → Result<SchemaId, IncompatibleSchema>
├── checkCompatibility(subject, schema, rule) → Result              [error]
└── storeVersion(subject, schema) → SchemaId

serialize(envelope, schema) → bytes
├── validateAgainst(schema, envelope.payload) → Result              [error]
└── encode(schemaId, payload) → bytes

deserialize(bytes) → Result<Envelope, ValidationError>
├── readSchemaId(bytes) → SchemaId
├── fetchSchema(schemaId) → Schema                                  (cached)
├── decode(bytes, schema) → payload
└── upcastToCurrent(type, version, payload)                         (Feature Files, schema)

buildEnvelope(event, ctx) → Envelope
└── eventId · type · version · source · subject · entityVersion
    · occurredAt · correlationId · causationId · tenant · traceparent
```

**Failure analysis**

- **Failures it handles**
  - Producer changes breaking consumers.
  - Inconsistent trace and correlation handling across consumers.
- **Failures it causes when misused**
  - The registry as a hard dependency on the produce path without caching.
  - Compatibility set to none.
- **Signals**
  - Rejected schema registrations, deserialization failures by type.
- **How to test**
  - Attempt to register an incompatible schema; CI must fail.

### 2.9 K9: Log-based outbox (change data capture)

**Problem.** A polling outbox relay (Design Patterns, Pattern 15) adds query load and latency as volume grows.

**Solution.** Read committed outbox rows from the database's write-ahead log with a change data capture connector, and publish them to the log in commit order. The service still writes to the outbox in the same transaction; only the relay mechanism changes. Rule 0 of the Feature Structure Contract applies: prefer an established connector over a hand-written one.

- **Use when:** high outbox volume, or when polling latency or load becomes a problem.
- **Do not use:** to publish raw table changes as public events; publish only the outbox table, whose rows are already shaped as contract events.
- **Lives in:** platform infrastructure (`src/infra/outbox`).

```
startCdcRelay(config) → Handle
├── connectToChangeStream(database, outboxTable, slot)
├── loop
│   ├── readChanges(batch) → Change[]
│   ├── filterInserts(changes) → OutboxRow[]
│   ├── toEnvelope(row) → Envelope
│   ├── producer.send(row.topic, row.key, envelope)                 (K2)
│   └── acknowledgePosition(lastCommittedLsn)
├── setGauge("outbox.cdc.lag_bytes", lag)                           [metric]
└── (error path)
    ├── reconnectFrom(lastAcknowledgedPosition)
    └── logWarn(ctx, "cdc relay reconnecting", fields)              [log]

pruneOutbox(olderThan) → count                                      (scheduled job)
```

**Failure analysis**

- **Failures it handles**
  - Polling load and latency at high outbox volume.
- **Failures it causes when misused**
  - An abandoned replication slot that prevents the database from removing old log segments and fills its disk.
  - Publishing internal table changes and turning private schemas into public contracts.
- **Signals**
  - Change-stream lag, replication slot size, relay restarts.
- **How to test**
  - Stop the relay for a period and restart it; every outbox row committed in between must be published once, in order.

### 2.10 K10: Replay and reprocessing

**Problem.** Bugs in consumers, new read models, and new consumers all need to process historical messages. Resetting a production consumer's offsets without care reapplies side effects or competes with live processing.

**Solution.** Replay with a separate consumer group into a separate destination (a new read model version, a scratch table), then switch readers over once it has caught up. When a live consumer must reprocess, rely on idempotency and reset offsets only for a bounded range, under an audited command. Keep an archive of the log in object storage for replays older than topic retention.

- **Use when:** rebuilding projections, backfilling a new consumer, recovering from a consumer bug.
- **Do not use:** offset resets on a consumer whose side effects are not idempotent.
- **Lives in:** a CLI command (H4) and the projection rebuild flow (Database guide, D6).

```
replayToNewConsumer(topic, fromTime, destination, ctx) → Result
├── createConsumerGroup("<name>.replay.<version>")
├── seekToTimestamp(topic, fromTime)
├── consumeInto(destination) until lag ≈ 0
├── verifyDestination(destination, checks) → Result                 [error]
└── switchReaders(destination)

resetOffsets(group, topic, range, reason, ctx) → Result             (CLI, audited)
├── ensureConfirmedForProduction(args, environment)                 [error]
├── ensureConsumerIdempotent(group) → Result                        [error]
├── stopGroup(group)
├── setOffsets(group, range.start)
├── recordAudit(operator, group, range, reason)
└── startGroup(group)

replayFromArchive(archiveRange, targetTopic, ctx) → count
├── readArchiveSegments(archiveRange)
└── republish(records, targetTopic)                                 (original keys and order)
```

**Failure analysis**

- **Failures it handles**
  - Consumer bugs that processed data incorrectly.
  - New consumers needing history.
- **Failures it causes when misused**
  - Reprocessing with non-idempotent side effects (duplicate emails, charges).
  - Replays competing with live traffic for broker and database capacity.
- **Configuration**
  - Throttle replay consumers; replay during low-traffic periods where possible.
- **Signals**
  - Replay progress, replay consumer lag, load on shared dependencies.
- **How to test**
  - Replay a day of events into a new read model; it must match the live read model.

---

## 3. Where each pattern belongs

- **Topic creation (infrastructure as code):** K1 for naming, partitioning, and retention; K7 for state topics; K8 schema registration in CI.
- **Outbox relay:** K2 producer settings; K9 when volume justifies change data capture.
- **Event handlers (H3):** K3 commit after processing, K4 rebalance handling, K5 retry routing where ordering allows, plus the idempotent consumer and dead-letter queue from the Design Patterns guide.
- **Stream processors (topic to topic):** K6 transactions.
- **Consumers that need lookup data:** K7 compacted topics loaded into local state.
- **Operations:** K10 replay and offset resets, always through audited CLI commands.

---

## 4. Failure map

- **Events for one entity processed out of order:** K1 (partition by entity), and avoid K5 where order matters.
- **A broker fails and acknowledged messages disappear:** K2 (acks all, minimum in-sync replicas).
- **Duplicate messages after producer retries:** K2 (idempotent producer).
- **A consumer crash loses or skips messages:** K3 (commit after processing).
- **Consumption stops during every deployment:** K4 (cooperative rebalancing, static membership).
- **One bad message blocks a partition:** K5 (retry topics), dead-letter queue.
- **Duplicate outputs from a stream processor:** K6 (transactions).
- **New consumers cannot learn current state quickly:** K7 (compacted topics).
- **A producer change breaks consumers:** K8 (schema registry and compatibility).
- **Polling relay cannot keep up:** K9 (change data capture).
- **A consumer bug corrupted downstream data:** K10 (replay into a new destination).
- **Messages expire before a stopped consumer returns:** K1 (retention sized for the worst outage), K10 (archive).

---

## 5. Related guides

1. **[Foundations](README-1-foundations.md)**: how to read the guide, the path of a request, the anatomy of a feature file, and the shared kernel.
2. **[Feature Files](README-2-feature-files.md)**: the complete file structure and function structure of middleware, handlers, schema, service, rules, ports, and adapters.
3. **[Design Patterns](README-3-design-patterns.md)**: the 21 system design patterns (resilience, protection, data access, exactly-once effects, coordination, lifecycle), where each belongs, and a failure map.
4. **[Database Patterns](README-4-database-patterns.md)**: 9 database design patterns: pooling, read and write splitting, pagination, migrations, partitioning, read models, tenant isolation, deletion, and recovery.
5. **This guide: [Messaging Patterns (Kafka)](README-5-messaging-patterns.md)**: 10 patterns for a partitioned durable log: topics and keys, producers, consumers, rebalancing, retry topics, transactions, compaction, schemas, change data capture, and replay.
6. **[Networking Patterns](README-6-networking-patterns.md)**: 10 networking patterns: discovery, load balancing, edge gateway, mutual TLS, connection reuse, context headers, egress, segmentation, DNS, and service mesh.
7. **[Infrastructure Patterns](README-7-infrastructure-patterns.md)**: 9 infrastructure patterns: infrastructure as code, autoscaling, resources, zone spreading, configuration and secrets, observability pipeline, sidecars, multi-region, and jobs.
8. **[Deployment Patterns](README-8-deployment-patterns.md)**: 9 deployment patterns: immutable artifacts, rolling, blue-green, canary, feature flags, shadow traffic, release ordering, automated rollback, and cells.
