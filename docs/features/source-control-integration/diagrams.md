# Source Control & CI Integration — Diagrams

## Deploy writes to Git

```mermaid
sequenceDiagram
  participant D as Deployment orchestrator
  participant S as Source-control service
  participant P as Provider adapter (GitHub/GitLab/...)
  participant G as Git host
  participant A as Argo CD (gitops-reconciliation)
  D->>S: commit change (tenant, service, env, content, idempotency key)
  S->>S: resolve repository + branch policy
  S->>P: commitAndOpenChange(key)
  P->>G: lookup by key (unknown-outcome safe)
  alt not found
    P->>G: create branch, commit, open PR/MR
  end
  G-->>P: PR/MR url, sha
  P-->>S: result
  S-->>D: sha + url (audit event via outbox)
  G-->>S: webhook (merge/push), signature verified
  S->>A: refresh bound application
```

## Connection state machine

```mermaid
stateDiagram-v2
  [*] --> ACTIVE: verified
  ACTIVE --> DEGRADED: credential/provider failures
  DEGRADED --> ACTIVE: re-verified
  ACTIVE --> SUSPENDED: operator / kill switch
  DEGRADED --> SUSPENDED
  SUSPENDED --> ACTIVE: resumed + verified
  ACTIVE --> REVOKED
  DEGRADED --> REVOKED
  SUSPENDED --> REVOKED
  REVOKED --> [*]
```

## CI run state machine

```mermaid
stateDiagram-v2
  [*] --> QUEUED
  QUEUED --> RUNNING
  QUEUED --> CANCELLED
  RUNNING --> SUCCEEDED
  RUNNING --> FAILED
  RUNNING --> CANCELLED
```
