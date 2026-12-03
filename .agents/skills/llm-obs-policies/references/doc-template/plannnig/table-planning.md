```
TABLE PLAN
Table: ________________  Owning service: ________  Date: ________
│
├── 1. PURPOSE
│   ├── Entity it stores: ____________________________________
│   ├── Read/write ratio: ______
│   └── Other services reading it directly? [ ] No  [ ] Yes(!): ____
│
├── 2. COLUMNS
│   ├── name | type | nullable | default | meaning
│   │   ├── ________________________________________________
│   │   └── ________________________________________________
│   ├── Primary key: [ ] bigint  [ ] UUIDv7  [ ] natural: ______
│   ├── [ ] created_at / updated_at (UTC)
│   ├── [ ] tenant_id (if multi-tenant)
│   ├── [ ] version column (optimistic locking)
│   └── Delete: [ ] Hard  [ ] Soft (deleted_at)
│
├── 3. CONSTRAINTS (invariants enforced by DB)
│   ├── Unique: ______________________________________________
│   ├── Foreign keys: ________________________________________
│   ├── Check constraints: ___________________________________
│   └── NOT NULL decisions reviewed: [ ]
│
├── 4. ACCESS PATTERNS (top queries)
│   ├── Q1: ____________________  freq: ____  target: ____ ms
│   ├── Q2: ____________________  freq: ____  target: ____ ms
│   └── Q3: ____________________  freq: ____  target: ____ ms
│
├── 5. INDEXES
│   ├── Index: ______________  serves: Q__  (column order why?)
│   ├── Index: ______________  serves: Q__
│   ├── [ ] Every index serves a listed query
│   └── Write cost of indexes acceptable: [ ]
│
├── 6. VOLUME & GROWTH
│   ├── Rows now / in 12 months: ______ / ______
│   ├── Avg row size: ______
│   └── Hot rows (frequently updated): _______________________
│
├── 7. PARTITIONING & RETENTION
│   ├── Partition key: [ ] None  [ ] Time  [ ] Other: ________
│   ├── Retention / archiving: _______________________________
│   └── Deletes done in batches: [ ]
│
├── 8. CONCURRENCY
│   ├── Concurrent updates to same row? ______________________
│   ├── Locking: [ ] Optimistic  [ ] SELECT FOR UPDATE  [ ] None
│   ├── Isolation level: ______
│   └── Upsert semantics: ____________________________________
│
├── 9. MIGRATION
│   ├── Pattern: [ ] Expand → migrate → contract
│   ├── [ ] No long table locks (online DDL)
│   ├── Backfill: batch size ______, throttled: [ ]
│   ├── [ ] Old + new code both work during rollout
│   └── Rollback plan: _______________________________________
│
├── 10. DATA SAFETY
│   ├── Personal/sensitive columns: __________________________
│   ├── Encryption / masking: ________________________________
│   ├── Access control: ______________________________________
│   └── [ ] Restore from backup actually tested
│
└── 11. TESTS
    ├── [ ] Constraint violations rejected
    ├── [ ] Concurrent writes to same row
    ├── [ ] Migration run on prod-sized copy
    └── [ ] EXPLAIN ANALYZE on realistic volume for Q1–Q3

```