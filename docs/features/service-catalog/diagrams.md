# Service Catalog: Architectural & Runtime Diagrams

> Documents the `service-catalog` ingress call stack, principal verification, and `CostCatalogBridge` cross-feature integration (`2026-12-07`).

---

## 1. HTTP Service Registration & Principal Verification Flow

```mermaid
sequenceDiagram
    autonumber
    participant Client as "API Client"
    participant Chain as "ContractChain (http_chain.middleware.go)"
    participant RBAC as "RBACMiddleware (ResourceServiceCatalog:Write)"
    participant Idem as "IdempotencyMiddleware (PostgresIdempotencyStore)"
    participant Hdl as "ServiceCatalogHandler.RegisterService"
    participant Svc as "ServiceCatalogService"
    participant PG as "PostgresServiceCatalogAdapter"

    Client->>Chain: "POST /api/v1/services (JSON + Idempotency-Key)"
    Chain->>RBAC: "Validate Content-Type 415 & Rate Limits"
    RBAC->>Idem: "Verify JWT & Tenant Action Permission"
    Idem->>Hdl: "Acquire Idempotency Lease"
    Hdl->>Hdl: "DecodeStrictJSON -> VerifyPrincipalMatch(r, input.TenantID)"
    alt "Tenant Mismatch"
        Hdl-->>Client: "403 FORBIDDEN"
    else "Authorized Tenant"
        Hdl->>Svc: "RegisterService(ctx, input)"
        Svc->>PG: "Persist ServiceDescriptor (RLS Tenant Scope)"
        PG-->>Client: "201 Created"
    end
```

---

## 2. Cross-Feature Bridge Dependency & Bridge Lookup (`X-03`)

```mermaid
flowchart LR
    CA["CostAllocationService"] -->|"CatalogLabelBridge"| BR["CostCatalogBridge (src/app/bridges/cost__catalog.bridge.go)"]
    BR -->|"GetServiceOwner (2s Hop Timeout + Kill Switch)"| IDX["ServiceCatalogModule.BridgeProvider (index.go)"]
    IDX --> SVC["ServiceCatalogService.GetService"]
    SVC --> DB["PostgresServiceCatalogAdapter (service_catalog Schema)"]
```

---

## 3. Service Lifecycle State Machine

```mermaid
stateDiagram-v2
    [*] --> REGISTERED: "RegisterService (Valid Owner & Tenant)"
    REGISTERED --> ACTIVE: "Activate / Production Ready"
    ACTIVE --> DEPRECATED: "Mark Deprecated"
    DEPRECATED --> RETIRED: "Decommission Complete"
```
