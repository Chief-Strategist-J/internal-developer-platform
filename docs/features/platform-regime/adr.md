# Architecture Decision Records (ADRs) — `platform-regime`

---

## ADR-001: Sovereign Tenant Regime Policy Registry & Cross-Feature Compliance Bridge

- **Status:** Accepted
- **Context:** Workloads deployed across sovereign or regulated tenants (e.g., `US_FEDRAMP_MODERATE`) must satisfy strict retention (`AuditRetentionDays`), encryption custody (`KMSKeyCustodyMode`, `KMSKeyURI`), data residency regions, and disaster recovery RTO/RPO floors before admission or workload provisioning completes.
- **Decision:**
  1. Model active tenant compliance baselines (`PlatformRegimePolicyRecord`, defaulting to `DefaultBaselinePolicyConfig` when configured) inside `PlatformRegimeService` (`platform-regime.service.go`).
  2. Persist tenant regime policies in `platform_regime.platform_regime_policies` via `PostgresPlatformRegimeRepositoryAdapter` behind repository ports.
  3. Expose only `PlatformRegimeModule`, `BuildModule`, `DefaultBaselinePolicyConfig`, and `RegimeBridgeProvider.EvaluateWorkloadCompliance` in [`index.go`](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/src/features/platform-regime/index.go) for consumption by `kubernetes-workload-provisioning` through `src/app/bridges/workload__regime.bridge.go`.
- **Consequences:** Workload admission enforces regulatory encryption and audit-retention baselines via a clean hexagonal boundary without duplicating compliance rules across features.

---

## ADR-002: Context Entity Parity, Principal Verification, & Strict Size Hardening

- **Status:** Accepted (`2026-12-07`, Issues `#130`, `#134`, Commits `da816c0`, `b28f9b1`)
- **Context:** Data Contract v2.0 (`DC-10`/`DC-11`/`DC-12`) required complete `context.yml` entity definitions for `platform_regime.platform_regime_policies`, alongside handler `VerifyPrincipalMatch`, typed request payloads, and `<=30L`/`<=5p` compliance.
- **Decision:**
  1. Populate `src/features/platform-regime/context.yml` entities (`platform_regime_policies`, `platform_regime` schema, `svc_platform_regime` role) (`da816c0`).
  2. Enforce `RBACMiddleware` + `IdempotencyMiddleware` on regime policy mutations (`PlatformRegimeRouter.RegisterRoutes`), strict typed request binding, and `<=30L`/`<=5p` helpers (`b28f9b1`).
- **Consequences:** All regime policy mutations are tenant-verified, idempotent, schema-locked, and contract-compliant.

---

## Appendix A: Runtime Call Stacks

### A.1 Regime Policy Registration & Active Policy Lookup Stack (`/api/v1/regimes`)

```text
main() [src/main.go]
 └─► ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
      └─► PlatformRegimeRouter.RegisterRoutes(mux) [platform-regime.router.go]
           ├─► RBACMiddleware.RequirePermission(...) -> [POST] IdempotencyMiddleware.WrapRequired(constants.EndpointRegimes, ...)
           └─► PlatformRegimeHandler.RegisterRegimePolicy / GetActiveRegimePolicy [platform-regime.rest.handler.go]
                └─► PlatformRegimeService.RegisterRegimePolicy / GetActiveRegimePolicy [platform-regime.service.go]
                     └─► PostgresPlatformRegimeRepositoryAdapter [platform-regime.postgres.repository.adapter.go]
                          └─► platform_regime.platform_regime_policies (PostgreSQL + RLS)
```

### A.2 Workload Compliance Evaluation Bridge Stack (`workload__regime.bridge.go`)

```text
WorkloadProvisioningService.evaluateAdmission [kubernetes-workload-provisioning]
 └─► WorkloadRegimeBridge [src/app/bridges/workload__regime.bridge.go]
      └─► PlatformRegimeModule.BridgeProvider() [regimeBridgeAdapter]
           └─► PlatformRegimeService.EvaluateWorkloadCompliance(ctx, tenantID, input)
                ├─► GetActiveRegimePolicy(ctx, tenantID)
                └─► Check AuditRetentionDays, HasEncryptedSecrets, KMSKeyURI -> returns (bool, []ComplianceViolation, error)
```
