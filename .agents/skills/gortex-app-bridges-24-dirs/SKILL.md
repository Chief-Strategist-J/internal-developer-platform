---
name: gortex-app-bridges-24-dirs
description: "Work in the app/bridges +24 dirs area — 299 symbols across 38 files (59% cohesion)"
---

# app/bridges +24 dirs

299 symbols | 38 files | 59% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/cost__catalog.bridge.go`
- `src/app/bridges/gitops__rbac.bridge.go`
- `src/app/bridges/orchestrator__imagesecurity.bridge.go`
- `src/app/bridges/orchestrator__policy.bridge.go`
- `src/app/bridges/workload__imagesecurity.bridge.go`
- `src/app/bridges/workload__policy.bridge.go`
- `src/app/bridges/workload__rbac.bridge.go`
- `src/app/bridges/workload__regime.bridge.go`
- `src/features/cost-allocation/cost-allocation.module.go`
- `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_policy_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go`
- `src/features/platform-regime/index.go`
- `src/features/platform-regime/platform-regime.module.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/domain/machines/self-service-provisioning.machine.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/domain/workflows/self-service-provisioning.saga.workflow.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | bool |
| `src/app/bridges/bridges_test.go` | input, EvaluateWorkloadCompliance, stubRegimeBridgeProvider |
| `src/app/bridges/cost__catalog.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/gitops__rbac.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/orchestrator__imagesecurity.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/orchestrator__policy.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/workload__imagesecurity.bridge.go` | disabled, SetDisabled |
| `src/app/bridges/workload__policy.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/workload__rbac.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/workload__regime.bridge.go` | disabled, SetDisabled |
| `src/features/cost-allocation/cost-allocation.module.go` | err, runID, CheckAllocationRunExists, ctx |
| `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go` | Wait, SessionID, Replicas, RepositoryID, Namespace, ... |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | ctx, CheckCallerIdentity, CheckPolicyAdmission, req, ctx, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | inspectEnvoySidecar, cs, pod |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | clusterReady, region, ctx, start, valid, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | clusterID, VerifyClusterReadiness, ctx |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | ctx, projectID, err, IsProjectIDRetired, exists |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | emergencyCommittedAndSigned, allowedKey, EvaluateSourceTrust, projectEnforcesSig, kind, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_policy_test.go` | TestEvaluateSourceTrust, err, err, err, t, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | TestGitOpsReconciliationGuardrailBlocksClusterScopedResource, err, t |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | err, err, t, err, err, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | disabled, SetDisabled |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | allowedRepos, provErr, cmd, slotViolations, slotOk, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | disabled, SetDisabled |
| `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go` | SetDisabled, disabled |
| `src/features/platform-regime/index.go` | Message, KMSKeyURI, RegimeBridgeProvider, Rule, HasEncryptedSecrets, ... |
| `src/features/platform-regime/platform-regime.module.go` | violations, err, regimeBridgeAdapter, EvaluateWorkloadCompliance, out, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | callerMTLS, hasImpersonateGrant, EvaluateDelegationScope, EvaluateImpersonation, targetTenantID, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | ctx, closure@36, jti, IsRevoked, subjectID |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | VerifyImpersonation, hasImpersonateGrant, targetProtectedAdmin, ctx, callerMTLS |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | IsRevoked, revoked, RevokeJTI, stubRevocationStore, RevokeSubject |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | IdempotencyMode, ActiveOperation, StepID, ServiceKey, Name, ... |
| `src/features/self-service-provisioning/internal/domain/machines/self-service-provisioning.machine.go` | to, ProvisioningState, ValidateTransition, from |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | viaOwningAPI, path, hasRetentionDecision, ValidateDataSafeCompensation, syncStatus, ... |
| `src/features/self-service-provisioning/internal/domain/workflows/self-service-provisioning.saga.workflow.go` | forwardPossible, BuildProvisioningSagaSteps, ResolvePointOfNoReturnAction, pastPointOfNoReturn |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | closure@88, ctx, tenantID, AcquireSagaLock, operation, ... |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | err, err, retryable, err, dag, ... |
| `src/shared/errors/application.error.go` | message, NewForbiddenError |

## Connected Communities

- **clients/cloudresource +25 dirs** (13 cross-edges)
- **app/bridges +42 dirs** (9 cross-edges)
- **gitops-reconciliation/tests +49 dirs** (7 cross-edges)
- **infrastructure/adapters +22 dirs** (7 cross-edges)
- **clients/kms +16 dirs** (5 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (3 cross-edges)
- **infrastructure/adapters +42 dirs** (2 cross-edges)
- **infrastructure/adapters +23 dirs** (2 cross-edges)
- **features/image-security · TestValidateImageProvenance_B01…** (1 cross-edges)
- **clients/gateway +13 dirs** (1 cross-edges)
- **infrastructure/adapters +16 dirs** (1 cross-edges)
- **infrastructure/adapters +3 dirs** (1 cross-edges)
- **features/image-security · TestValidatePodSlotsAdmission_D…** (1 cross-edges)
- **domain/rules +26 dirs** (1 cross-edges)
- **infrastructure/adapters +7 dirs · RunTraced** (1 cross-edges)
- **domain/rules +5 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-390")
explore(operation:"context", task:"understand app/bridges +24 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
