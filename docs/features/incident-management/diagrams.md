# Incident Management — Diagrams (Phase 0)

## Ingestion, correlation and paging
```mermaid
sequenceDiagram
    participant AM as Alertmanager
    participant API as Webhook handler
    participant DB as Postgres
    participant W as Worker
    participant P as PagerDuty / Opsgenie
    AM->>API: POST /webhooks/alertmanager/v1 (Bearer)
    API->>DB: insert webhook_inbox
    API-->>AM: 202
    W->>DB: lock delivery, lock fingerprint
    W->>DB: open or absorb incident, timeline, mark processed (one tx)
    W->>DB: claim due incidents (lease)
    W->>P: trigger / create alert (dedup key)
    W->>DB: record page, schedule next tier
```

## Incident states
```mermaid
stateDiagram-v2
    [*] --> declared
    declared --> on_call_paged: page
    on_call_paged --> on_call_paged: next tier
    declared --> acknowledged: acknowledge
    on_call_paged --> acknowledged: acknowledge
    declared --> resolved: resolve
    on_call_paged --> resolved: resolve
    acknowledged --> resolved: resolve
    resolved --> [*]
```

## Data
```mermaid
erDiagram
    incidents ||--o{ incident_timeline : records
    webhook_inbox }o--o{ incidents : "processed into"
```
