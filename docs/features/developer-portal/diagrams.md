# Developer Portal: Architectural & Runtime Diagrams

Target architecture diagrams for `developer-portal` grounded in [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/developer-portal/business-logic.md).

> [!NOTE]
> Open architectural choices (`D-PORTAL`, `D-TPL`, `D-SCM`, `D-IDP-ROLE`, `B-1`) shape vendor adapters; these diagrams illustrate the invariant security boundaries (`PP-1`..`PP-8`).

---

## 1. Self-Service Action Request, Step-Up, Token Exchange & Owning-API Execution

```mermaid
sequenceDiagram
    autonumber
    participant User as "Developer Browser"
    participant Portal as "Developer Portal UI/BFF"
    participant IdP as "Enterprise IdP (OIDC + PKCE)"
    participant Broker as "Portal Action Broker"
    participant TargetAPI as "Owning Platform API (Workload / Rollback API)"
    participant PDP as "Owning API PDP"
    participant Audit as "Locked Audit Sink"

    User->>Portal: "Sign in (OIDC + PKCE, exact allowedDomain match)"
    Portal->>IdP: "Validate user exists in IdP-synced catalog (no guest)"
    IdP-->>Portal: "Short-lived portal session token"

    User->>Portal: "Trigger SENSITIVE/DESTRUCTIVE Action (Idempotency-Key)"
    Portal->>User: "Require fresh Step-Up Auth + typed resource confirmation (prod)"
    User-->>Broker: "Action + Fresh Step-Up Assertion"
    Broker->>IdP: "RFC 8693 Token Exchange (audience-restricted downstream token)"
    Broker->>Audit: "Write intent event (actor, reason, ticket, audience) [fail-closed]"
    Broker->>TargetAPI: "Forward request with User Exchanged Token (no shared proxy creds)"
    TargetAPI->>PDP: "Re-authorize actor for target tenant & action (PI-B02)"
    PDP-->>TargetAPI: "Allow (or Deny -> Portal shows drift alert)"
    TargetAPI-->>Portal: "202 Accepted + Operation ID (GitOps signed PR, not live patch)"
    Portal-->>User: "Display authoritative status polled from TargetAPI (PI-E04)"
```

---

## 2. Trust Boundaries: Portal Runtime vs CI Docs vs Owning Control Plane

```mermaid
flowchart TD
    Dev["Engineer (Browser / WS)"] --> OriginCheck{"Exact Origin Allowlist + Token Auth (PI-F01/F02)?"}
    OriginCheck -- "No" --> RejectWS["Reject Handshake / Close Stream"]
    OriginCheck -- "Yes" --> PortalCore["Developer Portal (Zero Cluster/Cloud Write IAM)"]

    PortalCore --> Catalog["Catalog (Users/Groups from IdP only; Dual-Approved spec.owner)"]
    PortalCore --> ActionBroker["Action Broker (Step-Up + Idempotency + Audience Exchange)"]
    PortalCore --> Day2["Day-2 Views (Per-Entity AuthZ + PII/Log Redaction)"]

    ActionBroker --> WorkloadAPI["Owning APIs (Workload / Rollback / GitOps)"]
    GitRepo["Service Repo Markdown"] --> SandboxDocs["Credential-Free CI Docs Build (No Hooks/Symlinks)"]
    SandboxDocs --> DocStorage["Static Docs Store (Strict CSP + Per-Entity Read AuthZ)"]
    Day2 --> DocStorage
```
