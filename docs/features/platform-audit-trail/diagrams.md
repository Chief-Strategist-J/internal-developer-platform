# Platform Audit Trail: Architectural & Runtime Diagrams

Runtime diagrams for `internal-developer-platform/src/features/platform-audit-trail` covering the two-stage ingestion flow (`ADR-001`), the Tier-0 ACID write (`ADR-003`), the Phase 1 hash chain and Merkle root publication (`ADR-005`) and the retention tiers. Sections 1, 2 and 4 reflect the implemented Go module (`platform-audit-trail.module.go`, including `OutboxRelayLifecycle` and `EventConsumerLifecycle` backed by `processed_events`, migration `20261214150000`); the hash-chain columns and `audit_chain_roots` table are implemented in migration `20261212100300`, while external WORM anchoring and Tier-1/2 transport remain **Planned**.

---

## 1. Ingestion Flow: Tiering, Outbox and Ledger

```mermaid
flowchart TD
    A["Platform action (mutation / auth denial / secret access)"] --> B["NormalizeAndValidate (CloudEvents-style AuditEvent, UUIDv7, UTC ns)"]
    B --> C{"Tier (rules table)"}
    C -->|"Tier-0: auth denial, secret access, break-glass, deletion"| D["AuditOutboxPort.Append joins caller tx"]
    D --> E{"Caller tx present?"}
    E -->|"No"| F["Error: fail closed, mutation not started"]
    E -->|"Yes"| G["INSERT audit_outbox in same tx as mutation"]
    G --> H{"COMMIT ok?"}
    H -->|"No"| I["Mutation and audit row both rolled back"]
    H -->|"Yes"| J["Relay tick (db.Exclusive)"]
    J --> K["INSERT audit_events ON CONFLICT DO NOTHING + set published_at"]
    C -->|"Tier-1: informational read (Planned)"| L["Async transport (deferred, ADR-006)"]
    C -->|"Tier-2: unauthenticated noise (Planned)"| M["Aggregate to counter metric above 80 percent buffer"]
```

---

## 2. Outbox and Relay Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Prod as "Producer feature (caller)"
    participant Svc as "AuditService"
    participant Out as "audit_outbox"
    participant Relay as "OutboxRelayLifecycle"
    participant Led as "audit_events"

    Prod->>Prod: "BEGIN (mutation)"
    Prod->>Svc: "RecordTier0(ctx with tx, event)"
    Svc->>Svc: "Normalize, classify Tier-0"
    Svc->>Out: "INSERT row (tenant_id, event_id, payload, headers.traceparent)"
    alt "audit insert fails"
        Svc-->>Prod: "error"
        Prod->>Prod: "ROLLBACK (mutation aborted)"
    else "ok"
        Prod->>Prod: "COMMIT (mutation + outbox row atomic)"
    end
    loop "every relay interval (config)"
        Relay->>Out: "claim batch FOR UPDATE SKIP LOCKED (under db.Exclusive)"
        Relay->>Led: "INSERT ... ON CONFLICT (tenant_id, event_id) DO NOTHING"
        Relay->>Out: "UPDATE published_at (only permitted update)"
        Relay->>Relay: "export lag = age of oldest unpublished row"
    end
    Note over Relay,Led: "Crash between insert and mark: replay hits the conflict clause, one ledger row"
```

---

## 3. Hash Chain and Merkle Structure (Planned, Phase 1)

```
TENANT CHAIN (relay assigns chain_seq; hash covers redacted canonical bytes)
│
├── event_1: chain_seq=1  prev_hash=GENESIS  event_hash=H1 = SHA256(GENESIS || canonical(e1) || nonce1)
├── event_2: chain_seq=2  prev_hash=H1       event_hash=H2 = SHA256(H1 || canonical(e2) || nonce2)
├── event_3: chain_seq=3  prev_hash=H2       event_hash=H3 = SHA256(H2 || canonical(e3) || nonce3)
└── event_4: chain_seq=4  prev_hash=H3       event_hash=H4 = SHA256(H3 || canonical(e4) || nonce4)
    └── UNIQUE (tenant_id, chain_seq): a gap or fork is a constraint failure

MERKLE ROOT (one per 60 s batch, stored in append-only merkle_roots)
│
├── root = SHA256(N12 || N34)
│   ├── N12 = SHA256(H1 || H2)
│   └── N34 = SHA256(H3 || H4)
└── publish root ──> S3 Object Lock (compliance mode) / GCS Bucket Lock
    └── verification job recomputes chain + roots ──> mismatch = tamper-detected alert
```

```mermaid
flowchart LR
    R["Relay (single writer)"] -->|"assign chain_seq, prev_hash, event_hash"| L["audit_events"]
    L -->|"60 s batch"| M["merkle_roots (append-only)"]
    M -->|"WORM lifecycle via resilient client"| W["Object Lock / Bucket Lock"]
    W --> V["Verification job"]
    L --> V
    V -->|"mismatch"| A["Tamper-detected alert"]
```

---

## 4. Immutability Guards on `audit_events`

```
audit_events (append-only ledger, FORCE RLS: SELECT + INSERT policies only)
│
├── UPDATE   ──> audit_events_no_update   (BEFORE UPDATE, row)       ──> RAISE EXCEPTION ──> ErrAppendOnly
├── DELETE   ──> audit_events_no_delete   (BEFORE DELETE, row)       ──> RAISE EXCEPTION ──> ErrAppendOnly
├── TRUNCATE ──> audit_events_no_truncate (BEFORE TRUNCATE, stmt)    ──> RAISE EXCEPTION ──> ErrAppendOnly
├── Grants   ──> svc_platform_audit_trail: SELECT, INSERT only; REVOKE UPDATE, DELETE, TRUNCATE FROM PUBLIC
└── Residual risk: owner/superuser can drop triggers ──> detected by Merkle roots in WORM (Planned, Phase 1)

audit_outbox
├── UPDATE ──> allowed only when published_at goes NULL -> non-NULL
└── DELETE / TRUNCATE ──> rejected in Phase 0
```

---

## 5. Retention Tiers (Planned, Phase 2)

```mermaid
flowchart LR
    H["Hot: PostgreSQL / Elasticsearch, 0-90 days, real-time search and SIEM"] -->|"tiering worker, day 91"| W["Warm: compressed S3 Standard, 91-365 days, Athena / BigQuery"]
    W -->|"tiering worker, day 366"| C["Cold: Glacier / GCS Archive, 1-7 years, Object Lock + Legal Hold"]
    C -->|"after 7 years"| E["Expiry (only after legal hold release)"]
```

```
RETENTION RULES
├── Hot ledger rows are never deleted: DELETE guard stays; tiering copies, expiry is by partition/archive policy (open: Q5)
├── Cold tier: WORM mode, deletion blocked at storage layer
└── Hot retention days (90) and outbox row retention need owner values (Q5)
```
