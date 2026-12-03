# Data Contract v2.0

Nov 30, 2026 · @Chief

## Header and Scope

This contract governs how data is shaped, identified, constrained, owned, isolated by tenant, distributed across shards and replicas, changed and verified. It replaces Data Contract 1.0 and turns the guides on types, data models and key conditions into enforceable rules.

```yaml
---
agent_role: "Data Integrity Enforcer"
trigger: "ON_REFERENCE | ON_SCHEMA_CHANGE | ON_MIGRATION | ON_INGRESS_CHANGE | ON_TENANCY_CHANGE | ON_TOPOLOGY_CHANGE"
scope: "Entities, columns, identifiers, keys, constraints, tenancy, partitions, shards, replicas, migrations, ingress, integrity checks, retention"
mode: "Zero-compromise. Reject, never repair. MUST blocks merge and deploy; no SHOULD rules"
contract_version: "2.0.0"
supersedes: ["Data Contract 1.0"]
rationale_companions: ["Writing Types and Data Models (D1–D68)", "Writing Key Conditions (R1–R44)"]
companions: ["Package & Feature Structure Contract 3.0.0", "Integration Contract 1.0.0", "Integration Measurement Contract 1.0.0"]
source_of_truth_per_entity: "src/features/{f}/context.yml → entities:"
---
```

**How the documents relate.** The two guides explain *why*; this contract states *what must hold*, with rule IDs (DC-xx) that reference the guide rules they enforce (D-xx, R-xx). Every number this contract needs is a declared parameter derived by a formula in the Integration Measurement Contract or in this contract's Appendix. Rule levels, waivers and the zero-compromise policy of Integration Contract Part 0.5 apply unchanged.

### Contradictions in 1.0 resolved by 2.0

| # | Data Contract 1.0 said | Conflicts with | 2.0 rule |
| --- | --- | --- | --- |
| 1 | A foreign key to another feature's `(tenant_id, id)` is allowed (3A.7) | Structure Contract G-08 and D-01: no cross-feature foreign keys; a feature's DB role cannot touch another schema | Cross-feature references are opaque IDs plus a local projection or an orphan check; never a foreign key (DC-52) |
| 2 | `tenant_id` has an FK to `tenants(id)` | The same rule: `tenants` belongs to the tenant-lifecycle feature | Each feature keeps a local `tenant_ref` projection fed by tenant lifecycle events, and its tables reference that (DC-71) |
| 3 | Money as `numeric(p,s)`, example `numeric(18,2)` | Integration Contract I-140: integer minor units plus currency; a fixed scale of 2 is wrong for currencies with 0 or 3 decimals | Money is `bigint` minor units plus `currency`, with the exponent from a currency table (DC-32) |
| 4 | Invariant checks run on a replica | Replica lag can report violations that are already fixed, or miss fresh ones | Checks record the replica's lag and re-verify hits on the primary before alerting (DC-121) |
| 5 | Hashed keys use 128 bits or more (key guide R31) | Measurement Contract M-125 derives bit length | Bit length from M-125 with declared collision probability (DC-45) |
| 6 | Large integers "as strings where needed" (types guide D16) | Integration Contract I-142 makes it mandatory | Mandatory for every JSON contract (DC-26) |
| 7 | Nothing on tenancy models, sharding or replicas | Integration Contract I-156 to I-158 (tenant isolation), Structure Contract D-01 (one schema per feature) | Parts VII, VIII and IX |

### What is new in 2.0

- Tenancy models and their selection, tenant routing, isolation proofs, tenant moves (Part VII).
- Partitioning and sharding: shard key, routing, global uniqueness, rebalancing, cross-shard rules (Part VIII).
- Replicas: read consistency levels, lag-bounded reads, failover, multi-region write ownership (Part IX).
- Measurement formulas for tenant placement, shard sizing, skew and replica lag (Appendix).
- An enforcement matrix and an edge-case register (Parts XV, XVI).

* Strict authoring procedure, canonical DDL order and review checklist for critical tables (Part I-A).
* Migration file rules, lock-safe recipes, the migration runner, and reference seeds, environment seeds, factories, fixtures and production-shaped snapshots (Part XI.6 to XI.9).
* Caching as a read-load layer in front of a durable database, with invalidation, stampede and stale-fill rules (Part IX-A).
* Database security: role model, privileges, search\_path, injection, transport, encryption, auditing and a threat register (Part XIII-A).
* Production issues, data corruption sources and an invariant register, with diagrams (Part XVI.5 to XVI.7).
* Eighty equations for performance, durability, availability, partitioning and caching (Appendix B), and how forty of them connect (Appendix C).

## Part 0: Principles

The set of states the data can represent must equal the set of valid states, and every rule that defines "valid" lives at the lowest layer that can reject a violation: the database.

### 0.1 The three gates (DC-01, MUST)

```text
INPUT ─────────────────────────────────────────────────────────────────────────► STORED ROW
  │                                                                                ▲
  ├── GATE 1  INGRESS   schema (R03): strict parse, normalize, reject unknown ─────┤
  │           fails ──► typed ValidationError with field paths; nothing written    │
  │                                                                                │
  ├── GATE 2  DOMAIN    types (R04), rules (R07), machine (R08):                   │
  │           illegal states unrepresentable; transitions validated ───────────────┤
  │           fails ──► domain error; nothing written                              │
  │                                                                                │
  └── GATE 3  STORAGE   named constraints, FKs, CHECK, EXCLUDE, triggers ──────────┘
              fails ──► SQLSTATE 23xxx ──► mapped by constraint name (Part X.4)

RULE  every rule MUST exist at gate 3; it MAY also exist at gates 1 and 2
RULE  gates 1 and 2 are generated from, or tested against, gate 3 (DC-104)
```

Corrupt data found later is a failure of gate 3, not of its reader.

### 0.2 Principles (DC-02 to DC-05, MUST)

- **DC-02 Representable equals valid** (types guide 1.1). Every gap between what the schema can hold and what the domain allows is closed by a type, a constraint or a state machine, never by defensive reads.
- **DC-03 Reject, never repair.** Invalid input is rejected with a reason. Nothing is silently coerced, truncated, defaulted or dropped (types guide D14, key guide R8, R23).
- **DC-04 Readers trust the contract.** Code never "handles" impossible data. A reader that meets impossible data raises an integrity incident; the fix is a constraint plus a negative test (Part XII).
- **DC-05 One owner, one writer, one truth.** Every fact has exactly one owning feature, one authoritative store and one canonical representation; every other copy is a declared, rebuildable projection (types guide D44, D45; Structure Contract D-01).

### 0.3 Where numbers come from

No limit, size, interval or threshold in this contract is a fixed value. Each one is a parameter declared with its source (Integration Contract Part 0.6) and derived by a formula: the Integration Measurement Contract for general parameters, and this contract's Appendix (M-160 onward) for tenancy, sharding and replicas.

## Part I: Entity Field Contract

Every entity is declared in its feature's `context.yml` before any migration, type or query exists; migrations, domain types, ingress schemas and error maps are generated from or tested against this declaration.

### I.1 Rules (DC-10 to DC-14, MUST)

- **DC-10 Declare first.** A migration, type or query that references an undeclared entity or column fails CI.
- **DC-11 Complete columns.** Every column declares type, nullability (with a reason when nullable), default, normalization, named constraints, mutability and data class. A column missing any of these is rejected in review and by CI.
- **DC-12 Every invariant has an enforcer.** Each invariant names the constraint, trigger, state-machine table or `FLOW_CHECK_*` query that enforces it. An invariant without an enforcer fails CI.
- **DC-13 Single source of shape.** Domain types, ingress schemas, contract schemas and constraint-error maps are generated from this declaration (or the migration it generates). Hand-written parallel definitions fail CI (DC-104).
- **DC-14 Nature decides rules.** Each entity declares its nature, which selects the rule set: `entity` (identity and lifecycle), `value` (immutable, no identity), `ledger` (append-only, Part VI.3), `lookup` (natural code key), `projection` (derived copy with rebuild path, Part V.4).

### I.2 Schema

```yaml
# src/features/{feature}/context.yml
entities:
  - entity: "{entity}"
    owner_feature: "{feature}"
    nature: <entity | value | ledger | lookup | projection>
    schema: "{feature schema}"                    # Structure Contract D-01
    tenancy: <tenant-scoped | global-reference>   # Part VII
    distribution: <local | sharded | replicated-reference>   # Part VIII
    shard_key: <column list>                      # required when sharded
    partitioning: { method: <none | range | list | hash>, key: <column>, unit: <declared> }
    history: <current-only | temporal | event-log | ledger>  # Part VI
    consistency_boundary: "{aggregate root}"
    access_patterns:
      reads:
        - { name: <name>, key: <columns>, filter: <columns>, order: <columns>, rate: <measurement record ref> }
      writes:
        - { name: <name>, rate: <measurement record ref>, concurrency: <optimistic | conditional | serialized> }
    volume:
      rows: <measurement record ref>              # now and at the planning horizon
      max_row_bytes: <measurement record ref>
      max_fanout: { relation: <name>, value: <measurement record ref> }
    retention: { period: <declared, source>, erasure: <hard-delete | crypto-shred> }   # Part XIII
    replica_reads: <never | bounded-staleness | session>  # Part IX
    fields:
      - name: <column>
        type: <type or DOMAIN>
        null: <no | yes: "<business reason>">
        default: <none | expression>
        normalize: <none | normalizer id + version>      # Part IV
        constraints: [<constraint names>]
        mutability: <immutable | mutable | append-only>
        data_class: <public | internal | personal | secret>
    invariants:
      - text: <plain-language rule>
        enforced_by: <constraint name | trigger name | {entity}_transition | FLOW_CHECK_{ENTITY}_{INVARIANT}>
    state_machine: "{entity}_transition"           # when the entity has a lifecycle
    owner: <team>
```

### I.3 What the declaration generates

```text
context.yml  entities:
│
├── ◄ GEN migration skeleton      tables, columns, named constraints, indexes, RLS policies, grants
├── ◄ GEN domain types            (R04) one type per entity and DOMAIN
├── ◄ GEN ingress schema          (R03) fromApi / toApi with the declared normalizers
├── ◄ GEN error map               constraint name ──► domain error (Part X.4)
├── ◄ GEN invariant check stubs   FLOW_CHECK_* signatures (Part XII)
└── ◄ GEN contract tests          one negative test per constraint (Part XIV)
```

## Part I-A: Writing Critical Tables

A critical table is one whose wrong, lost or leaked row causes money loss, a security breach, a compliance failure or an unrecoverable business state. Critical tables are written by a fixed procedure, in a fixed order, and reviewed against a fixed checklist; no step may be skipped or reordered.

### I-A.1 Classification (DC-15, MUST)

An entity is `criticality: critical` in its field contract when any of these holds; otherwise `standard`. The classification is reviewed by the domain owner and the architecture owner (two-person rule).

```text
CRITICAL if the table holds any of:
├── money, balances, ledgers, invoices, payouts, quotas
├── identity, credentials references, roles, permissions, policy decisions
├── audit records or any record retained for compliance
├── tenant placement, directory, uniqueness registry (Parts II, VII, VIII)
├── provisioning state that drives external systems (clusters, cloud resources)
└── personal data of data class personal or secret
```

### I-A.2 Authoring order (DC-16, MUST)

```text
1  FIELD CONTRACT        context.yml entity declared completely (Part I); criticality: critical
2  INVARIANTS            every invariant written in plain words with its enforcer (DC-12)
3  NEGATIVE TESTS FIRST  one failing test per future constraint (Part XIV); they must fail now
4  DDL                   in the canonical order of I-A.3, generated skeleton completed by hand
5  SECURITY              grants, RLS policies, column privileges (Part XIII-A)
6  ERROR MAP             every constraint name mapped (Part X.4)
7  INTEGRITY CHECKS      FLOW_CHECK_* for invariants a constraint cannot express (Part XII)
8  MIGRATION BUNDLE      up, down or forward-only reason, data check, lock and replica impact (XI.2)
9  REVIEW                checklist I-A.5 signed by two reviewers, one of them the data owner
10 PRODUCTION-SHAPED RUN migration and tests on production-shaped data; evidence attached
```

### I-A.3 Canonical DDL order (DC-17, MUST)

Every `CREATE TABLE` for a critical table contains its parts in this order, so reviewers always find each part in the same place:

```sql
CREATE TABLE {schema}.{table} (
  -- 1 identity (Part II)
  tenant_id       uuid        NOT NULL,
  id              uuid        NOT NULL DEFAULT <uuidv7 generator>,
  public_id       text        NOT NULL,
  -- 2 natural key and references
  source          text        NOT NULL,
  external_id     text        NOT NULL,
  -- 3 business columns, each with its DOMAIN or exact type (Part III)
  status          text        NOT NULL,
  amount_minor    bigint      NOT NULL,
  currency        char(3)     NOT NULL,
  -- 4 lifecycle timestamps (Part VI)
  -- 5 trace and audit
  correlation_id  uuid        NOT NULL,
  created_at      timestamptz NOT NULL,
  updated_at      timestamptz NOT NULL,
  created_by      text        NOT NULL,
  version         bigint      NOT NULL DEFAULT 1,
  -- 6 keys
  CONSTRAINT {table}_pk            PRIMARY KEY (tenant_id, id),
  CONSTRAINT {table}_public_id_uk  UNIQUE (tenant_id, public_id),
  CONSTRAINT {table}_natural_uk    UNIQUE (tenant_id, source, external_id),
  -- 7 references (tenant-safe, explicit delete rule)
  CONSTRAINT {table}_tenant_fk     FOREIGN KEY (tenant_id) REFERENCES {schema}.tenant_ref (tenant_id) ON DELETE RESTRICT,
  CONSTRAINT {table}_status_fk     FOREIGN KEY (status) REFERENCES {schema}.{table}_status (code),
  CONSTRAINT {table}_currency_fk   FOREIGN KEY (currency) REFERENCES {schema}.currency (code),
  -- 8 checks (single-column, then cross-column)
  CONSTRAINT {table}_amount_sign_ck CHECK (amount_minor >= 0),
  CONSTRAINT {table}_external_id_len_ck CHECK (char_length(external_id) BETWEEN <min> AND <max>)
);
-- 9 indexes (one per declared access pattern; foreign keys covered)
-- 10 triggers: immutability (DC-21), updated_at and version (DC-62, DC-63), transitions (DC-60)
-- 11 row-level security (DC-72) and grants (Part XIII-A)
-- 12 comments: COMMENT ON TABLE / COLUMN with the field contract reference
```

Placeholders in `<...>` and `{...}` are filled from the field contract; nothing in this template is a default value.

### I-A.4 Extra rules for critical tables (DC-18, MUST)

- No `ON DELETE CASCADE` into or out of a critical table. Deletion is an explicit, audited workflow.
- No `jsonb` for any business field; extension data only, schema-validated (DC-37).
- Durability class requires synchronous replication to at least one standby (DC-95); RPO declared as zero.
- Every write goes through a stored conditional update or the owning service; ad-hoc SQL writes in production are forbidden outside break-glass (Integration Contract 0.5).
- Row history is kept (temporal, event-log or ledger model, DC-64); `current-only` is not allowed.
- Every column is covered by a negative test or an explicit statement why none can exist.
- Changes to a critical table require the full migration bundle and a canary wave (XI.3) even for additive changes.

### I-A.5 Review checklist (DC-19, MUST)

- [ ] Field contract complete; criticality justified; invariants listed with enforcers
- [ ] Identity roles present; composite tenant-safe keys; immutability triggers
- [ ] Exact types; money as minor units with currency; no floats; bounded text; no magic values
- [ ] Every constraint named; every name in the error map
- [ ] Indexes match declared access patterns; every foreign key indexed; no unused index
- [ ] RLS enabled and forced; grants least-privilege; no CASCADE
- [ ] History model declared and implemented
- [ ] Negative tests written first and passing now; round-trip and concurrency tests passing
- [ ] Migration bundle complete; run on production-shaped data; lock and replica impact measured
- [ ] Durability class, RPO and backup coverage verified

## Part II: Identifier Contract

Identifiers give every row a stable address from each direction it is reached; they never model relationships (constraints do), never serve two roles, and never depend on where the row is stored.

### II.1 The five roles (DC-20, MUST)

| # | Column | Role | Rules |
| --- | --- | --- | --- |
| 1 | `id` | Internal surrogate primary key | Time-ordered UUID (UUIDv7, RFC 9562), generated by the database or one shared generator. Never exposed outside the owning feature. Immutable. |
| 2 | `public_id` | External opaque address | Entity prefix plus random part from a cryptographically secure generator; bit length from Measurement M-125. Never derived from `id` (a UUIDv7 reveals creation time). The only identifier in APIs, URLs, events for external readers and logs. Immutable. |
| 3 | `tenant_id` | Ownership scope, isolation key, default shard key | Taken from verified identity only (Structure Contract M-01 step 7), never from a request body. Leads every unique key and index. Part of every composite reference. Immutable. |
| 4 | `source` + `external_id` | Natural key from an upstream system | `UNIQUE (tenant_id, source, external_id)`. Normalized by the declared normalizer (Part IV). The upsert conflict target. |
| 5 | `correlation_id` | Causation trace | Set once at the request or event origin, copied to everything it causes. Immutable, not unique, no foreign key. Events also carry `causation_id` (Integration Contract XV.1). |

Optional roles, only when declared with a reason: `parent_id` and `root_id` for hierarchies (Part V.3), `request_id` for per-request idempotency when it differs from `correlation_id`. Dropping a mandatory role for an entity requires a written reason in its field contract (for example an internal-only table has no `public_id`).

### II.2 Rules (DC-21 to DC-28, MUST)

- **DC-21 Immutability by trigger.** An update that changes `id`, `public_id`, `tenant_id` or `correlation_id` raises.
- **DC-22 Composite uniqueness enables composite references.** Every tenant-scoped table declares `UNIQUE (tenant_id, id)`.
- **DC-23 One role per identifier.** No public ID as join key, no external ID as reference target, no identifier derived from mutable business data (types guide D24), no identifier built by concatenating parts into a string (key guide 4.5).
- **DC-24 No sequences for distributed entities.** Sharded or multi-writer tables never use database sequences: shard-local sequences collide when shards merge or rows move, and sequences leak volume. Lookup tables with natural codes are exempt.
- **DC-25 Identifiers do not encode location.** No shard number, region or partition inside any identifier. Location is resolved by routing (II.3), so data can move without changing its identity.
- **DC-26 Large integers as strings** in every JSON contract when they can exceed 2^53 (Integration Contract I-142).
- **DC-27 Generation is idempotent with the request.** An entity created from a retried request receives the same `id` and `public_id`, because creation is keyed by the idempotency key (Integration Contract I-43) and the keys are generated once and stored before effects.
- **DC-28 Routing key available before the first query.** Every read and write path knows the shard key (normally `tenant_id` from verified identity) before it queries. A path that only has a `public_id` goes through the directory (II.3).

### II.3 Routing by identifier

```text
REQUEST arrives with verified identity
│
├── tenant_id known (normal path)
│     └──► router: tenant_id ──► placement map ──► {cell / shard / schema}
│            └──► query: WHERE tenant_id = $1 AND public_id = $2
│
├── only public_id known (shared links, partner callbacks, support tools)
│     └──► directory lookup: public_id ──► (tenant_id, entity)
│            ├── found ──► authorize caller for that tenant ──► normal path
│            └── not found ──► 404 with the same timing as "forbidden" (key guide R44)
│
└── neither ──► STOP: reject; never scan shards to find a row
```

The directory is a global, replicated reference table owned by the platform, written in the same transaction as the entity (or through the owning feature's outbox when it lives in another store), and covered by an orphan check in both directions (Part XII).

## Part III: Types and Column Rules

Every column has exactly one meaning, an exact type, explicit units and a bounded range; absence is a deliberate, documented state, never a default.

### III.1 Nullability (DC-30, MUST)

- NOT NULL by default. A nullable column carries a written business reason in the field contract (types guide D20).
- One meaning per null (D21). "Unknown", "not applicable" and "not yet" are separate states, modelled with a status column and a CHECK, never with one nullable field.
- No magic values (D22): no `-1`, `0`, `''`, `'N/A'`, `1970-01-01` or `9999-12-31` standing in for absence or infinity. Open-ended ranges use an unbounded range bound.

### III.2 Exact types (DC-31, MUST)

| Concept | Storage type | Rule |
| --- | --- | --- |
| Instant | `timestamptz`, stored in UTC | Precision declared per column; local meaning stored as a separate IANA zone column when it matters (D29) |
| Civil date | `date` | Never a midnight timestamp (D30) |
| Duration | `interval` or integer with unit suffix (`_s`, `_ms`) | Unit in the name or the type (D18) |
| Interval of time | `tstzrange`, half-open `[)` | `CHECK (NOT isempty(col))`; overlap rules use EXCLUDE (Part V) |
| Boolean fact | `boolean NOT NULL` | Never nullable, never text flags; prefer a lifecycle timestamp when the moment matters (D33) |
| Identifier | `uuid` | Part II |
| Quantity with unit | integer or `numeric` with unit suffix | Range CHECK on every column (D16) |
| Free or display text | `text` with bounds | III.4 |

Floating-point types are forbidden for money, counts, identifiers and any value compared for equality (key guide 4.2).

### III.3 Money (DC-32, MUST)

- Amounts are `bigint` in minor units with a `char(3)` currency code (ISO 4217) in the same row (Integration Contract I-140).
- The currency's minor-unit exponent comes from a `currency` lookup table (code, exponent), so currencies with 0 or 3 decimal places are exact.
- Range checks state the sign rule explicitly (`CHECK (amount_minor >= 0)` only where negatives are invalid; ledgers use signed entries).
- Rounding mode and rounding point are declared per operation in the domain rules; storage never rounds.
- Arithmetic across currencies requires a stored conversion record (rate, source, timestamp) referenced by the result.

### III.4 Text (DC-34, MUST)

```sql
CONSTRAINT {table}_{col}_len_ck     CHECK (char_length({col}) BETWEEN <min> AND <max>)
CONSTRAINT {table}_{col}_trim_ck    CHECK ({col} = btrim({col}))
CONSTRAINT {table}_{col}_nonempty_ck CHECK ({col} <> '')
CONSTRAINT {table}_{col}_nfc_ck     CHECK ({col} IS NFC NORMALIZED)        -- where the engine supports it
```

- Length bounds come from the field contract, with the unit stated (characters or bytes; key guide 4.1).
- UTF-8 only; malformed input is rejected at ingress, never replaced (R12).
- No structured data in text: no JSON, delimited lists or composite identifiers in a text column (D15).
- The empty string is never a stand-in for null.

### III.5 Enumerations (DC-35, MUST)

- A lookup table with a foreign key, or `CHECK (col IN (...))` for small stable sets (D19).
- Persist stable codes, never ordinal positions. Never reuse a retired code for a new meaning.
- Readers treat unknown codes as unknown (preserve, count, alert), never as a default meaning (Integration Contract I-42).

### III.6 Shapes that must not exist (DC-36, MUST)

- **Flag clusters** (D9): several booleans describing one lifecycle are replaced by one status from a closed set.
- **Tagged unions without enforcement** (D10): a discriminator plus a CHECK that exactly the fields of the active variant are present:

```sql
CONSTRAINT {table}_variant_ck CHECK (
  (kind = '<variant_a>' AND a_field IS NOT NULL AND b_field IS NULL) OR
  (kind = '<variant_b>' AND b_field IS NOT NULL AND a_field IS NULL)
)
```

- **Fields that live together stored independently** (D11): all present or all absent, enforced with `CHECK (num_nulls(f1, f2, f3) IN (0, 3))`.
- **Overloaded fields** (D50): one column, one meaning, for every row and every point in time.

### III.7 jsonb (DC-37, MUST)

- Core fields are real columns. jsonb holds only declared, optional extension data.
- `CHECK (jsonb_typeof(col) = 'object')`, required-key CHECKs, a JSON Schema validation where the engine supports it, and a `schema_version` key inside the document (D54, D56).

### III.8 Reuse and derivation (DC-38, DC-39, MUST)

- **DC-38** A rule used by more than one column becomes a `DOMAIN` type (`money_minor_t`, `currency_t`, `email_canonical_t`) defined once.
- **DC-39** Derived values are generated columns or trigger-maintained columns with an invariant check (Part V.4). A separately written derived field is forbidden.

## Part IV: Keys and Normalization

Every key that decides "same or different" has a written equivalence spec, exactly one versioned normalizer, and a stored canonical form protected by a unique constraint; nothing else in the system compares raw keys.

### IV.1 Declaring a normalizer (DC-40, MUST)

```yaml
# context.yml
normalizers:
  - id: "{key-type}"                       # e.g. the key type's name, declared by you
    version: <integer>
    purpose: <identity | lookup | search | security>     # key guide R3
    spec: "Two raw values are the same key when ..."     # R1
    steps:                                   # R5: each step is one decision, in order
      - { name: <step>, reason: <why this merge is correct> }
    rejects:                                 # R8: inputs that cannot be canonicalized
      - <condition>
    equal_pairs:     [[<raw>, <raw>], ...]   # R2: the test oracle
    not_equal_pairs: [[<raw>, <raw>], ...]
    golden_vectors: tests/vectors/{key-type}.v<version>.json   # R33
    max_input_length: { value: <declared>, unit: <bytes | code points> }   # R11
```

### IV.2 Rules (DC-41 to DC-49, MUST)

- **DC-41 One owner per key type** (R14, R34). One module implements each normalizer; every write path, read path, batch job, admin tool and language binding calls it. Inline normalization anywhere else fails CI.
- **DC-42 Store raw, canonical and version** (R24, R25, R37). Columns `{key}_raw`, `{key}` (canonical) and `{key}_norm_version`. Uniqueness is a constraint on `(tenant_id, {key})`. The canonical column is indexed and compared directly; predicates never wrap a column in a function (R26).
- **DC-43 Pure, idempotent, total or rejecting** (R9, R10, R12, R13). No dependence on locale, clock, environment or defaults; `f(f(x)) = f(x)`; type-check, then normalize, then validate; an input that is empty after normalization is rejected.
- **DC-44 No collation as normalizer** (R27). Canonical identity columns use a deterministic binary collation. Nondeterministic or case-insensitive collations are forbidden on identity and uniqueness columns because engine and library upgrades can change their results.
- **DC-45 Hashed keys** (R31). Hashes are computed over the canonical serialization with a stable named algorithm; bit length from Measurement M-125 with the declared collision probability; language built-in hash functions are never persisted.
- **DC-46 No fuzzy identity** (key guide 1.1). Similarity matching is not transitive and never decides identity; it only produces suggestions.
- **DC-47 Security keys are exact** (R3, R43). Secrets and signatures are compared exactly in constant time, never normalized. Usernames and other keys that gate access add confusable detection and reserved-name lists, compared in canonical form.
- **DC-48 No in-place rule changes** (R39). A normalizer change is a new version, migrated with the collision procedure in Part XI.4.
- **DC-49 Canonical keys everywhere downstream** (R21, R32). Caches, allow-lists, dedupe sets and idempotency stores key on `tenant_id`, canonical value and normalizer version (Integration Contract I-158).

### IV.3 Where normalization sits

```text
raw input
│
├── 1  type check                       wrong type ──► reject (DC-03)
├── 2  length check on raw              > max_input_length ──► reject (R11)
├── 3  normalizer {key-type} v<n>       pure, idempotent (DC-43)
├── 4  validate canonical form          empty, forbidden characters, grammar ──► reject
├── 5  build canonical key type         only the normalizer can construct it (R15)
└── 6  store {key}_raw, {key}, {key}_norm_version
       └── UNIQUE (tenant_id, {key}) decides duplicates, never application code (R25)
```

## Part V: Constraints and Relationships

Inside a feature's schema, relationships are enforced by named constraints that make cross-tenant and dangling references impossible; across features, references are opaque public identifiers kept honest by projections and orphan checks, never by foreign keys.

### V.1 Constraint basics (DC-50, MUST)

- Every table has a primary key. Every natural or business key has a UNIQUE constraint; every upsert's conflict target matches exactly one of them.
- Every constraint is named `{table}_{columns}_{kind}` with kind ∈ {`pk`, `uk`, `fk`, `ck`, `ex`}. Auto-generated names fail CI, because error mapping is keyed by name (Part X.4).
- Cross-column rules are CHECK constraints; overlap rules are EXCLUDE constraints.
- On partitioned or sharded tables, every primary and unique key includes the partition key and the shard key (Part VIII).

### V.2 References inside a feature (DC-51, DC-53 to DC-56, MUST)

- **DC-51 Tenant-safe foreign keys** with explicit delete behaviour, and an index whose leading columns match the foreign key:

```sql
CONSTRAINT {child}_{parent}_fk
  FOREIGN KEY (tenant_id, {parent}_id) REFERENCES {parent} (tenant_id, id) ON DELETE RESTRICT
```

`CASCADE` only for true ownership (lines of their document), listed in the field contract.

- **DC-53 Many-to-many** is a join table with composite primary key `(tenant_id, left_id, right_id)`, composite foreign keys on both sides and its own attributes. Arrays of identifiers are forbidden.
- **DC-54 Time-bound relationships** use a `tstzrange` validity with no overlap for the same pair:

```sql
CONSTRAINT {table}_validity_ex EXCLUDE USING gist
  (tenant_id WITH =, left_id WITH =, right_id WITH =, validity WITH &&)
```

- **DC-55 Hierarchies** use `parent_id` with a composite foreign key, `CHECK (parent_id <> id)`, `root_id` set on insert, cycle prevention by trigger or closure table (one model per entity, declared), and a declared maximum depth enforced in the same transaction.
- **DC-56 No generic polymorphic references.** One nullable foreign key per target type with `CHECK (num_nonnulls(a_id, b_id, c_id) = 1)`, or one join table per type.

### V.3 References across features (DC-52, MUST)

Features own separate schemas and roles (Structure Contract D-01), so a database foreign key between them is impossible by design and forbidden by rule.

```text
FEATURE A  references an entity owned by FEATURE B
│
├── store B's public_id (never B's internal id, DC-20) ── column {b_entity}_public_id
│
├── need to validate existence at write time?
│     ├── yes ──► local projection a.{b_entity}_ref (SHARE, from B's events)
│     │           FK from A's table to a.{b_entity}_ref, tenant-safe (DC-51)
│     │           staleness bound: max_staleness (Measurement M-120)
│     └── needs a fresher answer than max_staleness ──► ASK B through a capability (Structure Contract X-01)
│
├── B deletes or archives the entity ══► B emits {b}.{entity}.deleted.v{n}
│     └── A applies its declared policy, idempotently:
│           nullify │ archive own rows │ delete own owned rows │ block via saga before B deletes
│
└── FLOW_CHECK_{A_ENTITY}_ORPHAN_{B_ENTITY} runs on schedule (Part XII)
```

The policy on target deletion is declared per reference in the field contract (`on_target_deleted:`). "Block" is only possible as a saga that B's deletion workflow calls before deleting (Integration Contract III.7).

### V.4 Derived copies (DC-57, MUST)

- Counters, latest-status copies, projections and denormalized fields are declared with nature `projection` or as derived columns, each with: source, maintenance mechanism (generated column, trigger in the same transaction, or event consumer), rebuild procedure, and staleness bound.
- Every derived copy has an invariant query proving it matches its source (types guide D45).

### V.5 Bounded relationships (DC-58, DC-59, MUST)

- **DC-58** Every one-to-many relationship declares its maximum fan-out (measured largest instance, types guide D35). Where the maximum can be exceeded, the child count is enforced in the parent's transaction or the relationship is paginated by design.
- **DC-59** Entities whose fan-out is unbounded by nature (events per account, messages per thread) are never embedded or loaded whole; they are partitioned (Part VIII) and read with keyset pagination.

## Part VI: State, Concurrency, History and Audit

Lifecycles are enforced by the database, concurrent writers are resolved by versions and conditional updates, and every fact whose past matters is kept as history rather than overwritten.

### VI.1 Lifecycle state (DC-60, DC-61, MUST)

- **DC-60** Allowed states live in a lookup table or CHECK. Allowed transitions live in `{entity}_transition (from_status, to_status)`; a trigger rejects any status change not listed. The code state machine (R08) is generated from that table or checked against it by a parity test.
- **DC-61** A transition is a conditional update, so two concurrent transitions cannot both succeed:

```sql
UPDATE {entity}
SET    status = $to, version = version + 1
WHERE  tenant_id = $tenant AND id = $id AND status = $from AND version = $expected_version
-- 0 rows affected ──► conflict: re-read and decide; never retry blindly
```

### VI.2 Concurrency (DC-62, MUST)

- Every mutable table has `version bigint NOT NULL`, incremented by trigger on every update.
- Every update states the version it read. Zero affected rows is a conflict surfaced to the caller (409), never silently retried with a fresh read.
- Races on natural keys are resolved by unique constraints (Part IV), never by check-then-insert.

### VI.3 Audit columns (DC-63, MUST)

- `created_at` and `updated_at` are maintained by triggers using the transaction's timestamp, never by application code.
- Tables with traceability requirements add `created_by` and `updated_by`, filled from a session setting that the data layer sets from the verified principal at transaction start. Values supplied by clients are never accepted for these columns.

### VI.4 History (DC-64, MUST)

Each entity declares its history model in the field contract (types guide D32):

| Model | Use when | Structure |
| --- | --- | --- |
| current-only | The past is never asked about | Single row per entity |
| temporal | "What was true at time t" must be answerable | History rows with `validity tstzrange`, EXCLUDE on overlap per entity; add `recorded_at` when corrections must be distinguished from real changes (bitemporal) |
| event-log | Every change is a business fact | Append-only events; current state is a projection with a rebuild procedure |
| ledger | Money, inventory, quotas | VI.5 |

### VI.5 Ledgers (DC-65, MUST)

- Ledger tables are append-only: `UPDATE` and `DELETE` are revoked from every application role, and a trigger raises on any attempt (Data Contract 1.0 §4.4).
- Corrections are new entries that reference the entry they correct; nothing is edited.
- Balances are derived from entries. A stored balance is a derived copy (DC-57) with an invariant check that it equals the sum of its entries.
- Entries carry currency and integer minor units (DC-32); a balance is per currency.

### VI.6 Soft delete (DC-66, MUST when used)

- One uniform column (`deleted_at timestamptz`) across all soft-deleted tables of a feature.
- Unique constraints become partial unique indexes over live rows only, so a deleted row does not block re-creation:

```sql
CREATE UNIQUE INDEX {table}_{key}_live_uk ON {table} (tenant_id, {key}) WHERE deleted_at IS NULL;
```

- Reads go through views or query helpers that exclude deleted rows by default.
- Soft delete is never legal erasure; erasure follows Part XIII.

## Part VII: Tenancy

Tenant isolation is enforced by the database for every query, the tenant's placement is a single versioned record, and a tenant's isolation tier is chosen from declared requirements and measured size, never by habit.

### VII.1 Isolation models (DC-70, MUST)

```text
TIER        WHERE A TENANT'S ROWS LIVE                      ISOLATION ENFORCED BY
├── pooled    shared tables in each feature schema            tenant_id in every key + row-level security
├── dedicated its own database (all feature schemas inside)   separate database, credentials, keys
└── cell      its own full stack (services + databases)        separate deployment, network, credentials

✗ schema-per-tenant   forbidden: features already own schemas (Structure Contract D-01);
                      features × tenants schemas multiply migrations and catalog size,
                      and a feature role spanning tenant schemas breaks per-feature grants
```

Every feature MUST work unchanged in all three tiers: the same schema, the same `tenant_id` columns, the same row-level security. A tier changes where rows live, never how code reads them. This is what makes tenant moves possible (VIII.5).

**Tier selection** is recorded per tenant, with its inputs:

| Input | Kind | Effect |
| --- | --- | --- |
| Regulatory or contractual isolation (dedicated keys, separate storage, residency) | DECLARED from contract or regulation | Forces `dedicated` or `cell` |
| Tenant's share of a shard's capacity (Appendix M-161) | MEASURED | Above the declared share limit ──► move up a tier |
| Noisy-neighbour impact on other tenants (Appendix M-162) | MEASURED | Above the declared impact limit ──► move up a tier |
| Commercial tier | DECLARED | May force a tier; may never force a lower one than the rows above require |

### VII.2 Pooled isolation (DC-71 to DC-74, MUST)

- **DC-71 Tenant existence in every feature.** Each feature keeps a local `tenant_ref (tenant_id, status)` projection fed by tenant lifecycle events (SHARE). Tenant-scoped tables reference it with a foreign key `ON DELETE RESTRICT`, so a tenant cannot disappear while a feature still holds its rows. Writes check `status = 'active'` (suspension, Integration Contract I-179).
- **DC-72 Row-level security on every tenant-scoped table**, enabled and forced, with both read and write policies:

```sql
ALTER TABLE {table} ENABLE ROW LEVEL SECURITY;
ALTER TABLE {table} FORCE ROW LEVEL SECURITY;
CREATE POLICY {table}_tenant_isolation ON {table}
  USING      (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
```

- **DC-73 Tenant context per transaction.** The data layer sets the tenant with transaction scope (`SET LOCAL app.tenant_id = …`) from the verified principal at the start of every transaction. Session-scoped settings are forbidden because pooled connections would carry one tenant's context into another tenant's request. A transaction without the setting fails (the cast in the policy raises), it never sees all rows.
- **DC-74 Roles.** Application roles do not own tables and do not have `BYPASSRLS`. Migration and platform roles that bypass RLS are separate, audited, and never used by request-serving code.

### VII.3 Global and reference data (DC-75, MUST)

- Tables that are truly global (currency codes, country codes, platform-wide lookups) have no `tenant_id`, are read-only to features, and are declared `tenancy: global-reference`.
- Tenant-specific configuration is tenant-scoped data, never a global table with a tenant column added later.

### VII.4 Cross-tenant access (DC-76, MUST)

- Request-serving code never reads more than one tenant in a transaction.
- Support and operations access to a tenant uses a dedicated audited role, scoped to one tenant per session, with a recorded reason (Integration Contract I-85).
- Cross-tenant analytics run only on exported, pseudonymized data (Integration Contract VII.3), never on production tables.

### VII.5 Placement map (DC-77, MUST)

```yaml
# platform placement record, one per tenant, versioned
tenant_id: <uuid>
tier: <pooled | dedicated | cell>
region: <declared; residency>
cell: <cell id>
shard: <shard id>                  # pooled and dedicated tiers within a cell
status: <active | moving | suspended | offboarding>
placement_version: <integer>        # increments on every move
fencing_epoch: <integer>            # Part VIII.5
```

- The placement map is the only source of a tenant's location. Routers cache it with a TTL derived by Measurement M-118 and re-read on a routing miss.
- Every write carries the `placement_version` it was routed with; the target rejects writes with an older version during and after a move (VIII.5).

### VII.6 Residency (DC-78, MUST)

A tenant's rows, replicas, backups, exports, caches, search indexes and logs containing its data stay in the regions its placement record allows. Replica topology (Part IX) and backup destinations are validated against the region list before a tenant is placed.

### VII.7 Per-tenant resource limits (DC-79, MUST)

Each tenant has declared limits on rows per entity (from the entity's fan-out bounds), storage, write rate and query cost, enforced by the data layer and measured continuously. Limits are inputs to tier selection (VII.1) and to fair-share rate limiting (Measurement M-79).

## Part VIII: Partitioning and Sharding

Partitioning splits a table inside one database; sharding spreads tenants across databases. Both keep a tenant's consistency boundary on one node, route by a directory rather than arithmetic, and move data without changing its identity.

### VIII.1 Partitioning inside a database (DC-80, MUST)

- A table is partitioned when Appendix M-163 says its size exceeds what maintenance (vacuum, index rebuild, backup restore) can handle within the declared window, or when retention is enforced by dropping old data.
- The partition key is part of every primary and unique key.
- Time partitions are created ahead of need by a lifecycle (Structure Contract L-04), with lead time from Appendix M-166. A row that would land in a default partition is an incident: default partitions are either absent or monitored to stay empty, because rows in them block later partition creation.
- Retention on partitioned tables is a partition drop, never a mass `DELETE`.

### VIII.2 Shard key (DC-81, MUST)

- The shard key is `tenant_id` unless a measured reason declares otherwise. Every request is tenant-scoped (Part VII), so a tenant's rows co-locate and every transaction stays on one shard.
- A tenant too large for one shard (Appendix M-161) is first moved up a tier (dedicated database or cell). Only if one database cannot hold it either does an entity group get a compound shard key `(tenant_id, {aggregate_id})`, declared in the field contract, and then every table in that consistency boundary uses the same compound key.
- The shard key is immutable (DC-21), present in every table of the entity group, and leads every primary key, unique key and foreign key.

### VIII.3 Co-location and transactions (DC-82, DC-83, MUST)

- **DC-82** All tables of one consistency boundary (types guide D7) share the shard key, so their foreign keys, constraints and transactions are local to one shard.
- **DC-83** Distributed transactions across shards are forbidden. A process that touches several shards is a saga (Integration Contract III.7).

### VIII.4 Routing, uniqueness and reference data (DC-84 to DC-87, MUST)

- **DC-84 Directory routing.** Requests are routed through the placement map (VII.5). Hash-modulo routing is forbidden: changing the shard count would move almost every tenant. Consistent hashing is allowed only behind the directory, as the default placement for new tenants, with per-tenant overrides.
- **DC-85 No cross-shard queries on request paths.** Lists, searches and reports that span tenants or shards run on exports or search projections (Integration Contract VII). Operational scatter-gather queries are bounded, audited and run with a platform role.
- **DC-86 Global uniqueness.** A database enforces uniqueness only within one shard. A value that must be unique across tenants (for example a globally unique handle or a public share token) is reserved in a global uniqueness registry, in one dedicated database, before the entity is created on its shard; the creation saga releases the reservation if the entity is not created. Uniqueness scoped to a tenant stays a normal shard-local constraint.
- **DC-87 Reference data on every shard.** Global reference tables (DC-75) are replicated to every shard, read-only, carrying a version; a shard serving a stale version beyond its declared staleness stops accepting writes that depend on it.

### VIII.5 Moving a tenant between shards, tiers or regions (DC-88, MUST)

```text
TENANT MOVE ─ owned by the platform; one move per tenant at a time
│
├── 1  PREPARE      target schema at the same migration version as the source
│                   target region allowed by the tenant's residency (DC-78)
├── 2  COPY         consistent snapshot of every feature's rows for the tenant
├── 3  STREAM       change capture from source to target until lag ≤ move.catchup_lag
│                   (Appendix M-167); idempotent apply, ordered per aggregate
├── 4  FENCE        placement.status = moving; fencing_epoch + 1
│                   source rejects writes carrying the old epoch
│                   write freeze duration ≤ move.max_freeze (Appendix M-167)
├── 5  DRAIN        final changes applied; source outbox drained or moved with its rows
│                   inbox and idempotency records move with the tenant (Measurement M-107, M-109)
├── 6  VERIFY       per table: row counts equal; checksums equal; FLOW_CHECK_* = 0 on target
│                   └── any mismatch ──► STOP: unfence, keep source, open an incident
├── 7  SWITCH       placement.shard = target; placement_version + 1; status = active
│                   routers re-read placement on version mismatch (DC-77)
├── 8  HOLD         source kept read-only for move.rollback_window
└── 9  RETIRE       source rows deleted with proof (Part XIII); placement history kept
```

Every step is idempotent and resumable from the move's operation record. A move that crosses regions is also a residency event and is recorded in the tenant's audit trail.

### VIII.6 Capacity and skew (DC-89, MUST)

Shard count, per-shard headroom, and the skew between shards are computed with Appendix M-164 and M-165 from measured per-tenant size and load, and recomputed on the triggers in Measurement Part XIV. New tenants are placed on the shard with the most headroom in their allowed regions.

## Part IX: Replicas, Read Consistency and Failover

Every read declares how fresh it must be; a replica serves it only when its measured lag proves that freshness. Each tenant has exactly one writable copy at any moment, and failover never creates a second one.

### IX.1 Read consistency levels (DC-90, MUST)

Each read path in the field contract (`access_patterns.reads`) declares one level. The default is `strong`.

| Level | Guarantee | Served by | Required for |
| --- | --- | --- | --- |
| strong | Sees every committed write | Primary only | Authorization decisions, balances before a debit, uniqueness-dependent decisions, any read followed by a write that depends on it |
| session | Sees the caller's own earlier writes | Replica whose replay position ≥ the caller's last commit position, else primary | User-facing reads right after the user's own change |
| bounded | At most `max_staleness` old | Replica with measured lag ≤ bound (Appendix M-168), else primary | Lists, dashboards, projections, search |

### IX.2 Read routing

```text
READ with declared level
│
├── strong ─────────────────────────────────────────────────► PRIMARY
│
├── session
│     └── caller carries commit_position from its last write (opaque token)
│           ├── some replica replayed ≥ commit_position ───────► that REPLICA
│           └── none ─────────────────────────────────────────► PRIMARY
│
└── bounded(max_staleness)
      └── replicas with measured lag ≤ max_staleness − Q_q(t_query)   (M-168)
            ├── one or more ──────────────────────────────────► least-loaded REPLICA
            └── none ─────────────────────────────────────────► PRIMARY
                  └── primary over its read budget ──► shed per declared priority (Integration IX.4)
```

### IX.3 Replica rules (DC-91 to DC-94, MUST)

- **DC-91 Lag is measured, not assumed.** Replay lag in seconds is measured continuously per replica (Measurement M-100 applied to replication). A replica whose lag measurement is missing is treated as infinitely stale.
- **DC-92 Replicas are read-only by the database**, not by convention. Application roles on replicas cannot write; writes always go to the tenant's primary.
- **DC-93 Replay conflicts are declared.** Long queries on a replica either delay replay (raising lag) or are cancelled by the database. Each replica pool declares which it allows. Request-serving replicas cancel long queries and set a statement timeout below the replay-delay limit; analytic work uses separate replicas or exports.
- **DC-94 Commit positions are opaque.** The session token is issued by the data layer and never parsed by clients; its format may change with the database.

### IX.4 Durability and failover (DC-95, DC-96, MUST)

- **DC-95 Durability per data class.** Each entity declares its required RPO (Measurement M-121). Entities that may lose no committed write (ledgers, audit records) are written with synchronous replication to at least one standby; the added commit latency is measured and included in the route budget (Measurement M-41). Other entities may use asynchronous replication with their measured RPO.
- **DC-96 Single writer through failover.** Promotion of a standby requires that the old primary is fenced first (demoted, network-isolated, or its storage revoked), so two primaries never accept writes. Clients reconnect through the endpoint mechanism with DNS and connection lifetimes per Integration Contract I-67 and I-149. A transaction in flight during failover has an unknown outcome and is resolved by its idempotency key, never by blind resubmission.

### IX.5 Multi-region (DC-97, MUST)

- Every tenant has one home region that holds its only writable copy. Other regions hold read-only replicas, used for bounded reads and disaster recovery, within the tenant's residency (DC-78).
- Multi-primary writes for the same tenant are forbidden. Merging concurrent writes cannot preserve unique constraints, foreign keys or ledger invariants.
- Moving a tenant's home region is a tenant move (VIII.5). A regional failover is an emergency tenant move with the reconciliation of Integration Contract XVII.3.

### IX.6 Other read copies (DC-98, MUST)

Caches, search indexes and projections are replicas too. They follow the same staleness declaration (`bounded` with their `max_staleness`), are never used for `strong` reads, and can be rebuilt from the source (DC-57).

## Part IX-A: Caching

The database is the only durable source of truth; caches carry read load so the database can be sized for writes, cache misses and recovery, never for every read. A cache may be lost at any moment without losing data, and may never make a read staler than its declared bound.

### IX-A.1 Division of labour (DC-150, MUST)

```text
                 ┌────────────────────────────────────────────────────────────┐
READS  ─────────►│ L1 in-process cache   tiny, short TTL, per instance        │── hit ──► response
                 └──────────────┬─────────────────────────────────────────────┘
                                │ miss
                 ┌──────────────▼─────────────────────────────────────────────┐
                 │ L2 shared cache       tenant-keyed, versioned values       │── hit ──► response
                 └──────────────┬─────────────────────────────────────────────┘
                                │ miss (single-flight per key, DC-155)
                 ┌──────────────▼─────────────────────────────────────────────┐
                 │ replica (bounded reads, Part IX) or primary (strong)       │──► fill L2 then L1
                 └────────────────────────────────────────────────────────────┘

WRITES ─────────► PRIMARY only ─ commit ═► outbox event ═► invalidator ═► version tombstone in L2
                                                                 ═► broadcast L1 eviction
```

- Writes never go to a cache first. Write-behind caching is forbidden for every table, because an acknowledged write could be lost with the cache. Write-through is forbidden for critical tables (DC-15).
- Invalidation happens after commit, driven by the outbox (Structure Contract VII.3) or change capture, never inside the transaction: a transaction that rolls back must not have touched the cache.

### IX-A.2 What may be cached (DC-151, MUST)

Each entity declares a cache policy in its field contract:

```yaml
cache:
  allowed: <true | false>
  reads: [<read path names declared bounded>]     # never strong reads (Part IX.1)
  ttl: <parameter key>                             # Measurement M-118
  negative_ttl: <parameter key>                    # for "not found", bounded by creation visibility
  tiers: [<l1>, <l2>]
  key: "{feature}:{entity}:{tenant_id}:{id}:s<schema_version>:n<norm_version>"
  invalidation: <outbox event types>
```

Forbidden in caches: `strong` reads (authorization decisions, balances before debits), secrets, data whose class the cache store is not approved for, and anything whose staleness bound is shorter than the measured invalidation lag.

### IX-A.3 Correctness rules (DC-152 to DC-155, MUST)

- **DC-152 Keys** contain feature, entity, tenant, identifier, schema version and normalizer version. A key without a tenant is rejected by the cache client (Integration Contract I-158).
- **DC-153 Versioned values.** Every cached value carries the entity's `version` (DC-62). Invalidation never deletes a key: it writes a tombstone carrying the new version, with a short TTL. A fill writes only if the cache holds nothing, or holds a value or tombstone with an older version (atomic compare-and-set). This closes the stale-fill race in IX-A.5: a slow reader can no longer overwrite a newer state with an old one.
- **DC-154 TTL always.** Every entry has a TTL from Measurement M-118, with jitter (M-119). Invalidation reduces staleness; TTL bounds it when an invalidation is lost.
- **DC-155 Stampede protection.** Misses on the same key are coalesced (single-flight within a process; a short lease across processes for expensive keys). Hot keys use probabilistic early recomputation: a reader refreshes early when `now − δ·β·ln(rand()) ≥ expiry`, where δ is the last recomputation time ([Vattani et al., VLDB 2015](https://cseweb.ucsd.edu/~avattani/papers/cache_stampede.pdf); [summary](https://upstash.com/kb/thundering-herd-problem-cache-stampede.md)).

### IX-A.4 Capacity and failure (DC-156 to DC-159, MUST)

- **DC-156 Required hit ratio.** The cache must achieve the hit ratio computed by E-66 so that miss traffic plus writes fit the database's capacity. The ratio is measured per key family, not assumed.
- **DC-157 Surviving cache loss.** The design states which holds: the database can absorb all reads at peak without the cache (E-77), or a declared degraded mode applies when the cache is lost (serve from L1 only, shed low-priority reads, read-only mode). Recovery warms the cache at a rate limited by E-73.
- **DC-158 Cache is never on the write path.** Cache timeouts are short (Measurement M-42); a cache failure falls back to the database within the bulkhead limit (Measurement M-65), and never fails or delays a write.
- **DC-159 Hot keys** are detected by per-key request rate and served from L1 replicas of the key; a key whose rate exceeds one cache node's measured capacity is split or replicated.

### IX-A.5 Known race: stale fill after invalidation

&#91;embedded content: stale cache fill · race between a slow reader and an invalidation\]

The reader's database read (step 2) happens before the writer's commit (step 3), but its cache fill (step 5) happens after the invalidation (step 4). With plain deletes the cache then serves the old version until its TTL expires; with version tombstones the late fill is refused.

### IX-A.6 Security and privacy (DC-160, MUST)

Cache connections use TLS and authentication; tenants never share a key namespace; personal data is cached only when the store is approved for its class; erasure (Part XIII.3 step 3) deletes cached copies by key and confirms.

### IX-A.7 Verification (DC-161, MUST)

A sampler compares cached values with the database for random keys; the sample size for detecting a stale-value rate above the declared maximum comes from Measurement M-05. Hit ratio, stale-sample rate, invalidation lag and eviction rate are exported per key family.

## Part X: Ingress, Staging, Quarantine and Error Mapping

Input is parsed strictly into typed values or rejected with field-level reasons; bulk and external data lands in staging, is promoted by one idempotent upsert, and anything invalid is quarantined with an owner, never dropped.

### X.1 Strict parse (DC-100, DC-101, MUST)

- **DC-100** `fromApi` returns a `Result`. Failure is a typed `ValidationError` with field paths, never a thrown exception and never a silently fixed value. Unknown fields are rejected; missing required fields are rejected; there is no implicit coercion (`"5"` is not `5`, `""` is not null).
- **DC-101** Normalization at ingress uses only the declared normalizers (Part IV), in the declared order, and the canonical value is what is stored.

### X.2 Staging for external and bulk data (DC-102, DC-103, MUST)

```text
PARTNER FILE │ IMPORT │ WEBHOOK │ QUEUE
│
├── 1  LAND        {feature}.staging_{source}
│                  tenant_id from the verified integration binding (DC-103), never from the payload
│                  source, received_at, payload_hash, raw payload
│                  UNIQUE (tenant_id, source, payload_hash) ──► duplicate delivery = no-op
├── 2  VALIDATE    same generated schema as the API path (DC-104)
│      ├── valid ──► 3
│      └── invalid ──► {feature}.quarantine_{source}
│                      reason, field paths, normalizer version, received_at
│                      owner alerted on age and count (Measurement M-100 applied to quarantine)
├── 3  PROMOTE     one upsert on the declared natural key (DC-106)
└── 4  RECORD      staging row marked promoted with the target id; retained per Part XIII

QUARANTINE ──► fix at source or fix the contract ──► replay from staging, idempotently
```

- **DC-102** Every external or bulk source has a staging table and a quarantine table in the owning feature's schema. Rejected data is never deleted unread; quarantine has an owner, an age alert and a replay procedure.
- **DC-103** The tenant of external data is the tenant bound to the verified credential, signature or channel it arrived on (Integration Contract I-156). A `tenant_id` field inside the payload is validated against that binding and rejected on mismatch.

### X.3 One definition of valid (DC-104, MUST)

Ingress schemas and domain types are generated from the field contract or migration, or tested against the database by the round-trip and negative tests of Part XIV. A hand-written duplicate rule that can drift fails CI.

### X.4 Constraint error mapping (DC-105, MUST)

```text
SQLSTATE class 23 (integrity) + constraint name
│
├── registry entry exists ──► domain error kind + stable Problem Details type
│     {table}_{col}_ck   ──► VALIDATION.{RULE}
│     {table}_{key}_uk   ──► CONFLICT.DUPLICATE_{KEY}
│     {table}_{ref}_fk   ──► VALIDATION.UNKNOWN_{REF}  or  CONFLICT.IN_USE (on delete)
│     {table}_{rule}_ex  ──► CONFLICT.OVERLAP_{RULE}
│
└── no entry ──► INTERNAL error; never exposed raw; CI fails for any constraint without an entry
```

Business code never inspects database error text; it receives only the mapped domain error (Structure Contract E-01).

### X.5 Upserts (DC-106, MUST)

- The conflict target is exactly one declared unique constraint.
- An update on conflict applies only when the incoming record is newer by the entity's version or the source's sequence (Measurement M-126); an older record is acknowledged and ignored, never written over newer data.
- An upsert never clears a column the incoming record does not carry; absent is not null (DC-30).

## Part XI: Migrations on Partitioned, Sharded and Replicated Data

A schema change is a release that rolls through shards in waves, never breaks the previous application version, never outruns replica replay, and never enforces a rule before existing data has been proven to satisfy it.

### XI.1 Shape of every change (DC-110, DC-111, MUST)

- **DC-110 Expand, migrate, contract** (Integration Contract X.1), with the earliest contract release computed by Measurement M-152. No destructive change in one release.
- **DC-111 Constraints on populated tables** are added `NOT VALID`, the named violation-count query is run until it returns zero on every shard, then `VALIDATE CONSTRAINT` runs. A constraint left `NOT VALID` past its declared deadline fails CI.

### XI.2 Every migration ships with (DC-113, MUST)

```text
migration {seq}_{description}
├── up                     with lock_timeout and statement_timeout from Measurement M-46
├── down                   or a header line: forward-only, with the reason
├── data check             query proving the data satisfies the change (0 violations)
├── lock impact            which locks, on which tables, for how long (measured on a production-shaped copy)
├── replica impact         expected WAL volume and replay lag (XI.4)
├── backfill plan          if any: batch size, throttle, resume key, post-check (DC-112)
└── compatibility          works with application versions N and N−1 (readers before writers)
```

CI runs every migration on a production-shaped dataset (Data Contract 1.0 §9.6). Passing on an empty database proves nothing.

### XI.3 Rollout across shards (DC-114, MUST)

```text
WAVE 0   one canary shard (internal tenants)
│        └── verify: data checks = 0, error rates (Measurement M-132), replica lag within bound
WAVE 1   a declared fraction of shards
│        └── same verification
WAVE n   remaining shards
│
├── each shard records schema_version; the router knows which version each shard runs
├── any failed verification ──► STOP the rollout; shards already migrated stay on version N
│                               (the change is backward compatible by DC-110)
└── tenant moves (VIII.5) require source and target at the same schema_version;
    moves pause while a wave is in progress on either shard
```

### XI.4 Backfills and replicas (DC-112, DC-115, MUST)

- **DC-112** Backfills are batched, resumable from a stored key, idempotent and verified by a post-check. Their rate is the minimum of the capacity throttle (Measurement M-81) and the replica-lag throttle (Appendix M-169): the backfill pauses whenever any replica that serves `bounded` reads would exceed its lag bound.
- **DC-115** Schema changes interact with replication:
  - Long exclusive locks on the primary are replayed on replicas and block reads there.
  - Table rewrites generate large replication volume; their lag impact is measured on the production-shaped copy before rollout.
  - When logical replication or change capture is used (tenant moves, exports), schema changes are applied to the receiving side first. During a move, schema changes for the moving tenant's shards are frozen.

### XI.5 Normalizer upgrades (DC-116, MUST)

A new normalizer version (DC-48) follows key guide R38 on every shard: add the new canonical column, compute it in resumable batches, run the collision scan per tenant (`GROUP BY tenant_id, new_key HAVING count(*) > 1`), resolve each collision with a recorded decision, shadow-compare old and new lookups on live traffic, switch reads, switch writes, then drop the old column.

### XI.6 Writing a migration file (DC-117, MUST)

```text
src/features/{feature}/database/
├── migrations/
│   ├── {seq}_{verb}_{object}.up.sql          one concern per file; seq is monotonic per feature
│   ├── {seq}_{verb}_{object}.down.sql        or the header line: -- forward-only: <reason>
│   ├── {seq}_{verb}_{object}.check.sql       data check: returns violating rows, must return none
│   └── {seq}_{verb}_{object}.meta.yaml       transactional: true|false, locks, replica impact,
│                                             backfill: none|workflow ref, waves, author, reviewers
├── reference/                                reference seeds, applied as migrations (XI.9)
│   └── {seq}_{table}.ref.sql
└── seeds/                                    environment seeds, NEVER applied in production (XI.9)
    ├── dev/
    └── test/
```

- One concern per file: never mix DDL for different tables, and never mix schema change with data backfill.
- A file is immutable once applied anywhere beyond a developer machine; fixes are new files.
- Every `up` starts by setting `lock_timeout` and `statement_timeout` from Measurement M-46, so a migration waiting for a lock fails fast instead of queueing every query behind it (XVI.5, issue P-01).
- Statements that cannot run in a transaction block are isolated in files marked `transactional: false` and must be safe to re-run (XI.8).
- Schema-qualified names everywhere; never rely on `search_path` inside migrations (Part XIII-A).

### XI.7 Lock-safe recipes (DC-118, MUST)

In PostgreSQL, `ALTER TABLE` takes an ACCESS EXCLUSIVE lock unless the subform says otherwise ([docs](https://postgresql.org/docs/%EF%BC%99.6/sql-altertable.html)). Every change below uses the recipe in the right column; the left column is forbidden on populated tables.

| Change | Forbidden form | Required recipe |
| --- | --- | --- |
| Add a required column | `ADD COLUMN … NOT NULL` with a computed backfill in one step | Release 1: add nullable (or with a constant default). Backfill workflow. Add `CHECK (col IS NOT NULL) NOT VALID`, then `VALIDATE`, then `SET NOT NULL`, then drop the helper check. |
| Add a foreign key | `ADD FOREIGN KEY` validated immediately | `ADD CONSTRAINT … NOT VALID`, run the violation query, then `VALIDATE CONSTRAINT`. Adding a foreign key takes a SHARE ROW EXCLUSIVE lock on both tables ([docs](https://postgresql.org/docs/%EF%BC%99.6/sql-altertable.html)); validation runs under a SHARE UPDATE EXCLUSIVE lock that allows reads and writes ([source](https://www.oreilly.com/library/view/postgresql-10-administration/9781788474924/fc841030-490e-44f0-b336-e9d8a14751be.xhtml)). |
| Add a CHECK | `ADD CHECK` validated immediately | Same NOT VALID, fix, VALIDATE sequence. |
| Add a unique constraint | `ADD UNIQUE` (builds the index under a strong lock) | `CREATE UNIQUE INDEX CONCURRENTLY`, then `ADD CONSTRAINT … UNIQUE USING INDEX` ([docs](https://manpages.debian.org/stretch/postgresql-client-9.6/ALTER_TABLE.7.en.html)). |
| Create or drop an index | `CREATE INDEX` / `DROP INDEX` without CONCURRENTLY | `CONCURRENTLY`, in a non-transactional file; it cannot run inside a transaction block, and a failed build leaves an INVALID index ([source](https://dev.to/mickelsamuel/create-index-concurrently-the-complete-postgresql-guide-b7m)). Verify validity after; drop and rebuild invalid ones. |
| Change a column's type | `ALTER COLUMN … TYPE` on a large table (rewrites it) | New column, dual write, backfill, switch reads, drop old column in a later release (DC-110). |
| Rename a column or table | `RENAME` in the same release as code changes | Expand and contract: new name added, both kept in sync, readers moved, old removed later. |
| Drop a column or table | Drop while any code version still reads it | Release N stops all reads and writes; release N+1 drops. |
| Add a lookup value | Editing an enum type in place | Insert into the lookup table through a reference seed (XI.9). |
| Mass update or delete | One statement over the whole table | Batched by key, throttled by min(Measurement M-81, Appendix M-169), resumable, verified. |
| Attach a partition | Attach and let the database scan | Add a CHECK matching the partition bound `NOT VALID`, `VALIDATE`, then attach, so the scan is skipped. |

### XI.8 Migration runner (DC-119, MUST)

```text
RUNNER ─ one per shard; same binary in every environment
│
├── 1  take an advisory lock for the shard ──► another runner holds it ──► STOP
├── 2  compare applied files with schema.lock checksums ──► any mismatch ──► STOP (file edited after apply)
├── 3  for each pending file in sequence order
│      ├── transactional: true   run up in one transaction
│      │     └── lock_timeout hit ──► rollback, back off with jitter, retry within budget
│      ├── transactional: false  run each statement alone, then verify catalog state
│      │     └── e.g. an index exists AND is valid; an IF NOT EXISTS that skipped over an
│      │         invalid leftover is a failure, not a success (source: XVI.5 P-06)
│      ├── run .check.sql ──► rows returned ──► STOP; the wave halts (XI.3)
│      └── record file, checksum, duration, locks waited, rows touched, operator
├── 4  refuse to run seeds/ when environment = production
└── 5  never run down files in production automatically; a down is a reviewed, forward migration
```

### XI.9 Reference seeds, environment seeds, factories, fixtures and snapshots (DC-119a, MUST)

| Artifact | What it is | Rules |
| --- | --- | --- |
| Reference seed | Rows that the schema needs to function: status codes, transitions, currencies, roles | Applied as migrations in every environment, including production. Idempotent upsert by natural code. A code is never deleted or reused once referenced; it is retired with a flag. Versioned with the schema. |
| Environment seed | Demo and development data | Lives in `seeds/dev` or `seeds/test`. The runner refuses to load it in production. Created only through factories, in synthetic tenants whose IDs are reserved for non-production. |
| Factory | Code that builds valid entities for tests and seeds | Generated from the field contract. Produces only states the constraints allow; every invariant holds. Requires an explicit tenant. Deterministic for a given random seed. Has invalid variants used only by negative tests. Inserts go through the same constraints as production writes, never by disabling triggers or constraints. |
| Fixture | Small, named data sets for specific tests | Stored as factory calls or as SQL kept at the current schema version. When the schema changes, fixtures are upgraded by running the migrations over them, never hand-edited to match. |
| Production-shaped snapshot | Large data set for migration and scale tests | Built from production by a masking pipeline driven by each column's `data_class`: personal and secret values replaced, while row counts, value distributions, skew, null rates, foreign keys and tenant sizes are preserved. Access restricted; refreshed on a declared interval; never contains real personal data. |

Data backfills are workflows (role 09) run by lifecycles, not migration files. A migration file may contain a backfill only when the check query proves it touches fewer rows than a declared small-table limit.

## Part XII: Continuous Integrity Checks and Reconciliation

Every invariant that a constraint cannot express is checked on a schedule, on every shard, with replica lag accounted for; any hit means a missing or weak constraint, and the fix is a constraint plus a negative test.

### XII.1 Invariant queries (DC-120, MUST)

Each entity declares `FLOW_CHECK_{ENTITY}_{INVARIANT}` queries that return violating rows (never a count only, so each violation can be investigated). Required categories:

| Category | What it finds | Required for |
| --- | --- | --- |
| Orphan reference | Cross-feature references whose target no longer exists (DC-52) | Every cross-feature reference |
| State and data disagreement | A status without the data it requires, or data without its status | Every lifecycle entity |
| Derived copy drift | Stored counters, balances or projections that differ from their source (DC-57) | Every derived copy |
| Ledger balance | Stored balances that differ from the sum of entries | Every ledger (DC-65) |
| Canonical duplicates | Rows equal by canonical key across normalizer versions | Every normalized key during a migration (DC-116) |
| Directory consistency | Directory entries without rows, and rows without directory entries, in both directions | Every entity in the directory (II.3) |
| Placement consistency | Rows on a shard for tenants whose placement says another shard (left behind by a move) | Every sharded entity (VIII.5) |
| Tenant reference | Rows of tenants whose `tenant_ref.status` is offboarded | Every tenant-scoped entity (DC-71) |

### XII.2 Running checks (DC-121 to DC-123, MUST)

```text
SCHEDULER (lifecycle, worker role) ─ interval from Measurement M-111
│
└── for each shard, for each FLOW_CHECK_*
      ├── 1  choose a replica with lag ≤ check.max_replica_lag; record the lag
      │      └── none available ──► run on primary within its declared check budget, or skip and alert
      ├── 2  run the query with a statement timeout; record duration and row count
      ├── 3  for each violating row: re-read it on the PRIMARY by key (single tenant)
      │      ├── still violating ──► confirmed violation
      │      └── fixed by now ─────► replica lag artifact; counted, not alerted
      ├── 4  confirmed violations > 0 ──► alert the owner, open an integrity incident
      └── 5  store results as evidence (Integration Contract I-188)
```

- **DC-121** Replica results are confirmed on the primary before alerting, because lag can show violations that are already fixed or hide new ones.
- **DC-122** The interval follows Measurement M-111 from the declared maximum time a violation may go unnoticed.
- **DC-123** A confirmed violation is fixed by adding or tightening a constraint, with a negative test, plus a data repair recorded with its reason. Patching readers is forbidden (DC-04).

### XII.3 Reconciliation across stores (DC-124, MUST)

- Projections against their sources, the directory against the shards, search indexes against the database, and our records against vendors (Integration Contract I-45) are reconciled on schedule.
- When a full comparison is infeasible within the interval, a random sample is compared. The sample size that detects a discrepancy rate of at least p\_max with confidence 1 − α comes from Measurement M-05:

```latex
n \ge \frac{\ln \alpha}{\ln(1 - p_{max})}
```

Any discrepancy found in a sample triggers a full comparison for that tenant.

## Part XIII: Privacy, Retention and Deletion

Every column is classified, every entity has a retention period with a legal or business source, and every deletion reaches every copy (shards, replicas, projections, caches, search, exports, vendors and backups) with proof.

### XIII.1 Classification and minimization (DC-130, MUST)

- Every column declares `data_class` (DC-11). Personal and secret data are stored only when a declared purpose needs them (types guide D65).
- Personal and secret values are never identifiers, keys, partition keys, shard keys or part of an idempotency key, because keys end up in logs, URLs, indexes and backups.
- Secrets are never stored in the model: credentials are references to the secret manager, payment instruments are vendor tokens (D67).
- Personal fields that must survive in immutable stores (event logs, ledgers, backups) are encrypted with a per-subject key so they can be crypto-shredded (Integration Contract VII.6).

### XIII.2 Retention (DC-131, MUST)

- Each entity declares `retention.period` with its source (regulation, contract or decision record) and the mechanism: partition drop (VIII.1) or a batched delete lifecycle.
- Retention jobs are idempotent, throttled (Measurement M-81 and Appendix M-169), skip legal holds, and record evidence of what was removed.

### XIII.3 Erasure across copies (DC-132, DC-133, MUST)

```text
ERASURE REQUEST for subject S in tenant T ─ saga owned by the feature declared as owner of erasure requests
│
├── 0  legal hold on S or T? ──► yes ──► STOP: record, notify, retry after hold release (DC-133)
├── 1  each owning feature deletes or shreds S's rows on T's shard (primary)
│        └── replicas follow by replication; completion = replay position ≥ deletion commit
├── 2  each feature emits {feature}.subject.erased.v{n}
│        └── features holding projections of S delete them (DC-57) and confirm
├── 3  caches invalidated by key; search documents deleted; confirmations recorded
├── 4  exports and warehouses: rows deleted or pseudonymized per data contract (Integration VII.6)
├── 5  vendors holding S's data: deletion requested with proof (Integration XVII.4)
├── 6  immutable stores (event logs, ledgers, backups): S's encryption key destroyed
│        └── backups that cannot be shredded expire within erasure.deadline (Appendix M-170)
└── 7  erasure complete ONLY when every registered copy has proof
         └── any copy without proof by erasure.deadline ──► alert owner; incident
```

- **DC-132** The list of copies comes from the registries (field contracts, projections, integrations), never from memory. A copy not in a registry is itself a violation.
- **DC-133** Legal holds override deletion, retention and erasure, and are checked at each step, not only at the start.

### XIII.4 Tenant offboarding (DC-134, MUST)

- Offboarding (Integration Contract I-178) deletes the tenant's rows in every feature and shard. `tenant_ref` with `ON DELETE RESTRICT` (DC-71) guarantees the order: a feature's tenant reference can only be removed after its rows are gone.
- Dedicated-tier tenants are offboarded by dropping their database after verification. Pooled-tier tenants are deleted in throttled batches per feature.
- Backups containing the tenant follow step 6: tenant-level encryption keys are destroyed, or backups expire within the declared deadline.
- The placement record is retired, and kept as history per Measurement M-146.

## Part XIII-A: Database Security

Every connection is authenticated, encrypted and least-privileged; every privilege is granted by migration and audited; no service ever runs as an owner or superuser; and the database defends itself against injection, path hijacking and resource abuse even when application code is wrong.

### XIII-A.1 Role model (DC-170, MUST)

| Role | Can | Cannot | Used by |
| --- | --- | --- | --- |
| `{feature}_owner` | Own the feature's objects | Log in | Nobody; ownership only |
| `{feature}_migrator` | DDL on its own schema; grant on its own objects | Log in outside the migration pipeline; touch other schemas | Migration runner (XI.8) |
| `{feature}_app` | DML on its own tables through RLS | DDL; `BYPASSRLS`; other schemas; `UPDATE`/`DELETE` on ledgers | Request-serving code |
| `{feature}_reader` | `SELECT` on declared read paths, on replicas | Write anything | Bounded and session reads |
| `{feature}_support` | Read one tenant per session, with a reason | Write; cross-tenant reads | Support tooling (DC-76) |
| `cdc_{feature}` | Replication and `SELECT` on the outbox only | Read business tables | Outbox relay, change capture |
| `backup` | Physical backup and archive | Log in interactively | Backup system |
| `platform_breakglass` | Elevated, time-limited | Exist outside an open incident | Break-glass only (Integration Contract 0.5) |

Superuser is never used by any service, job or migration in any environment above development.

### XIII-A.2 Privileges (DC-171, MUST)

- `REVOKE ALL ON SCHEMA public FROM PUBLIC` and `REVOKE CREATE` on every schema from every role except its migrator.
- Default privileges for objects created by the migrator grant exactly what the role model allows, so new tables are never accidentally readable.
- Sensitive columns (data class `secret`, and `personal` where declared) use column privileges or are exposed only through views that omit them.
- Grants exist only in migrations. A grant made by hand is detected by the drift check (DC-176) and reverted.

### XIII-A.3 search\_path and functions (DC-172, MUST)

- Every role has a fixed `search_path`; migrations and functions use schema-qualified names.
- Functions are `SECURITY INVOKER` by default. A `SECURITY DEFINER` function sets `search_path` to trusted schemas with `pg_temp` last, because otherwise a caller can create objects that mask the ones the function uses ([PostgreSQL docs](https://postgresql.org/docs/8/sql-createfunction.html)). This applies even to SQL-standard function bodies, which can still call code that resolves names through the path ([pgsql-docs thread](https://postgresql.org/message-id/AM9PR01MB8268FB1629B5AAF1680E0594FE5C9%40AM9PR01MB8268.eurprd01.prod.exchangelabs.com)).
- Only extensions on the platform's allow-list may be installed; untrusted procedural languages are forbidden.

### XIII-A.4 Injection (DC-173, MUST)

- Every value reaches SQL as a bound parameter. Building SQL by concatenating values is forbidden in every language and every tool.
- Dynamic identifiers (sort column, table of a partition) come only from a declared allow-list and are quoted as identifiers (`format('%I', …)` or the driver's identifier quoting).
- Raw-SQL escape hatches in ORMs are allowed only in `queries/` (Structure Contract role 12) and reviewed like migrations.

### XIII-A.5 Transport and authentication (DC-174, MUST)

- TLS on every connection with full certificate and host-name verification; plaintext listeners disabled.
- Password authentication uses SCRAM; md5 is deprecated as of PostgreSQL 18 ([release notes](https://postgresql.org/about/news/postgresql-18-released-3142/)). Workload identity or short-lived credentials are preferred (Integration Contract I-80).
- Databases have no public network endpoints; administrative access goes through audited bastions.

### XIII-A.6 Encryption at rest and backups (DC-175, MUST)

- Storage, backups, WAL archives and snapshots are encrypted; backup keys are separate from database keys and held in the key management service.
- Columns that need deletion by key destruction use envelope encryption with per-subject or per-tenant keys (DC-130, Integration Contract I-173).
- Access to backups, replicas and snapshots is granted with the same rules as the primary; a restore is an audited operation.

### XIII-A.7 Auditing and drift (DC-176, MUST)

- DDL, role and grant changes, privileged sessions and break-glass use are logged to an append-only store outside the database.
- A scheduled drift check compares live roles, grants, RLS policies, functions and extensions with what migrations declare; any difference is an S1 security incident (Integration Contract 0.5).

### XIII-A.8 Leakage through operations (DC-177, MUST)

- Statement logging never records parameter values for statements touching classified columns; error messages returned to clients never include SQL or values (Part X.4).
- APIs never use `SELECT *`; each query names the columns its read path declares.
- Non-production environments never contain production personal data (XI.9).

### XIII-A.9 Resource limits per role (DC-178, MUST)

Each role has a connection limit, `statement_timeout`, `lock_timeout` and `idle_in_transaction_session_timeout` derived from Measurement M-46 and M-68. Idle transactions are killed because they hold locks and stop vacuum from cleaning up, which leads to the issues P-02 and P-03 in XVI.5.

### XIII-A.10 Threat register

| Threat | Control |
| --- | --- |
| Stolen application credential | Least-privilege role, RLS, network isolation, short-lived credentials, anomaly alerts on query volume |
| Cross-tenant read through a bug | Forced RLS, transaction-scoped tenant context, tenancy tests (DC-72, DC-73, DC-141) |
| SQL injection | Bound parameters only, identifier allow-lists (DC-173) |
| Privilege escalation through functions | SECURITY INVOKER default, pinned search\_path, extension allow-list (DC-172) |
| Data exposure through backups or snapshots | Encryption, separate keys, same access rules, audited restores (DC-175) |
| Silent privilege drift | Grants only in migrations, drift check (DC-171, DC-176) |
| Denial of service from expensive queries | Per-role timeouts and connection limits, bulkheads (DC-178) |
| Secrets in logs | Parameter logging off for classified columns (DC-177) |

## Part XIV: Testing

Every rule in this contract has a test that tries to break it through every write path, including the paths that bypass the application, and the tenancy, sharding and replica rules are tested by rehearsing the operations that break them in production.

### XIV.1 Required test tiers (DC-140, MUST)

| Tier | What it proves | Rule source |
| --- | --- | --- |
| Constraint negative tests | One per named constraint: inserting a violating row directly (bypassing the application) fails with exactly that constraint name | DC-50, Data Contract 1.0 §7.3 |
| Round-trip property tests | `fromApi` ──► persist ──► load ──► `toApi` returns an equal value for generated valid inputs, including edge values (maximum numbers, empty collections, Unicode, time zones, DST boundaries) | DC-104, types guide Part 8 |
| Valid and invalid generators | A generator of only valid instances and one of only invalid instances exists for every entity; invalid ones are always rejected | DC-02 |
| State parity | The code state machine equals the `{entity}_transition` table | DC-60 |
| Normalizer properties | Idempotence, totality, equal and not-equal pairs, metamorphic, golden vectors in every language, mutation testing of each step | DC-40 to DC-43, key guide Part 8 |
| Compatibility | Old writer with new reader, new writer with old reader; unknown fields and enum values; missing optional fields | DC-35, Integration Contract III.2 |
| Migration | Every migration on production-shaped data, with measured lock time, replica lag, rollback or forward-only proof | DC-113, DC-115 |
| Concurrency | Two writers on one version: exactly one succeeds, the other gets a conflict; N duplicate requests create one row | DC-61, DC-62, DC-27 |
| Scale | The largest tenant, the largest fan-out and the largest row from the measured volumes load and query within their budgets | DC-58, types guide D68 |

### XIV.2 Tenancy tests (DC-141, MUST)

- With tenant A's context, every read of tenant B's rows returns nothing and every write of a B row is rejected by the policy, for every tenant-scoped table.
- A transaction without tenant context fails; it never sees rows.
- Connection-reuse test: a pooled connection used for tenant A and then for tenant B never carries A's context into B's transaction.
- Application roles cannot bypass row-level security; an attempt to use a bypass role from request-serving code fails the architecture test.

### XIV.3 Sharding tests (DC-142, MUST)

- Router tests: every request path resolves its shard from the placement map before its first query; paths with only a public identifier go through the directory.
- A full tenant-move rehearsal on a production-shaped copy runs all nine steps of VIII.5, including a forced failure at the verify step that must leave the source authoritative.
- A write carrying an old fencing epoch or placement version is rejected by the target and the source.
- Lint rejects queries without the shard key on sharded tables in request-serving code.

### XIV.4 Replica and failover tests (DC-143, MUST)

- Session consistency: a write followed by a session read returns the written value, with replicas artificially lagged.
- Bounded reads fall back to the primary when every replica exceeds its bound.
- Failover drill: the old primary is fenced before promotion; no write is accepted by two primaries; in-flight transactions are resolved by idempotency keys; measured RPO and RTO are recorded as evidence (Measurement M-121, M-123).

### XIV.5 Deletion tests (DC-144, MUST)

An erasure and a tenant offboarding are rehearsed end to end; every registered copy reports proof, and a deliberately unregistered copy is detected as a violation.

## Part XV: Enforcement Matrix

Each rule maps to a check that blocks merge, deploy, a migration wave or a tenant move; rules marked REVIEW have no reliable automatic check and are enforced by the two-person review of Integration Contract Part 0.5.

| Rules | Check | How | Runs |
| --- | --- | --- | --- |
| DC-10, DC-11, DC-12 | Field contract completeness | Every column and invariant declared with all required attributes and an enforcer | Pre-commit, CI |
| DC-13, DC-104 | Generated artifacts current | Regenerate types, schemas, error map and test stubs; diff must be empty | CI |
| DC-20 to DC-24 | Identifier roles and immutability | Schema lint for the five roles, `UNIQUE (tenant_id, id)`, immutability triggers, no sequences on sharded tables | CI |
| DC-25, DC-28 | No location in identifiers; routing before query | Schema and code lint; router tests (DC-142) | CI |
| DC-30 to DC-39 | Column rules | Schema lint: nullable reasons, forbidden types (floats for exact values, `timestamp` without zone), bounded text checks, enum enforcement, jsonb checks, DOMAIN reuse | CI |
| DC-32 | Money | Lint: amount columns are `bigint` with a currency column and currency foreign key | CI |
| DC-40 to DC-49 | Normalizers | Declaration present; inline normalization lint; golden vectors in every language; collation lint on identity columns | CI |
| DC-50 | Named constraints | Catalog check: no auto-generated constraint names | CI, migration |
| DC-51, DC-53 to DC-56 | Relationship rules | Catalog check: composite tenant-safe foreign keys, explicit delete rules, indexed foreign keys, no id arrays, polymorphic CHECKs | CI, migration |
| DC-52 | No cross-feature foreign keys | Catalog check: no foreign key crosses schemas; grants test (Structure Contract D-01) | CI |
| DC-57, DC-120 | Derived copies checked | Every derived copy and invariant has a `FLOW_CHECK_*` query | CI |
| DC-60, DC-61 | Lifecycles | Transition tables and triggers present; parity test | CI |
| DC-65 | Ledgers append-only | Grants check: no UPDATE or DELETE for application roles; trigger present | CI, migration |
| DC-70 to DC-74 | Tenant isolation | Catalog check: RLS enabled and forced on every tenant-scoped table; policy shape; role attributes; tenancy tests (DC-141) | CI, migration |
| DC-77, DC-88 | Placement and moves | Move rehearsal (DC-142); epoch and version rejection tests | CI, before each move |
| DC-78 | Residency | Placement, replica topology and backup destinations validated against allowed regions | Before placement, before topology change |
| DC-80 to DC-87 | Partitioning and sharding | Catalog check: partition and shard keys in every unique key; no default-partition rows; lint for queries without shard key; no distributed transactions | CI, scheduled |
| DC-90 to DC-98 | Replicas | Every read path declares a level; routing tests (DC-143); replica read-only check; failover drill evidence | CI, game day |
| DC-100 to DC-106 | Ingress and errors | Unknown-field and coercion tests; staging and quarantine tables present per source; error map covers every constraint | CI |
| DC-110 to DC-116 | Migrations | Migration bundle complete (XI.2); production-shaped run; wave verification; NOT VALID deadlines | CI, migration wave |
| DC-121 to DC-124 | Integrity runs | Scheduled runs with primary confirmation; evidence stored | Production |
| DC-130 to DC-134 | Privacy and deletion | Classification lint; retention declared; erasure and offboarding rehearsals (DC-144) | CI, scheduled |
| DC-02, DC-14 | Model correctness | REVIEW: invariants and entity nature checked with the domain owner | PR |

## Part XVI: Edge-Case Register

These are the data situations that most often cause silent corruption or cross-tenant exposure; each has a decided resolution so nobody improvises during an incident.

### XVI.1 Tenancy

| Situation | Resolution | Rules |
| --- | --- | --- |
| A pooled connection still carries the previous request's tenant | Tenant context is transaction-scoped only; connection-reuse test | DC-73, DC-141 |
| A background job must process all tenants | Iterate tenants; one transaction per tenant with that tenant's context; never a bypass role | DC-73, DC-74 |
| Payload claims a different tenant than its credential | Reject on mismatch | DC-103 |
| Tenant suspended while a saga is running | Writes for the tenant are rejected; the saga pauses or compensates per its declared policy | DC-71 |
| Two tenants must merge (acquisition) | Migration saga: rows copied into the surviving tenant with new identifiers, an old-to-new mapping table, directory aliases so old public IDs resolve; the old tenant is offboarded afterwards. `tenant_id` is never updated in place | DC-21, DC-88, DC-134 |
| One tenant must split | Same saga in reverse: rows for the new tenant copied with new identifiers and aliases | DC-21, DC-88 |
| A tenant outgrows the pooled tier | Tier move after Appendix M-161 or M-162 crosses its declared limit | DC-70, DC-88 |

### XVI.2 Sharding and placement

| Situation | Resolution | Rules |
| --- | --- | --- |
| A router serves a stale placement after a move | Writes carry placement version and epoch; the old shard rejects them; the router re-reads | DC-77, DC-88 |
| A move fails between copy and switch | Resume from the operation record; the source stays authoritative until step 7 | DC-88 |
| Rows are left behind on the old shard | Placement-consistency check finds them; deletion with proof | DC-120 |
| Two tenants claim the same global handle at once on different shards | The global uniqueness registry decides; the loser's creation saga fails cleanly | DC-86 |
| A report needs data across all tenants | Served from exports or search projections, never from shards | DC-85 |
| Shards hold different versions of a reference table | Writes that depend on it stop on shards beyond the declared staleness | DC-87 |
| A whole shard is lost | Restore, then reconciliation before effects resume (Integration Contract XVII.3) | DC-95 |

### XVI.3 Replicas

| Situation | Resolution | Rules |
| --- | --- | --- |
| A user does not see their own change | Session reads with a commit-position token | DC-90 |
| An authorization check reads from a replica and misses a revocation | Authorization reads are `strong`; lint forbids replica routing for them | DC-90 |
| Replica lag spikes during a migration or backfill | The backfill throttle pauses on lag; bounded reads fall back to the primary | DC-112 |
| Long analytic queries on a replica are cancelled | Analytic work runs on separate replicas or exports | DC-93 |
| Failover happens during a write | Outcome unknown; resolved by idempotency key | DC-96 |
| The old primary keeps accepting writes after failover | Fencing before promotion; drill evidence | DC-96 |
| An integrity check on a lagging replica reports a fixed violation | Confirmation on the primary before alerting | DC-121 |

### XVI.4 Keys, model and migrations

| Situation | Resolution | Rules |
| --- | --- | --- |
| A normalizer upgrade merges previously distinct keys | Collision scan per tenant; recorded decision per collision | DC-48, DC-116 |
| Two languages canonicalize differently | Golden vectors in every language block the build | DC-41 |
| A database or library upgrade changes collation results | Identity columns use binary collation; collation-dependent indexes are rebuilt and verified before traffic | DC-44 |
| An old reader meets a new enum value | Treated as unknown and counted, never mapped to a default | DC-35 |
| A soft-deleted row blocks re-creation | Partial unique index over live rows | DC-66 |
| A ledger entry was wrong | A correcting entry references it; nothing is edited | DC-65 |
| A time-ordered internal ID reveals creation time | Internal IDs never leave the feature; public IDs are random | DC-20 |
| A constraint stays NOT VALID indefinitely | Deadline enforced by CI | DC-111 |
| A schema change hits a shard during a tenant move | Changes for those shards are frozen during the move | DC-115 |

### XVI.5 Production issues that stop or slow the database

| ID | Issue | How it happens | Prevention and detection |
| --- | --- | --- | --- |
| P-01 | Lock queue pile-up | A DDL statement waits for a strong lock behind one long query; every later query on the table queues behind the waiting DDL, so a cheap migration stops all traffic (diagram below) | `lock_timeout` on every migration (XI.6); retry with backoff; kill long queries before DDL windows; alert on lock-wait chains |
| P-02 | Long or idle transactions | An open transaction holds locks and keeps old row versions alive, so vacuum cannot clean them; tables bloat and queries slow | `idle_in_transaction_session_timeout` per role (DC-178); alert on oldest transaction age |
| P-03 | Transaction ID wraparound protection | Transaction IDs are 32-bit; tables must be vacuumed before roughly two billion transactions pass ([docs](https://www.postgresql.org/docs/15/routine-vacuuming.html)). Long transactions, abandoned replication slots and orphaned prepared transactions block freezing until the database stops accepting writes ([Google Cloud](https://cloud.google.com/sql/docs/postgres/txid-wraparound)) | Monitor transaction age per database and table; E-21 time-to-limit alert; never disable autovacuum on busy tables |
| P-04 | Disk filled by retained WAL | An abandoned replication slot or a stalled archiver keeps every WAL file; the disk fills and the primary stops | Cap WAL retained by slots; alert on slot lag and archive failures; E-30 |
| P-05 | Connection exhaustion | Autoscaling adds replicas, each with a full pool | Measurement M-68 at maximum replica count; pooler in front of the database |
| P-06 | Invalid index left behind | A failed `CREATE INDEX CONCURRENTLY` leaves an INVALID index; re-running with `IF NOT EXISTS` silently does nothing because validity is not checked ([source](https://dev.to/mickelsamuel/create-index-concurrently-the-complete-postgresql-guide-b7m), [example](https://github.com/open-metadata/OpenMetadata/pull/30032)) | Runner verifies index validity after every concurrent build (XI.8); drop and rebuild invalid indexes |
| P-07 | Operating system collation change | A C library upgrade changes text sort order; existing indexes become wrong: unique constraints stop catching duplicates, foreign keys answer wrongly, rows sit in the wrong range partition ([Percona](https://percona.com/blog/ten-ways-a-glibc-change-can-break-your-postgresql-cluster), [Atlassian](https://jira.atlassian.com/browse/BSERV-12304)) | Identity and uniqueness columns use a deterministic, version-stable collation (DC-44); index integrity checks after any OS image change; rebuild before allowing writes |
| P-08 | Identifier overflow | A 32-bit key reaches its maximum | No 32-bit identifiers (Part II); range checks on counters |
| P-09 | Replica query cancellation and lag | Replay conflicts cancel replica queries or delay replay | DC-93; dedicated analytic replicas |
| P-10 | Two primaries | Failover without fencing | DC-96; fencing drill evidence |
| P-11 | Plans go bad after bulk changes | Statistics are stale after a large backfill or load | Analyze after every backfill batch set; plan regression checks on critical queries |
| P-12 | Deadlocks | Two transactions lock the same rows in different orders | Lock rows in a declared key order; a deadlock error is surfaced as a conflict and retried only if the operation is idempotent |
| P-13 | Unbounded queries | A list without a limit or an N+1 loop over a large fan-out | Keyset pagination (Structure Contract D-07); fan-out bounds (DC-58); query cost limits per role |

&#91;embedded content: P-01 lock queue pile-up · one waiting DDL statement\]

The ALTER itself may take milliseconds once it gets its lock; the outage comes from the wait, because the database queues every later request behind the waiting exclusive lock.

### XVI.6 Data corruption sources

| ID | Corruption | Mechanism | Rule that prevents it |
| --- | --- | --- | --- |
| C-01 | Lost update | Read, modify in code, write back without a version check | DC-61, DC-62 |
| C-02 | Write skew | Two transactions each read an overlapping set and write different rows; each is valid alone, together they break an invariant. Snapshot isolation (PostgreSQL REPEATABLE READ) allows it (diagram below) | Invariants across rows run under SERIALIZABLE, or are enforced by a constraint (EXCLUDE, UNIQUE) or an explicit lock on the rows that define the invariant |
| C-03 | Dual write | Database commit and broker publish are separate | Outbox (Structure Contract VII.3) |
| C-04 | Backfill overwrites newer data | A batch reads old values and writes after the application changed the row | Backfill updates carry `WHERE version = <read version>` and skip on mismatch |
| C-05 | Mass write without predicate | `UPDATE` or `DELETE` missing its key condition | Write paths go through conditional statements in `queries/`; break-glass SQL requires an expected row count asserted before commit |
| C-06 | Silent type corruption | Floats for money, timestamps without zone, replaced encoding errors, truncated text | DC-31 to DC-34 |
| C-07 | Cascading deletion | A delete cascades through relationships nobody reviewed | No CASCADE on critical tables (DC-18); CASCADE listed in field contracts |
| C-08 | Clock-ordered overwrite | "Last write wins" by timestamp across nodes | Versions and sequences decide order, never clocks (Measurement M-126) |
| C-09 | Stale or poisoned cache | Late fill after invalidation; wrong tenant in key | DC-152, DC-153 |
| C-10 | Storage corruption | Torn pages, failing disks, firmware bugs | Data checksums on (default for new clusters since PostgreSQL 18, [release notes](https://www.postgresql.org/docs/current/release-18.html)); index integrity checks; verified backups (E-31) |
| C-11 | Lost writes after failover | Promotion of an asynchronous replica | DC-95 durability class; reconciliation (Integration Contract XVII.3) |
| C-12 | Merged identities | Normalizer change maps distinct keys together | DC-116 collision procedure |
| C-13 | Row written to the wrong tenant | Application bug sets the wrong tenant | RLS `WITH CHECK` (DC-72); tenant from verified identity only |
| C-14 | Restore into the wrong place | Backup restored over the wrong environment or tenant | Audited restores; environment and tenant identity checked before restore |
| C-15 | Idempotency key reused with different data | A client reuses a key for a different request | Key bound to a payload hash; mismatch rejected (Structure Contract M-01 step 10) |

&#91;embedded content: C-02 write skew · snapshot isolation lets both commits through\]

Neither transaction overwrote the other's row, so version checks (C-01) do not catch it. Only serializable isolation, explicit row locks or a database constraint can.

### XVI.7 Invariant register (must hold at all times)

```text
INV-01  every tenant-scoped row has tenant_id = its tenant_ref row, and RLS forbids any other
INV-02  every row has exactly one owning feature; only that feature's role can write it
INV-03  no foreign key crosses a feature schema
INV-04  every identity value is immutable after insert
INV-05  every natural key is unique per tenant under its canonical form and normalizer version
INV-06  every state change follows an allowed transition and increments version
INV-07  every ledger is append-only, and stored balances equal the sum of entries per currency
INV-08  every state change that others must know about has an outbox row in the same transaction
INV-09  every tenant has exactly one writable home copy; every write carries the current fencing epoch
INV-10  every cached value is no older than its declared bound and never newer-overwritten by older
INV-11  every derived copy can be rebuilt from its source and matches it within its staleness bound
INV-12  every constraint is named, validated and mapped to a domain error
INV-13  every erasure reaches every registered copy, with proof, within the declared deadline
INV-14  every role holds only the privileges its migrations grant
```

Each invariant maps to the constraints, checks and tests listed in Parts I to XV; a broken invariant is an S1 incident.

## Appendix: Formulas for Tenancy, Sharding and Replicas

These formulas extend the Integration Measurement Contract (M-160 to M-170) and follow its rules: every input MEASURED, DOCUMENTED or DECLARED with a source, validity conditions checked, rounding toward safety.

### A.1 Tenant size and placement

**M-160 Tenant usage vector.** For each resource r (storage bytes, write rate, read rate, connections, replication volume), measured per tenant t at peak (Measurement M-V3):

```latex
\mathbf{u}_t = \big(u_{t,1}, \dots, u_{t,R}\big)
```

**M-161 Tenant share of a shard.** C\_r = shard capacity for resource r at the maximum safe utilization (Measurement M-71). A tenant's share is its largest share across resources; above the DECLARED limit s\_max it moves up a tier (DC-70):

```latex
s_t = \max_{r} \frac{u_{t,r}}{C_r} \;\le\; s_{max}
```

**M-162 Noisy-neighbour impact.** Compare the latency quantile of the other tenants on the same shard during tenant t's peak windows with windows where t is quiet (windows aligned by time of day; M-08 stationarity applies). I\_max DECLARED:

```latex
I_t = \frac{Q_q\big(L_{others} \mid t\ \text{peak}\big)}{Q_q\big(L_{others} \mid t\ \text{quiet}\big)} - 1 \;\le\; I_{max}
```

Use the M-02 upper bound for the numerator and the empirical quantile for the denominator, so noise does not trigger a move.

### A.2 Partitions and shards

**M-163 Partition size.** T\_maint(x) = measured time of the slowest maintenance task (vacuum, index rebuild, restore) on a partition of size x; W\_maint = DECLARED maintenance window. The partition unit is the largest unit whose measured maintenance fits:

```latex
x_{unit} = \max\{ x : Q_q\big(T_{maint}(x)\big) \le W_{maint} \}
```

**M-164 Shard count.** g = growth over the planning horizon (Measurement M-72). For every resource, and with no tenant above s\_max:

```latex
N_{shards} = \max_{r} \left\lceil \frac{(1+g) \sum_{t} u_{t,r}}{C_r} \right\rceil
```

This is the lower bound; packing tenants into shards may need more, because tenants cannot be split. Placement uses the measured result of the packing, never just this bound.

**M-165 Skew between shards.** For each resource, the ratio of the busiest shard to the mean; above the DECLARED limit k\_max, rebalance by moving tenants (DC-88):

```latex
k_r = \frac{\max_{s} U_{s,r}}{\frac{1}{N}\sum_{s} U_{s,r}} \;\le\; k_{max}
```

**M-166 Partition creation lead time.** Partitions must exist before data arrives, with time to notice and fix a failed creation job:

```latex
T_{lead} \ge Q_q(T_{notice}) + Q_q(T_{fix}) + \Delta_{partition}
```

### A.3 Tenant moves

**M-167 Catch-up threshold and write freeze.** During the freeze, the changes still in flight must be applied and the fence verified within the DECLARED maximum freeze T\_freeze,max (derived from the route's unavailability budget, Measurement M-16a). With λ\_t = tenant's peak change rate and μ\_apply = measured apply rate on the target:

```latex
\frac{\lambda_{t}\, \ell^{*}}{\mu_{apply}} + Q_q(T_{fence}) \le T_{freeze,max} \quad\Longrightarrow\quad \ell^{*} \le \frac{\big(T_{freeze,max} - Q_q(T_{fence})\big)\,\mu_{apply}}{\lambda_{t}}
```

ℓ\* is `move.catchup_lag`: the freeze starts only when replication lag is at or below it. Writes rejected or queued during the freeze count against the tenant's error budget:

```latex
N_{frozen} = \lambda_{t}\, T_{freeze}
```

`move.rollback_window` is at least the measured time to detect a post-move problem from previous moves; with no history, it is DECLARED with an ADR.

### A.4 Replicas

**M-168 Replica eligibility for a bounded read** (IX.2), with ℓ\_r = measured lag of replica r:

```latex
\ell_r + Q_q(t_{query}) \le \text{max\_staleness}
```

**M-169 Replica-safe backfill rate.** Replicas must replay the write-ahead log faster than it is produced. With μ\_replay = measured replay throughput (bytes per second), W\_live = measured peak log generation from live traffic, w\_row = measured log bytes per backfilled row:

```latex
r_{backfill} \le \frac{\mu_{replay} - W_{live}}{w_{row}}
```

The backfill also pauses whenever any replica serving bounded reads fails M-168. The applied rate is the minimum of M-169 and Measurement M-81.

### A.5 Deletion

**M-170 Erasure deadline against backups.** erasure.deadline is DOCUMENTED from regulation. A backup that cannot be crypto-shredded must expire before the deadline, after the erasure pipeline has run:

```latex
R_{backup} \le \texttt{erasure.deadline} - Q_q(T_{erasure\ pipeline})
```

If this fails for any backup class, personal data in that class must be encrypted with per-subject or per-tenant keys so that erasure becomes key destruction (DC-130).

### A.6 Parameter index

| Parameter | Formula or source |
| --- | --- |
| tier share limit s\_max, impact limit I\_max, skew limit k\_max | DECLARED (ADR); evaluated by M-161, M-162, M-165 |
| partition unit, creation lead time | M-163, M-166 |
| shard count | M-164 plus measured packing |
| move.catchup\_lag, move.max\_freeze | M-167 |
| move.rollback\_window | Measured detection time from previous moves, else DECLARED |
| placement cache TTL | Measurement M-118 |
| check.max\_replica\_lag | Smallest `max_staleness` among the checked entities' bounded reads (M-168) |
| backfill and retention rates | min(M-169, Measurement M-81) |
| erasure.deadline, backup retention | DOCUMENTED; checked by M-170 |
| RPO, RTO per data class | Measurement M-121, M-123 |
| NOT VALID deadline | DECLARED per constraint; bounded by Measurement M-144 for its rule class |
| text bounds, fan-out bounds, max row size | Measured largest instance (types guide D4) plus DECLARED growth |

## Appendix B: Equation Catalogue

Eighty equations for performance, durability, availability, partitioning and caching. Each entry gives the formula, where every variable comes from (MEASURED, DOCUMENTED or DECLARED, as in Measurement M-R2), and one short line on why, when and how to use it, followed by its main limit. Where an equation already exists in the Measurement Contract, its M-number is shown.

### B.1 Performance and capacity (E-01 to E-21)

**E-01 Little's law** (M-64)

```latex
L = \lambda\, W
```

- **Variables:** L = mean number of requests in the system (MEASURED in-flight gauge, window mean); λ = arrival rate in s⁻¹ (MEASURED, peak, M-V3); W = mean time in the system in s (MEASURED request duration).
- **Use:** links concurrency, throughput and latency with no distribution assumption; size pools and bulkheads by measuring two terms and checking the third. **Limit:** means and stable systems only; says nothing about tails or peak concurrency.

**E-02 Utilization law**

```latex
U_k = X\, S_k
```

- **Variables:** U\_k = utilization of resource k (CPU, disk, a lock), fraction (MEASURED); X = completed requests per second (MEASURED); S\_k = service time per request at resource k in s (derived or profiled).
- **Use:** shows how much of each resource one request consumes; compute S\_k = U\_k / X from production data to find the bottleneck. **Limit:** background work (vacuum, replication) must be measured and subtracted.

**E-03 Utilization of a server pool** (M-70)

```latex
\rho = \frac{\lambda}{c\, \mu}
```

- **Variables:** λ = arrival rate (MEASURED, peak); c = servers, workers or connections (configuration); μ = maximum sustainable rate of one server (MEASURED by open-loop load test).
- **Use:** at ρ ≥ 1 the queue grows without bound; check it in every capacity decision and keep ρ ≤ ρ\_max from the measured load curve (M-71). **Limit:** hides burstiness; latency climbs well before ρ = 1.

**E-04 Bottleneck throughput bound**

```latex
X \le \frac{1}{D_{max}}, \qquad D_{max} = \max_k \frac{U_k}{X}
```

- **Variables:** D\_k = service demand of one request at resource k in s (from E-02); X = throughput (MEASURED).
- **Use:** the slowest resource caps throughput, so find it before scaling anything: compute D\_k for every resource and take the largest. **Limit:** contention can raise D\_k as load grows (E-10).

**E-05 Response-time lower bound for N concurrent clients**

```latex
R \ge \max\Big( \sum_k D_k,\; N\, D_{max} - Z \Big)
```

- **Variables:** R = response time in s; N = concurrent clients (MEASURED or DECLARED target); Z = think time between requests in s (MEASURED); D\_k from E-04.
- **Use:** beyond N\* = (ΣD\_k + Z)/D\_max every added client adds D\_max of waiting; use it to size batch workers and plan load tests. **Limit:** a lower bound, not a prediction.

**E-06 Single-server queue (M/M/1)**

```latex
W = \frac{1}{\mu - \lambda} = \frac{1/\mu}{1 - \rho}
```

- **Variables:** μ, λ, ρ as in E-03 with c = 1.
- **Use:** waiting grows as 1/(1 − ρ), ten times the service time at ρ = 0.9, which is why headroom is mandatory, above all for single-threaded parts. **Limit:** assumes Poisson arrivals and exponential service; shows the shape, never sets limits.

**E-07 Kingman approximation** (M-75)

```latex
E[W_q] \approx \frac{\rho}{1-\rho}\cdot\frac{c_a^2 + c_s^2}{2}\cdot E[S]
```

- **Variables:** c\_a, c\_s = coefficients of variation of inter-arrival and service times (MEASURED); E\[S\] = mean service time (MEASURED).
- **Use:** variability drives queueing as much as load; measure c\_a and c\_s and reduce the larger one (smoothing, batching) before buying capacity. **Limit:** single-server heavy-traffic approximation; orientation only.

**E-08 Erlang C wait probability** (M-74)

```latex
\Pr[W_q > t] = P_{wait}\, e^{-(c\mu - \lambda)\, t}
```

- **Variables:** P\_wait from M-74; c, μ, λ as in E-03; t = waiting-time threshold in s (DECLARED from the hop budget).
- **Use:** gives the waiting-time tail of a pool of identical servers; pick the smallest c that meets the declared tail fraction. **Limit:** valid only when M-75 confirms exponential arrivals and service; otherwise load-test.

**E-09 Amdahl's law**

```latex
\text{Speedup}(n) = \frac{1}{(1 - p) + p/n}
```

- **Variables:** p = parallelizable fraction of the work (MEASURED by profiling); n = workers.
- **Use:** the serial part caps speedup at 1/(1 − p); for parallel backfills and batch jobs, stop adding workers when the gain falls below the declared minimum. **Limit:** ignores coordination cost (E-10).

**E-10 Universal Scalability Law**

```latex
X(N) = \frac{\lambda_1 N}{1 + \sigma (N-1) + \kappa N (N-1)}
```

- **Variables:** λ₁ = throughput with one worker; σ = contention; κ = coherency (crosstalk); σ and κ fitted to MEASURED throughput at several N.
- **Use:** predicts where more workers lower throughput; fit on load tests at five or more N, peak at N\* = √((1 − σ)/κ), and size workers, connections and shards with it. **Limit:** an empirical fit, valid only in the tested range.

**E-11 Tail amplification by fan-out**

```latex
\Pr[\text{request slow}] = 1 - (1 - p)^F \le F\,p
```

- **Variables:** F = calls a request waits for (design); p = probability one call exceeds the latency threshold (MEASURED tail fraction).
- **Use:** the tail of one call becomes normal for fan-out requests; budget list endpoints and scatter reads with the union bound F·p, which needs no independence (M-155). **Limit:** the exact form assumes independent calls, which shared backends break.

**E-12 Connection pool size per replica** (M-67)

```latex
c_{pool} \ge \lambda_{db,peak}\; Q_q(h)
```

- **Variables:** λ\_db,peak = database operations per second from one replica (MEASURED, peak); h = connection hold time per operation in s (MEASURED); q = DECLARED quantile.
- **Use:** too few connections queue requests and too many overload the database; compute per replica for every database client, then check E-13. **Limit:** long transactions inflate h; fix them before growing the pool.

**E-13 Database connection cap** (M-68)

```latex
\sum_{\text{services}} n_{r,max}\, c_{pool} \le \text{max\_connections} - R_{admin}
```

- **Variables:** n\_r,max = autoscaler maximum replicas (configuration); max\_connections (database configuration); R\_admin = reserved connections (DECLARED).
- **Use:** autoscaling can exhaust connections (P-05); evaluate at maximum replicas before changing pools or autoscaling, and add a pooler when the sum exceeds the cap. **Limit:** idle connections still consume memory.

**E-14 B-tree height**

```latex
h = \lceil \log_f N \rceil
```

- **Variables:** N = rows indexed (MEASURED, and at the horizon); f = entries per index page = page size ÷ entry size.
- **Use:** each level is one page read on a cache miss, and wide keys add levels; compare candidate key types (uuid, bigint, text, composite) at the horizon row count. **Limit:** ignores fill factor and caching of upper levels.

**E-15 Index size**

```latex
S_{idx} \approx \frac{N\,(k + o)}{\phi}
```

- **Variables:** N = rows; k = key bytes; o = per-entry overhead in bytes (engine-specific, MEASURED on a sample); φ = fill factor (configuration).
- **Use:** indexes compete with data for memory (E-19); estimate before adding an index and in capacity plans. **Limit:** bloat makes the real size larger (E-20).

**E-16 Write amplification from indexes**

```latex
I_{write} = 1 + n_{idx,touched}
```

- **Variables:** n\_idx,touched = indexes that change for one row write (from the schema).
- **Use:** every index slows every write, so unused indexes are pure cost; review write-heavy tables and drop indexes with no measured use. **Limit:** updates that leave indexed columns unchanged can skip index work (heap-only tuples in PostgreSQL).

**E-17 Scan efficiency**

```latex
\eta = \frac{\text{rows returned}}{\text{rows examined}} \ge \eta_{min}
```

- **Variables:** rows returned and rows examined (MEASURED from query statistics); η\_min DECLARED per read path.
- **Use:** low η means rows read only to be discarded; check every declared read path and reshape indexes until η meets η\_min at the horizon data size. **Limit:** aggregates legitimately scan; exempt them by declaration.

**E-18 Buffer cache hit ratio**

```latex
h_{buf} = \frac{\text{pages read from memory}}{\text{pages read from memory} + \text{pages read from storage}}
```

- **Variables:** pages read from memory and from storage (MEASURED from database statistics).
- **Use:** misses become storage reads; a falling ratio at stable traffic means the working set outgrew memory (E-19). **Limit:** the operating-system cache is not counted, so a high ratio can hide slow storage reads.

**E-19 Working-set fit**

```latex
WS = \sum_{\text{hot relations}} S_{hot} \le M_{buffer}
```

- **Variables:** S\_hot = bytes of each table or index read in the window (MEASURED); M\_buffer = memory for caching pages (configuration).
- **Use:** latency jumps when the working set exceeds memory; size instances with it and partition so hot data stays small and recent. **Limit:** "hot" depends on the window; measure at peak.

**E-20 Autovacuum trigger** (PostgreSQL)

```latex
n_{dead} > \theta_{base} + s_f\, N_{tuples}
```

- **Variables:** n\_dead = dead row versions (MEASURED); θ\_base, s\_f = per-table threshold and scale factor (configuration); N\_tuples = estimated rows.
- **Use:** with a scale factor, huge tables wait for huge dead-row counts before cleanup; set per-table values on large write-heavy tables so cleanup starts in time. **Limit:** vacuum cannot remove rows an old transaction can still see (P-02).

**E-21 Time to transaction-ID protection limit**

```latex
T_{limit} = \frac{A_{limit} - A_{now}}{r_{xid}}
```

- **Variables:** A\_now = age of the oldest unfrozen transaction ID (MEASURED per database and table); A\_limit = documented protection limit (DOCUMENTED); r\_xid = transaction IDs consumed per second (MEASURED).
- **Use:** reaching the limit stops all writes (P-03); compute continuously and alert while T\_limit is still above Q\_q(T\_notice) + Q\_q(T\_fix). **Limit:** r\_xid varies with traffic; use its upper quantile.

### B.2 Durability and recovery (E-22 to E-36)

**E-22 Effective recovery point** (M-121)

```latex
RPO_{eff} = \max_{\text{window}} \ell_{repl}(t)
```

- **Variables:** ℓ\_repl(t) = replication lag in s of the standby that would be promoted (MEASURED continuously).
- **Use:** unreplicated writes are exactly what a failover loses; compare with the declared rpo to choose synchronous or asynchronous replication per data class (DC-95). **Limit:** uses the maximum because failure picks the worst moment; a missing lag metric counts as infinite.

**E-23 Commit latency with synchronous replication**

```latex
t_{commit} \approx \max\Big(t_{flush,local},\; t_{(k)}\big(\text{standby acknowledgements}\big)\Big)
```

- **Variables:** t\_flush,local = local log flush time (MEASURED); t\_(k) = k-th fastest standby acknowledgement for a quorum of k (MEASURED per standby: round trip plus remote flush).
- **Use:** zero-loss durability is paid in every commit; add the measured t\_commit quantile to the hop budget (M-41) when choosing quorum size and standby placement. **Limit:** a slow standby stalls commits unless the quorum allows any k of n (E-41).

**E-24 Log archiving keeps up**

```latex
r_{archive} > r_{wal,peak}, \qquad B_{archive}(t) = B_0 + (r_{wal} - r_{archive})\, t
```

- **Variables:** r\_wal = log produced in B/s (MEASURED, peak); r\_archive = archive upload throughput in B/s (MEASURED); B = unarchived backlog in bytes.
- **Use:** unarchived log cannot serve point-in-time recovery and a growing backlog fills the disk; size archive bandwidth and alert when B grows longer than a declared interval. **Limit:** bulk loads and rewrites exceed planned peaks; measure them during migrations.

**E-25 Replica backlog**

```latex
B_{repl}(t) = B_0 + (W_{gen} - \mu_{replay})\, t, \qquad \ell_{repl} \approx \frac{B_{repl}}{\mu_{replay}}
```

- **Variables:** W\_gen = log generation in B/s (MEASURED); μ\_replay = replica replay throughput in B/s (MEASURED); B\_repl = bytes not yet replayed.
- **Use:** if generation outruns replay, lag grows without bound and bounded reads fall back to the primary; check before backfills, migrations and replica hardware changes. **Limit:** replay conflicts (DC-93) can stall replay, which this linear model does not show.

**E-26 Disk-fill time with a stalled log consumer**

```latex
T_{full} = \frac{D_{free}}{r_{wal}}
```

- **Variables:** D\_free = free bytes on the log volume (MEASURED); r\_wal as in E-24.
- **Use:** a stalled slot or archiver retains all log until the disk fills and the primary stops (P-04); alert while T\_full still exceeds Q\_q(T\_notice) + Q\_q(T\_fix), and cap log retained per slot. **Limit:** other consumers of the same disk shorten T\_full.

**E-27 Point-in-time recovery window**

```latex
W_{pitr} = \min(R_{base}, R_{wal}) \ge W_{required}
```

- **Variables:** R\_base = age of the oldest retained base backup; R\_wal = span of continuous archived log (both MEASURED from the backup catalog); W\_required = DECLARED repair horizon.
- **Use:** a logical corruption found after W\_pitr cannot be undone; set backup retention so W\_required covers the measured time to detect corruption. **Limit:** any gap in the log archive shortens the usable window (verify with E-31).

**E-28 Restore time**

```latex
T_{restore} = \frac{S_{base}}{r_{restore}} + \frac{V_{wal}}{r_{replay}}
```

- **Variables:** S\_base = base backup bytes; r\_restore = restore throughput; V\_wal = log bytes to replay; r\_replay = replay throughput (all MEASURED in restore drills).
- **Use:** restore time is often the largest part of RTO; more frequent base backups shrink V\_wal and smaller databases shrink S\_base. **Limit:** only real drills count; vendor estimates do not.

**E-29 Effective recovery time** (M-123)

```latex
RTO_{eff} = Q_q(T_{detect}) + Q_q(T_{decide}) + T_{restore\ or\ failover} + T_{rec} + Q_q(T_{verify})
```

- **Variables:** phase durations MEASURED in drills; T\_rec from M-122.
- **Use:** recovery is a chain dominated by its slowest link; prove the declared rto with it and cut the largest term first. **Limit:** drills underestimate real incidents unless run on production-shaped data.

**E-30 Data-loss rate with k copies**

```latex
\lambda_{loss} \approx k!\; f^{k}\; t_r^{\,k-1}, \qquad P_{loss}(T) \approx \lambda_{loss}\, T
```

- **Variables:** k = independent copies; f = failure rate of one copy per hour (MEASURED fleet data or DOCUMENTED); t\_r = rebuild time of a lost copy in hours (MEASURED); T = period.
- **Use:** shows rebuild speed matters as much as copy count; choose replication factor and failure domains, counting copies as independent only when they share no zone, disk model or software version. **Limit:** correlated failures dominate real losses, so this is a floor on risk.

**E-31 Restore tests needed to trust backups** (M-05)

```latex
n \ge \frac{\ln \alpha}{\ln(1 - p_{max})}
```

- **Variables:** p\_max = DECLARED highest acceptable rate of unrestorable backups; α = DECLARED risk; n = successful restores with zero failures.
- **Use:** an untested backup is an assumption; plan restore drills per backup class, across ages and sizes, and reset the count after any failure. **Limit:** a test must restore fully and verify data, not just start the database.

**E-32 Integrity verification interval**

```latex
I_{verify} \le T_{undet,max}, \qquad r_{verify} = \frac{S_{total}}{I_{verify}} \le r_{io,spare}
```

- **Variables:** T\_undet,max = DECLARED longest tolerated undetected corruption; S\_total = bytes to verify (data, indexes, backups); r\_io,spare = spare read throughput (MEASURED).
- **Use:** checksums only catch corruption on pages that are read, and cold data is never read; schedule index checks, checksum scans and backup verification to cover everything within the interval. **Limit:** verifying a replica proves the replica, not the primary's storage.

**E-33 Durability in nines**

```latex
D = 1 - P_{loss}(1\ \text{year}), \qquad \text{nines} = -\log_{10}(1 - D)
```

- **Variables:** P\_loss from E-30, extended with correlated-failure data where available.
- **Use:** one number to compare storage designs and vendor claims in reviews, always with its assumptions written beside it. **Limit:** high nines can still lose data to one operator error.

**E-34 Event durability through the outbox** (M-101)

```latex
Q_q(T_{outbox}) \le T_{outbox,max}
```

- **Variables:** T\_outbox = age of the oldest unpublished outbox row (MEASURED); T\_outbox,max DECLARED (compliance limit for audit events).
- **Use:** committed events are durable but useless until published; monitor every feature with events and alert on age, never on row count. **Limit:** publication is at-least-once, so consumers still deduplicate (M-107).

**E-35 Idempotency key horizon** (M-109)

```latex
K_{req} = \max\big(T_{sync\ retries}, T_{queued\ retries}, T_{reconciliation\ retry}\big)
```

- **Variables:** each term DECLARED from the retry and reconciliation policies.
- **Use:** a key forgotten too early lets a retry duplicate an effect; size idempotency stores with it and look up by reference whenever a vendor keeps keys for less than K\_req. **Limit:** manual replays of old DLQ messages can exceed the horizon and must look up first.

**E-36 Erasure deadline against backups** (M-170)

```latex
R_{backup} \le \texttt{erasure.deadline} - Q_q(T_{erasure\ pipeline})
```

- **Variables:** R\_backup = backup retention; erasure.deadline DOCUMENTED from regulation; pipeline time MEASURED.
- **Use:** backups are immutable copies an erasure cannot edit; when the inequality fails, encrypt per subject or tenant so erasure becomes key destruction. **Limit:** legal holds can require keeping backups longer, and they override (DC-133).

### B.3 Availability (E-37 to E-50)

**E-37 Steady-state availability of one component**

```latex
A = \frac{MTBF}{MTBF + MTTR}
```

- **Variables:** MTBF = mean time between failures; MTTR = mean time to restore (MEASURED from incident history or DOCUMENTED by a vendor).
- **Use:** cutting repair time raises availability as much as avoiding failures; feed A into E-38 to E-41, preferring request-based availability (M-10) where traffic exists. **Limit:** means hide long incidents, which dominate real user impact.

**E-38 Serial dependencies** (M-11, M-12)

```latex
1 - \sum_i (1 - A_i) \;\le\; A_{serial} \;\le\; \min_i A_i
```

- **Variables:** A\_i = lower-bound availability of each required dependency (M-10).
- **Use:** every synchronous dependency lowers the route's ceiling; plan with the left bound, which needs no independence, when designing paths or adding an ASK. **Limit:** pessimistic when failures overlap; the product form needs measured independence (M-17).

**E-39 Redundant copies, any one suffices** (M-13)

```latex
A_{red} \ge \max_i A_i, \qquad A_{red}^{indep} = 1 - \prod_i (1 - A_i)
```

- **Variables:** A\_i of each copy; independence evidence from M-17.
- **Use:** redundancy helps only when copies fail independently; for replicas, zones and second vendors, count only copies in separate failure domains toward the independent form. **Limit:** shared DNS, credentials or the same bug make redundancy look better than it is.

**E-40 Fallback** (M-14)

```latex
A_{eff} = A_p + (1 - A_p)\, c\, A_{f\mid\bar p}
```

- **Variables:** A\_p = primary availability; c = share of primary failures the fallback covers (MEASURED in game days); A\_(f|p̄) = fallback availability measured during primary failures.
- **Use:** a fallback that fails together with the primary adds nothing; measure c and A\_(f|p̄) by real failure injection before counting stale data, cache-only mode or a second vendor. **Limit:** an untested fallback has c = 0.

**E-41 Quorum of n replicas**

```latex
A_{quorum} = \sum_{i=q}^{n} \binom{n}{i} A^{i} (1 - A)^{n-i}
```

- **Variables:** n = replicas; q = replicas required (writes or synchronous acknowledgement, E-23); A = one replica's availability (E-37).
- **Use:** a larger q protects durability but needs more replicas up; pick the smallest n that meets the dependency's allocation (M-16a) at the q durability requires. **Limit:** assumes independent replicas in separate failure domains.

**E-42 Error budget** (M-20)

```latex
B = (1 - S)\, N_P
```

- **Variables:** S = DECLARED SLO; N\_P = requests forecast for period P (MEASURED trend).
- **Use:** turns an availability target into a countable allowance that gates releases and planned work (E-47); pause releases below the declared reserve. **Limit:** low-traffic routes need M-22 first.

**E-43 Burn rate** (M-23)

```latex
b_w = \frac{\hat e_w}{1 - S}
```

- **Variables:** ê\_w = bad-request fraction in window w (MEASURED).
- **Use:** compares today's failure rate with what the SLO allows (b = 1 spends the budget exactly over the period) and drives alert tiers through E-44. **Limit:** short windows are noisy; combine windows (M-27).

**E-44 Burn-rate alert threshold** (M-26)

```latex
b_{alert} = \frac{f_{alert}\, P}{w}
```

- **Variables:** f\_alert = DECLARED budget fraction allowed in window w; P = SLO period.
- **Use:** derives paging and ticket thresholds instead of guessing them, one tier per (f\_alert, w), each checked for detection time with E-45. **Limit:** assumes the period's traffic forecast holds.

**E-45 Detection time** (M-28)

```latex
t_{detect} = w\, \frac{b_{alert}(1 - S)}{e}
```

- **Variables:** e = bad fraction during the incident; w and b\_alert from E-44.
- **Use:** shows how long an outage runs before anyone is paged; validate for e = 1 and for small partial outages, shortening w or lowering f\_alert if too slow. **Limit:** assumes a sudden, steady error rate; slow degradation is detected later.

**E-46 Downtime from failovers**

```latex
U_{fo} = N_{fo} \big(Q_q(T_{detect}) + Q_q(T_{promote}) + Q_q(T_{reconnect})\big)
```

- **Variables:** N\_fo = failovers per period (MEASURED or from E-37 failure rates); phase times MEASURED in drills.
- **Use:** automated failover still costs downtime each time; U\_fo must fit the database's share of the error budget (M-16a). **Limit:** client reconnect storms can make T\_reconnect far longer than in drills.

**E-47 Planned maintenance inside the budget**

```latex
\sum_j T_{planned,j}\, \lambda_{affected,j} \le u_{planned}\, B
```

- **Variables:** T\_planned,j = duration of each planned disruption (migration waves, freezes, failover tests); λ\_affected,j = request rate affected; u\_planned = DECLARED budget share for planned work.
- **Use:** planned work spends the same budget as incidents; schedule migrations, moves and drills at measured low-traffic times to keep λ\_affected small. **Limit:** planned work often overruns; use measured durations.

**E-48 Load shedding fraction**

```latex
s = \max\Big(0,\; 1 - \frac{C}{\lambda}\Big)
```

- **Variables:** C = sustainable capacity in s⁻¹ (E-03 at ρ\_max); λ = current offered load (MEASURED).
- **Use:** above capacity, dropping some requests fast beats serving all of them late; shed by declared priority with 503 and Retry-After in front of the database and services. **Limit:** clients that retry at once raise λ; pair with retry budgets (E-49).

**E-49 Offered load with retries** (M-52, M-58)

```latex
\lambda_{dep} = \lambda\, E[N] \le (1 + r)\, \lambda
```

- **Variables:** E\[N\] = mean attempts per request (M-51); r = DECLARED retry budget ratio.
- **Use:** retries multiply load exactly when a dependency is failing; the budget r caps load at any failure rate, so size dependencies and review retry policies with it. **Limit:** clients outside our control may retry without a budget; protect with E-48.

**E-50 Freeze cost of a tenant move** (M-167)

```latex
N_{frozen} = \lambda_t\, T_{freeze} \le u_{move}\, B_t
```

- **Variables:** λ\_t = tenant write rate (MEASURED, peak); T\_freeze = measured freeze; u\_move = DECLARED share of the tenant's budget B\_t.
- **Use:** a move is planned unavailability for one tenant; approve and schedule moves at the tenant's measured low-traffic time so N\_frozen fits u\_move·B\_t. **Limit:** writes queued during the freeze may arrive as a burst afterwards (E-48).

### B.4 Partitioning and sharding (E-51 to E-64)

**E-51 Partition unit** (M-163)

```latex
x_{unit} = \max\{\, x : Q_q(T_{maint}(x)) \le W_{maint} \,\}
```

- **Variables:** T\_maint(x) = slowest maintenance time (vacuum, index rebuild, restore) for a partition of size x (MEASURED on production-shaped data); W\_maint = DECLARED window.
- **Use:** maintenance that cannot finish in its window never finishes; measure T\_maint at several sizes and pick the largest size that fits. **Limit:** maintenance time also grows with write rate; re-measure when traffic changes.

**E-52 Partition count**

```latex
P = \left\lceil \frac{S_{horizon}}{x_{unit}} \right\rceil, \qquad S_{horizon} = S_{now}(1 + g) \quad \text{or, for time partitions,} \quad P = \left\lceil \frac{R}{\Delta} \right\rceil
```

- **Variables:** S\_now = table size (MEASURED); g = growth (M-72); R = retention (DECLARED with source); Δ = partition interval, chosen as Δ ≤ x\_unit / r\_ingest.
- **Use:** too few partitions break maintenance and too many slow planning (E-54); compute at design time and whenever growth changes. **Limit:** uneven tenants make some partitions far larger; check the largest, not the average.

**E-53 Partition pruning ratio**

```latex
\pi = \frac{P_{scanned}}{P_{total}} \le \pi_{max}
```

- **Variables:** P\_scanned from query plans (MEASURED per read path); π\_max DECLARED.
- **Use:** a query touching every partition pays partitioning's overhead with none of its benefit; every read path on a partitioned table must filter on the partition key. **Limit:** runtime pruning depends on parameter values; test with real ones.

**E-54 Planning cost of partition count**

```latex
P_{max} = \max\{\, P : Q_q\big(t_{plan}(P)\big) \le b_{plan} \,\}
```

- **Variables:** t\_plan(P) = planning time with P partitions (MEASURED); b\_plan = DECLARED share of the hop budget for planning (M-41).
- **Use:** each partition adds planning and locking work to queries that cannot prune; keep E-52's count at or below P\_max before shortening intervals, and archive cold partitions. **Limit:** engine upgrades change this curve; re-measure.

**E-55 Retention through partition drops**

```latex
n_{drop}(P_{period}) = \frac{P_{period}}{\Delta}, \qquad S_{retained} = R\, r_{ingest}
```

- **Variables:** P\_period = scheduling period; Δ = partition interval; R = retention; r\_ingest = bytes written per second (MEASURED).
- **Use:** dropping a partition is instant while deleting its rows is slow and bloats; run drops as lifecycles that check legal holds first (DC-133). **Limit:** one held row blocks its whole partition's drop, so holds need their own storage.

**E-56 Shard count** (M-164)

```latex
N_{shards} = \max_r \left\lceil \frac{(1+g)\sum_t u_{t,r}}{C_r} \right\rceil
```

- **Variables:** u\_t,r = tenant usage of resource r (M-160); C\_r = shard capacity at ρ\_max (M-71); g = growth.
- **Use:** the lower bound on shards across all resources for capacity planning and onboarding forecasts; add the measured packing overhead because tenants cannot split. **Limit:** a lower bound only.

**E-57 Tenant share of a shard** (M-161)

```latex
s_t = \max_r \frac{u_{t,r}}{C_r} \le s_{max}
```

- **Variables:** as in E-56; s\_max DECLARED.
- **Use:** a tenant above s\_max dominates its neighbours; evaluate continuously and move such tenants up a tier (DC-70). **Limit:** resources peak at different times; use each resource's own peak.

**E-58 Skew between shards** (M-165)

```latex
k_r = \frac{\max_s U_{s,r}}{\tfrac{1}{N}\sum_s U_{s,r}} \le k_{max}
```

- **Variables:** U\_s,r = usage of shard s for resource r (MEASURED); k\_max DECLARED.
- **Use:** the busiest shard, not the average one, sets latency and saturation; above k\_max, move the tenants contributing most to its dominant resource. **Limit:** moving large tenants costs freezes (E-50); weigh against the gain.

**E-59 Data moved when adding one node**

```latex
f_{modulo} = \frac{n}{n+1}, \qquad f_{consistent} \approx \frac{1}{n+1}
```

- **Variables:** n = nodes before adding one; f = fraction of keys that change node.
- **Use:** shows why hash-modulo routing is forbidden (DC-84): one new node moves almost everything, so route through a directory and use consistent hashing only as default placement behind it. **Limit:** the consistent-hashing figure is an expectation; uneven virtual nodes add variance.

**E-60 Hot-key limit** (M-106)

```latex
\lambda_{key,max} \le \mu_c
```

- **Variables:** λ\_key,max = rate of the busiest ordering key (MEASURED); μ\_c = processing rate of one consumer or shard for that key (MEASURED).
- **Use:** per-key ordering pins a key to one worker, so more partitions cannot help; if violated, use a finer aggregate key or redesign the hot entity. **Limit:** short bursts can exceed it; absorb them with a bounded queue.

**E-61 Topic partition count** (M-105)

```latex
P_{topic} = \left\lceil \max\left(\frac{\lambda_{peak}(1+g)}{\mu_p},\; \frac{\lambda_{peak}(1+g)}{\mu_c}\right) \right\rceil
```

- **Variables:** μ\_p, μ\_c = per-partition produce and per-consumer processing rates (MEASURED); λ\_peak; g = growth.
- **Use:** changing partition count later breaks ordering (Integration Contract I-181), so size every keyed topic for the planning horizon at creation. **Limit:** too many partitions raise broker overhead; check the broker's documented limits.

**E-62 Tenant move duration**

```latex
T_{move} = \frac{S_t}{r_{copy}} + T_{catchup} + T_{freeze} + Q_q(T_{verify}), \qquad r_{stream} > \lambda_t
```

- **Variables:** S\_t = tenant bytes (MEASURED); r\_copy = copy throughput within the throttle (M-81, M-169); r\_stream = change-apply throughput on the target; λ\_t = tenant change rate.
- **Use:** plans move windows and shows whether catch-up can finish at all; if r\_stream ≤ λ\_t, move at a quieter time or raise apply throughput. **Limit:** copying competes with live traffic on both shards.

**E-63 Rebalancing parallelism**

```latex
m_{parallel} = \left\lfloor \frac{H_{source} \cdot C}{\ell_{move}} \right\rfloor, \qquad T_{rebalance} = \frac{\sum_j T_{move,j}}{m_{parallel}}
```

- **Variables:** H\_source = headroom of the busiest source shard (M-73); C = its capacity; ℓ\_move = load one move adds (MEASURED in rehearsal); T\_move,j from E-62.
- **Use:** too many parallel moves overload the shard they are meant to relieve; plan rebalances in waves of m\_parallel. **Limit:** moves also load target shards; take the minimum over sources and targets.

**E-64 Writes routed with a stale placement**

```latex
N_{stale} \le \lambda_t \cdot TTL_{placement}
```

- **Variables:** λ\_t = tenant write rate; TTL\_placement = router cache lifetime (M-118).
- **Use:** after a move, routers with a cached old placement send writes that fencing rejects (DC-88) and clients retry; choose the TTL so N\_stale stays within the tenant's tolerated retry burst. **Limit:** a per-router bound; multiply by router count for the fleet.

### B.5 Caching (E-65 to E-80)

**E-65 Database load behind a cache**

```latex
\lambda_{db} = \lambda_r (1 - h) + \lambda_w
```

- **Variables:** λ\_r, λ\_w = read and write rates reaching the data layer (MEASURED, peak); h = cache hit ratio for those reads (MEASURED per key family).
- **Use:** shows how much load the cache removes; writes always reach the database, so the database is sized for λ\_w plus misses. **Limit:** h varies by key family and time; use the lowest measured family-weighted value at peak.

**E-66 Required hit ratio**

```latex
h_{req} = 1 - \frac{C_{db} - \lambda_w}{\lambda_r}, \qquad C_{db} \le \lambda_w \;\Rightarrow\; \text{infeasible}
```

- **Variables:** C\_db = database read-plus-write capacity at ρ\_max (M-71); λ\_r, λ\_w as in E-65.
- **Use:** the hit ratio the cache must prove (DC-156) for miss traffic plus writes to fit; if writes alone exceed capacity, no cache helps and the database must scale. **Limit:** assumes a miss costs the same as an average read; expensive misses need weighting by measured cost.

**E-67 Mean read latency with a cache**

```latex
E[L] = L_c + (1 - h)\,(L_{db} + L_{fill})
```

- **Variables:** L\_c = cache lookup time; L\_db = database read time; L\_fill = time to write the value back (all MEASURED).
- **Use:** a miss costs more than no cache at all, so low-hit-ratio caches can slow reads down; remove caches where E\[L\] is not better than L\_db. **Limit:** means hide tails; budget with quantiles of each term (M-41).

**E-68 Cache size from the miss-ratio curve**

```latex
S_{cache} = \min\{\, S : h(S) \ge h_{req} \,\}
```

- **Variables:** h(S) = hit ratio as a function of cache size (MEASURED by replaying a sampled key trace through simulated cache sizes); h\_req from E-66.
- **Use:** sizes the cache from evidence instead of guessing; recompute when key popularity changes. **Limit:** the curve depends on the eviction policy simulated; simulate the one deployed.

**E-69 TTL bound** (M-118)

```latex
TTL \le S_{max} - Q_q(T_{fill})
```

- **Variables:** S\_max = DECLARED staleness tolerance of the data; T\_fill = time from database read to cache write (MEASURED).
- **Use:** TTL is the staleness ceiling when an invalidation is lost; derive it per key family from the business tolerance. **Limit:** a short TTL lowers the hit ratio, so check E-66 after choosing it.

**E-70 Staleness with invalidation**

```latex
S_{eff} = Q_q(T_{inval}) \le S_{max}
```

- **Variables:** T\_inval = time from commit to the invalidation reaching the cache (MEASURED from outbox and invalidator timestamps).
- **Use:** invalidation, not TTL, sets normal staleness; if Q\_q(T\_inval) exceeds S\_max, that data may not be cached (IX-A.2). **Limit:** lost invalidations fall back to the TTL bound (E-69).

**E-71 Stampede size without coalescing**

```latex
N_{dup} \approx \lambda_{key}\, t_{recompute}
```

- **Variables:** λ\_key = request rate of one key (MEASURED); t\_recompute = time to rebuild its value (MEASURED).
- **Use:** the number of duplicate database reads when a hot key expires; above the declared limit, coalesce (single-flight per process, lease across processes, DC-155). **Limit:** many keys expiring together multiply this; add TTL jitter (M-119).

**E-72 Probabilistic early refresh (XFetch)**

```latex
t_{now} - \delta\, \beta\, \ln(\mathrm{rand}()) \ge t_{expiry} \;\Rightarrow\; \text{refresh now}
```

- **Variables:** δ = time the last recomputation took (MEASURED, stored with the value); β = DECLARED eagerness (β > 1 refreshes earlier); rand() uniform on (0, 1\]; t\_expiry = the entry's expiry ([Vattani et al.](https://cseweb.ucsd.edu/~avattani/papers/cache_stampede.pdf)).
- **Use:** hot keys are refreshed by one early reader before they expire, without locks; apply to keys where E-71 exceeds its limit. **Limit:** with no lock, a few parallel refreshes can still happen.

**E-73 Warm-up after cache loss**

```latex
\lambda_r\,(1 - h(t)) + \lambda_w \le C_{db}
```

- **Variables:** h(t) = hit ratio during warm-up, rising from 0 (MEASURED in drills); other terms as in E-65 and E-66.
- **Use:** a cold cache sends all reads to the database; while the inequality fails, rate-limit fills and shed or degrade reads (DC-157). **Limit:** warm-up is fastest for hot keys; cold keys can keep h low for a long time.

**E-74 Cache memory**

```latex
M = \frac{N_{keys}\,(k + v + o)}{1 - \varepsilon_{frag}}
```

- **Variables:** N\_keys = keys at S\_cache (E-68); k, v = mean key and value bytes; o = per-entry overhead; ε\_frag = fragmentation (all MEASURED on a sample).
- **Use:** sizes cache nodes and shows the cost of large values; compress or split values that dominate M. **Limit:** value size distributions are skewed; size for the measured large-value tail.

**E-75 Two-tier hit ratio**

```latex
h_{total} = h_1 + (1 - h_1)\, h_2
```

- **Variables:** h\_1 = in-process (L1) hit ratio; h\_2 = shared (L2) hit ratio on L1 misses (both MEASURED).
- **Use:** shows what L1 adds on top of L2; keep L1 only where it lifts h\_total or protects hot keys (E-79). **Limit:** L1 copies multiply staleness paths (E-76).

**E-76 Two-tier staleness**

```latex
S_{L1} \le \min\big(TTL_1,\; Q_q(T_{inval}) + Q_q(T_{broadcast})\big) \le S_{max}
```

- **Variables:** TTL\_1 = L1 lifetime; T\_broadcast = time for an eviction message to reach all instances (MEASURED).
- **Use:** L1 is stale longer than L2 because evictions must reach every instance; keep TTL\_1 short enough that the bound holds even if broadcasts are lost. **Limit:** instances that miss broadcasts rely entirely on TTL\_1.

**E-77 Surviving cache loss**

```latex
\lambda_r + \lambda_w \le C_{db} \quad \text{or a declared degraded mode}
```

- **Variables:** as in E-65 and E-66 at peak.
- **Use:** decides whether the database can carry all traffic without the cache or whether DC-157's degraded mode is mandatory; this is the line between "cache for speed" and "cache for survival". **Limit:** when the cache is needed for survival, its availability enters the route's dependency chain (E-38).

**E-78 Invalidation load**

```latex
\lambda_{inv} = \lambda_w\, k_{keys/write}
```

- **Variables:** k\_keys/write = cache keys affected by one write (from the key design; MEASURED).
- **Use:** shows how writes become cache traffic; keep λ\_inv within the cache's measured write capacity, reducing keys per write if needed. **Limit:** list and aggregate caches can make k\_keys/write large; prefer caching entities over lists.

**E-79 Hot-key copies**

```latex
n_{copies} = \left\lceil \frac{\lambda_{key}}{\mu_{node}\, \rho_{max}} \right\rceil
```

- **Variables:** λ\_key = request rate of the hot key (MEASURED); μ\_node = requests one cache node serves per second (MEASURED); ρ\_max from M-71.
- **Use:** a key hotter than one node can serve needs replicated copies (L1 or suffixed keys); compute when per-key rate monitoring flags a key (DC-159). **Limit:** each copy is another invalidation target (E-78).

**E-80 Benefit of caching a key family**

```latex
\lambda_r\, h\, c_{db} \;>\; c_{cache} + \lambda_{inv}\, c_{inv}
```

- **Variables:** c\_db = cost of one database read; c\_cache = cost per second of the cache capacity for the family; c\_inv = cost of one invalidation (all MEASURED or DOCUMENTED, in the same unit).
- **Use:** caches only key families that pay for themselves in cost or latency; remove the rest to cut staleness risk. **Limit:** survival value (E-77) can justify a cache even when this inequality fails.

## Appendix C: How Forty Equations Connect

Forty of the equations form one connected model: measured traffic and cache behaviour set database load, load sets latency and capacity, latency and recovery set availability, and partitioning and sharding change all three. A change to any input is traced along these links before any parameter is changed.

&#91;embedded content: equation dependencies · 5 clusters, 40 equations\]

| Equation | Takes its inputs from | Feeds into | The link |
| --- | --- | --- | --- |
| E-65 Database load behind cache | Measured λ\_r, λ\_w, h | E-03, E-24, E-66 | Misses plus writes are the database's real arrival rate |
| E-66 Required hit ratio | E-03 (C\_db), E-65 | E-73, cache sizing (E-68) | Capacity left after writes fixes how good the cache must be |
| E-73 Warm-up after cache loss | E-66, measured h(t) | E-48 | While warm-up exceeds capacity, reads are shed |
| E-77 Surviving cache loss | E-65, E-03 | E-38 | If the database cannot carry all reads, the cache becomes a dependency |
| E-01 Little's law | Measured λ, W | E-12, E-13 | Concurrency equals rate times time, which sizes pools |
| E-02 Utilization law | Measured U\_k, X | E-03, E-04 | Service time per resource gives μ and the bottleneck |
| E-03 Pool utilization | E-02 (μ), E-49 (λ\_dep), E-65 (λ\_db) | E-07, E-10, E-48, E-56, E-66 | Utilization sets waiting, capacity and shedding |
| E-04 Bottleneck bound | E-02 | E-03, E-10 | The slowest resource caps throughput |
| E-07 Kingman waiting | E-03 (ρ), measured c\_a, c\_s | E-11, E-12 | Waiting time becomes latency tails and connection hold time |
| E-10 Universal Scalability Law | Load tests bounded by E-04 | E-03 (ρ\_max), E-56 (C\_r) | Fitted curve gives safe utilization and shard capacity |
| E-11 Fan-out tails | E-07 (tail fraction p) | E-42, E-38 | Slow calls become bad requests against the SLO |
| E-12 Connection pool | E-01, E-07 (hold time) | E-13 | Pool per replica rolls up into the database cap |
| E-13 Connection cap | E-12, autoscaler maximum | E-38 | Exhausted connections are database unavailability |
| E-17 Scan efficiency | Query statistics | E-02, E-19 | Wasted rows raise service time and working set |
| E-19 Working set | E-17, E-52 | E-03 | Memory misses lower μ |
| E-20 Autovacuum trigger | Measured write rate | E-19, E-21 | Late cleanup bloats tables and ages transaction IDs |
| E-21 Transaction-ID limit | E-20 | E-42 | Reaching the limit stops writes and burns the whole budget |
| E-22 Effective RPO | E-25 | E-29 | Lag at failover becomes reconciliation work |
| E-23 Synchronous commit | Standby measurements, quorum q | E-41, hop budget (E-07) | Durability adds commit latency and needs replicas up |
| E-24 Archive keeps up | E-65 (λ\_w) | E-26, E-28 | Log volume decides backlog and replay time |
| E-25 Replica backlog | E-65 (λ\_w), E-62 (copy rate) | E-22, E-65 | Lag limits replica reads and sets data loss on failover |
| E-26 Disk-fill time | E-24, E-25 | E-37 | A stalled consumer becomes a primary outage |
| E-28 Restore time | E-24 (log volume), E-52 (sizes) | E-29 | Bigger data and more log mean slower restore |
| E-29 Effective RTO | E-28, E-22, E-45 (detection) | E-37 | Recovery time is the MTTR of availability |
| E-31 Restore tests | Declared risk | E-29 | Untested restores make RTO unknowable |
| E-37 Component availability | E-29 (MTTR), E-26 | E-38, E-41 | Failure and repair times give per-component availability |
| E-38 Serial availability | E-37, E-13, E-11, E-77 | E-42 | Dependencies cap what the SLO can promise |
| E-41 Quorum availability | E-37, E-23 | E-38 | Replica count and quorum decide database availability |
| E-42 Error budget | E-38, E-11, E-21 | E-43, E-62 | The SLO becomes a budget that incidents and planned work spend |
| E-43 Burn rate | E-42 | E-44 | Current failure rate against the budget |
| E-44 Alert threshold | E-43 | E-45 | Budget fractions become paging thresholds |
| E-45 Detection time | E-44 | E-29 | Alert design is the first term of RTO |
| E-48 Load shedding | E-03 (capacity), E-73 | E-49 | Overload is cut to capacity |
| E-49 Load with retries | Retry budget, E-48 | E-03 | Shed and failed requests return as retries |
| E-51 Partition unit | Maintenance measurements | E-52 | Maintenance window fixes partition size |
| E-52 Partition count | E-51, growth | E-54, E-19, E-28 | Partition sizing changes hot data and restore time |
| E-54 Planning cost | E-52 | E-07 | Too many partitions add service time to every unpruned query |
| E-56 Shard count | E-10 (C\_r), tenant usage | E-57 | Capacity per shard sets how many shards exist |
| E-57 Tenant share | E-56 | E-62 | Oversized tenants must move |
| E-62 Tenant move | E-57, E-25 (apply rate) | E-42 (freeze through E-50), E-25 | Moves spend budget and add replication load |
