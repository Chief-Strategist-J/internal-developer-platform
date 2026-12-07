# Identity Integration: Architectural & Runtime Diagrams

> Documents OIDC callback + JWKS verification, SCIM/SSF ingress, `directoryReconciliationLifecycle`, and cross-feature identity bridges (`2026-12-07`).

---

## 1. OIDC Callback & JWKS Verification Flow

```mermaid
sequenceDiagram
    autonumber
    participant Client as "Browser / OIDC Relying Client"
    participant Chain as "ContractChain (http_chain.middleware.go)"
    participant Hdl as "IdentityHandler.HandleOIDCCallback"
    participant Svc as "IdentityService"
    participant IdP as "HTTPIdentityClientsAdapter (resilience.NewHTTPClient)"
    participant PG as "PostgresRepositoryAdapter"

    Client->>Chain: "GET /api/v1/identity/oidc/callback?code=...&state=..."
    Chain->>Hdl: "HandleOIDCCallback"
    Hdl->>Svc: "consumeCallbackState(ctx, req, now)"
    Svc->>PG: "Load & Consume State Nonce (Replay Check)"
    PG-->>Svc: "Validated Issuer + PKCE Verifier"
    Svc->>IdP: "Exchange Auth Code for ID Token & Refresh JWKS"
    IdP-->>Svc: "Signed OIDC JWT + JWKS Public Key"
    Svc->>Svc: "verifyRawIDToken -> Mint Session"
    Svc->>PG: "Persist Federated Session"
    PG-->>Client: "200 OK Session Claims"
```

---

## 2. Runtime Call Stack & Cross-Feature Identity Bridges

```mermaid
flowchart TD
    REQ["HTTP Requests (/oidc/*, /scim/users, /sessions/*, /ssf/events)"] --> CC["ContractChain (MaxBytesReader / 415 / RateLimit)"]
    CC --> MW["RBAC + Idempotency (For /sessions/* & /scim/* Mutations)"]
    MW --> HDL["IdentityHandler"]
    HDL --> SVC["IdentityService"]
    SVC --> PG["PostgresRepositoryAdapter (PostgreSQL)"]
    SVC --> IDP["HTTPIdentityClientsAdapter (BlockRedirects=true)"]

    LIFE["directoryReconciliationLifecycle.Start"] --> LCH["instrument.Launch (Panic-Safe Trace Context)"]
    LCH --> SVC

    BR1["identity__rbac.bridge.go"] --> BP["identityBridgeProvider (index.go)"]
    BR2["orchestrator__identity.bridge.go"] --> BP
    BR3["workload__identity.bridge.go"] --> BP
    BP --> SVC
```
