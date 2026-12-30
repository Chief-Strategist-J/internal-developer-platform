# Server Deployment (`server-deployment`): Architectural & Runtime Diagrams

> Documents the `server-deployment` module architecture, SSH trust-on-confirm handshake, and release lifecycle.

---

## 1. Component & Bridge Architecture

```mermaid
flowchart LR
    UI["Portal UI / API Client"] --> Router["Router (RBAC + Idempotency)"]
    Router --> Svc["Service + Async Pipeline"]
    Svc --> Rules["Allow-List Rules & Shell Quoting"]
    Svc --> Store["PostgresStore (svc_server_deployment)"]
    Svc --> SSH["SSHAdapter (DialAllowed + FixedHostKey)"]
    Svc --> Keys["ServerDeploymentKeys Bridge"]
    Svc --> Source["ServerDeploymentSource Bridge"]
    Keys --> Secrets["secrets-management"]
    Source --> SCM["source-control-integration"]
    Store --> DB[("server_deployment schema (FORCE RLS)")]
    Svc --> Relay["OutboxRelay (when Broker != nil)"]
    Relay --> DB
    SSH --> Host["Customer Linux Server (Docker + Nginx)"]
```

---

## 2. Asynchronous Release Deployment Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Client as "API Client / UI"
    participant API as "Router + Service"
    participant DB as "PostgresStore"
    participant Pipe as "pipeline.deploy (goroutine)"
    participant SCM as "source-control-integration"
    participant Sec as "secrets-management"
    participant Host as "Customer Server (SSH)"

    Client->>API: "POST /api/v1/server-deployment/apps/{id}/deploy"
    API->>DB: "InsertRelease (DEPLOYING) + outbox_events"
    API-->>Client: "202 Accepted (Release DEPLOYING)"

    Pipe->>Sec: "Read private key (zeroized after dial)"
    Pipe->>Host: "Dial SSH (DialAllowed + FixedHostKey)"
    Pipe->>SCM: "DownloadSourceArchive (40-char commitSHA)"
    SCM-->>Pipe: "tar.gz archive"
    Pipe->>Host: "tar -xzf -> docker build -> rm -rf temp dir"
    Pipe->>Host: "docker run -p 127.0.0.1::{containerPort}"
    Pipe->>Host: "Wait startup_check_seconds -> docker inspect"
    alt "Build, Start, or Nginx Fails"
        Pipe->>Host: "restoreSite + docker rm -f candidate"
        Pipe->>DB: "FailRelease (FAILED + outbox_events)"
    else "Container Healthy & Nginx Reloaded"
        Pipe->>Host: "tee idp-{appId}.conf -> nginx -t -> nginx -s reload"
        Pipe->>DB: "Promote (LIVE + SUPERSEDED old + outbox_events)"
        Pipe->>Host: "docker rm -f previous container"
    end
```

---

## 3. Release State Machine

```mermaid
stateDiagram-v2
    [*] --> DEPLOYING: "CreateApp / Deploy / Rollback"
    DEPLOYING --> LIVE: "Container healthy, nginx reloaded, Promote committed"
    DEPLOYING --> FAILED: "SSH / build / startup / nginx / expireStale failure"
    LIVE --> SUPERSEDED: "New release promoted for same app"
    SUPERSEDED --> [*]: "Eligible target for Rollback (reuse_image=true)"
```
