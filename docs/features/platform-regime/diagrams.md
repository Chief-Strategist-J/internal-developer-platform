# Platform Regime: Architectural & Runtime Diagrams

> Documents tenant regime policy registration, workload compliance evaluation over `workload__regime.bridge.go`, and persistence boundaries (`2026-12-07`).

---

## 1. Cross-Feature Workload Regime Compliance Evaluation

```mermaid
sequenceDiagram
    autonumber
    participant WP as "WorkloadProvisioningService"
    participant Bridge as "WorkloadRegimeBridge (workload__regime.bridge.go)"
    participant Mod as "PlatformRegimeModule (regimeBridgeAdapter)"
    participant Svc as "PlatformRegimeService"
    participant PG as "PostgresPlatformRegimeRepositoryAdapter"

    WP->>Bridge: "EvaluateWorkloadCompliance(ctx, tenantID, input)"
    Bridge->>Mod: "EvaluateWorkloadCompliance(hopCtx, tenantID, evalInput)"
    Mod->>Svc: "GetActiveRegimePolicy(ctx, tenantID)"
    Svc->>PG: "Load Active platform_regime_policies (Tenant RLS)"
    PG-->>Svc: "PlatformRegimePolicyRecord (Custody, Retention, Regions)"
    Svc->>Svc: "Validate HasEncryptedSecrets, KMSKeyURI, AuditRetentionDays"
    alt "Non-Compliant"
        Svc-->>WP: "false, []ComplianceViolation -> Block Workload Admission"
    else "Compliant"
        Svc-->>WP: "true, nil"
    end
```

---

## 2. HTTP Regime Management Call Stack

```mermaid
flowchart TD
    REQ["HTTP /api/v1/regimes & /api/v1/regimes/active"] --> CC["ContractChain (415 / 406 / Rate Limit)"]
    CC --> RBAC["RBACMiddleware.RequirePermission"]
    RBAC --> SPLIT{"POST vs GET"}
    SPLIT -->|"POST"| IDEM["IdempotencyMiddleware.WrapRequired -> PostgresIdempotencyStore"]
    IDEM --> REG["PlatformRegimeHandler.RegisterRegimePolicy"]
    SPLIT -->|"GET"| GET["PlatformRegimeHandler.GetActiveRegimePolicy"]
    REG --> SVC["PlatformRegimeService.RegisterRegimePolicy"]
    GET --> SVC2["PlatformRegimeService.GetActiveRegimePolicy"]
    SVC --> DB["PostgresPlatformRegimeRepositoryAdapter (platform_regime_policies)"]
    SVC2 --> DB
```
