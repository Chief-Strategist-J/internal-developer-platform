```
KAFKA PLAN
Topic/flow: ________________  Owner: ________  Date: ________
│
├── 1. PURPOSE
│   ├── What flows: ___________________________________________
│   ├── Type: [ ] Event  [ ] Command  [ ] Changelog/state
│   ├── Producers: ____________________________________________
│   └── Consumers: ____________________________________________
│
├── 2. TOPIC DESIGN
│   ├── Name (follows convention?): ___________________________
│   ├── Partitions: ______ (math: peak ÷ per-partition throughput,
│   │                       and ≥ max consumer parallelism)
│   ├── Replication factor / min.insync.replicas: ____ / ____
│   ├── Retention time / size: ______ / ______
│   └── Cleanup policy: [ ] delete  [ ] compact  [ ] both
│
├── 3. KEY & ORDERING
│   ├── Message key: __________________________________________
│   ├── Ordering needed: [ ] Per key  [ ] None  [ ] Global(!)
│   ├── Hot key risk: _________________________________________
│   └── [ ] Aware: adding partitions later remaps keys → breaks ordering
│
├── 4. SCHEMA
│   ├── Format: [ ] Avro  [ ] Protobuf  [ ] JSON
│   ├── Schema registry: [ ] Yes  [ ] No
│   ├── Compatibility: [ ] BACKWARD  [ ] FORWARD  [ ] FULL
│   ├── Headers: [ ] event_id  [ ] trace_id  [ ] event_time  [ ] version
│   └── Evolution plan for next change: _______________________
│
├── 5. PRODUCER
│   ├── [ ] acks=all   [ ] enable.idempotence=true
│   ├── delivery.timeout / retries: ___________________________
│   ├── linger.ms / batch.size / compression: _________________
│   ├── DB + Kafka consistency: [ ] Outbox  [ ] Transactions  [ ] N/A
│   └── Behavior when broker unavailable: _____________________
│
├── 6. CONSUMER
│   ├── Group id: _____________________________________________
│   ├── Semantics: [ ] At-least-once  [ ] Exactly-once
│   ├── [ ] Offset committed AFTER processing
│   ├── Idempotent processing via (dedupe key): _______________
│   ├── Processing time vs max.poll.interval.ms: ______ / ______
│   ├── Assignor: [ ] cooperative-sticky  [ ] other: _________
│   └── Concurrency per instance: ______
│
├── 7. ERROR HANDLING
│   ├── Poison message behavior: ______________________________
│   ├── Retry topics / backoff: _______________________________
│   ├── DLQ topic: ____________  [ ] Alert on DLQ growth
│   └── DLQ replay procedure: _________________________________
│
├── 8. KAFKA STREAMS (if used)
│   ├── State stores + changelog topics: ______________________
│   ├── Windows / grace period / late events: _________________
│   ├── processing.guarantee: [ ] exactly_once_v2  [ ] at_least_once
│   ├── Repartition topics created: ___________________________
│   ├── Standby replicas: ______
│   └── State restore time after rebalance: ______
│
├── 9. CAPACITY
│   ├── Msgs/sec avg / peak: ______ / ______
│   ├── Msg size avg / max: ______ / ______ (vs max.message.bytes)
│   ├── Storage = bytes/day × retention days × RF: ______
│   └── Acceptable consumer lag: ______
│
├── 10. OPERATIONS
│   ├── [ ] Consumer lag alerts
│   ├── [ ] Under-replicated partition alerts
│   ├── [ ] ACLs / quotas set
│   └── Offset reset / replay procedure: ______________________
│
└── 11. TESTS
    ├── [ ] Duplicate messages
    ├── [ ] Out-of-order messages
    ├── [ ] Rebalance mid-processing
    ├── [ ] Crash after processing, before commit
    ├── [ ] Broker down / leader change
    └── [ ] Old + new schema versions on same topic
```