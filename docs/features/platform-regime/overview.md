# Platform Regime — Jurisdiction & Regulatory Compliance Gate

## Purpose & Scope

`platform-regime` stores and enforces tenant-scoped regulatory, data-residency, and KMS key-custody policies (`platform_regime.platform_regime_policies`) so workloads cannot be provisioned or deployed in violation of jurisdiction rules.

## Core Business Flow

1. **Policy Registration & Lookup:**
   - Exposes REST endpoints (`POST /api/v1/regimes`, `GET /api/v1/regimes/active`, etc.) protected by `RBACMiddleware` (`authz`) and `VerifyPrincipalMatch`.
   - Persists temporal, tenant-scoped regime policies in `platform_regime.platform_regime_policies` (`jurisdiction` normalized `upper_trim`, `kms_key_custody_mode`, residency/sovereignty constraints).
2. **Workload Compliance Evaluation (`EvaluateWorkloadCompliance`):**
   - Exposed via `RegimeBridgeProvider` to `kubernetes-workload-provisioning` and `deployment-orchestrator` (`OrchestratorEcosystemBridge`).
   - Evaluates whether a workload's target region, KMS custody mode, and tenant regime allow deployment.
   - Returns a structured compliance decision (`Allowed` / `BlockReason`) before any Kubernetes resources are applied.

## Key Invariants

- **Fail-Closed Authorization:** Route access requires `authz` capability; unauthenticated or cross-tenant requests are rejected.
- **Temporal History:** Regime policies preserve temporal history (`history: temporal`) so historical compliance decisions remain auditable.
- **Strict Tenant Isolation:** Every policy row is tenant-scoped (`tenant_id`) and normalized (`jurisdiction` uppercase trimmed).
