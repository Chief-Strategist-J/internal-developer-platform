# Cost Allocation: Cross-Feature Billing Bridge & Schema Diagrams

> Documents the `tenant_billing_accounts` durability migration (`20261207152500`, Issue `#138`) and fail-closed cross-feature `EnvCostBridge` architecture (`src/app/bridges/env__cost.bridge.go`).

---

## 1. Cross-Feature Billing Account Resolution Sequence (`EnvCostBridge`)

```mermaid
sequenceDiagram
    autonumber
    participant EnvSvc as "EnvironmentRegistryService"
    participant Bridge as "EnvCostBridge (src/app/bridges/env__cost.bridge.go)"
    participant Span as "OTel Span + Kill Switch + 2s Timeout"
    participant CostMod as "CostAllocation CostBridgeProvider"
    participant PG as "PostgreSQL (cost_allocation.tenant_billing_accounts)"

    EnvSvc->>Bridge: "ResolveTenantBillingAccount(ctx, tenantID)"
    Bridge->>Span: "Check disabled.Load() & provider != nil (Fail-Closed)"
    alt "Bridge Disabled or Provider Nil"
        Span-->>EnvSvc: "Error -> Quarantine Env ADOPTION_BLOCKED (tenant_billing_lookup_failed)"
    else "Bridge Healthy"
        Span->>CostMod: "ResolveTenantBillingAccount(hopCtx 2s deadline, tenantID)"
        CostMod->>PG: "SELECT billing_account_id FROM cost_allocation.tenant_billing_accounts WHERE tenant_id=$1 AND status='ACTIVE'"
        alt "Found Active Billing Account"
            PG-->>EnvSvc: "billing_account_id"
        else "Not Found / DB Unavailable"
            PG-->>EnvSvc: "Error -> Quarantine ADOPTION_BLOCKED (tenant_billing_account_missing)"
        end
    end
```

---

## 2. `cost_allocation.tenant_billing_accounts` Relational & RLS Contract

```mermaid
erDiagram
    tenant_billing_accounts {
        varchar tenant_id PK "Composite PK (tenant_id, id) + UNIQUE (tenant_id)"
        varchar id PK
        varchar billing_account_id "Non-empty trimmed GCP billing account"
        char currency "3 uppercase ISO code DEFAULT USD"
        varchar status "ACTIVE | SUSPENDED"
        bigint version
        timestamptz created_at
        timestamptz updated_at
    }
```
