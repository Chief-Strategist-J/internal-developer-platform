---
name: gortex-app-bridges-46-dirs
description: "Work in the app/bridges +46 dirs area — 809 symbols across 84 files (47% cohesion)"
---

# app/bridges +46 dirs

809 symbols | 84 files | 47% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/cost__catalog.bridge.go`
- `src/app/bridges/env__cost.bridge.go`
- `src/app/bridges/gitops__rbac.bridge.go`
- `src/app/bridges/orchestrator__imagesecurity.bridge.go`
- `src/app/bridges/orchestrator__policy.bridge.go`
- `src/app/bridges/rollback_bridge_test.go`
- `src/app/bridges/workload__imagesecurity.bridge.go`
- `src/app/bridges/workload__regime.bridge.go`
- `src/features/automated-rollback/internal/domain/rules/automated-rollback.rules.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/controlplane.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/fake_controlplane.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/memory_settings_outbox.adapter.go`
- `src/features/automated-rollback/internal/service/automated-rollback.service.go`
- `src/features/automated-rollback/tests/automated_rollback_controlplane_test.go`
- `src/features/automated-rollback/tests/automated_rollback_postgres_rls_test.go`
- `src/features/automated-rollback/tests/automated_rollback_test.go`
- `src/features/cost-allocation/cost-allocation.module.go`
- `src/features/cost-allocation/tests/cost-allocation_constraints_test.go`
- `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go`
- `src/features/deployment-strategies/deployment-strategies.module.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/tests/environment_management_pending_fixes_test.go`
- `src/features/environment-management/tests/environment_management_test_doubles_test.go`
- `src/features/environment-management/tests/environment_registry_test.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.schema.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_policy_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_schema_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_secret_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go`
- `src/features/health-checks/internal/service/health-checks.service.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.generate.rules.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.engine.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/domain/machines/self-service-provisioning.machine.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/domain/workflows/self-service-provisioning.saga.workflow.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go`
- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go`
- `src/features/service-templates/tests/service_templates_constraints_test.go`
- `src/features/service-templates/tests/service_templates_rest_test.go`
- `src/infra/clients/argocd/client.go`
- `src/infra/clients/argocd/types.go`
- `src/infra/clients/cloudresource/manifest_generator.go`
- `src/infra/middleware/api_contract_v2_test.go`
- `src/infra/observability/tracer.go`
- `src/shared/errors/application.error.go`
- `src/shared/kernel/capabilities/authz/authz.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | error, bool |
| `src/app/bridges/cost__catalog.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/env__cost.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/gitops__rbac.bridge.go` | disabled, SetDisabled |
| `src/app/bridges/orchestrator__imagesecurity.bridge.go` | disabled, SetDisabled |
| `src/app/bridges/orchestrator__policy.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/rollback_bridge_test.go` | CheckReleaseAllowed |
| `src/app/bridges/workload__imagesecurity.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/workload__regime.bridge.go` | SetDisabled, disabled |
| `src/features/automated-rollback/internal/domain/rules/automated-rollback.rules.go` | CanRollbackPostPromotion, in, fastTrack, policy |
| `src/features/automated-rollback/internal/infrastructure/adapters/controlplane.adapter.go` | VerifyRevisionSynced, VerifyCanaryRPSZero, closure@92, ctx, closure@80, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/fake_controlplane.adapter.go` | VerifyRevisionSynced, closure@59, closure@47, VerifyCanaryRPSZero, ctx, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/memory_settings_outbox.adapter.go` | maxAttempts, rec, RecordOutboxFailure, i |
| `src/features/automated-rollback/internal/service/automated-rollback.service.go` | ctx, closure@330, checkPostPromotionRule, err, ctx, ... |
| `src/features/automated-rollback/tests/automated_rollback_controlplane_test.go` | cases, TestArgoCDConvergenceRequiresSyncedRevisionAndHealth, tc, tc, closure@60, ... |
| `src/features/automated-rollback/tests/automated_rollback_postgres_rls_test.go` | pqErr, isPrivilegeViolation, err |
| `src/features/automated-rollback/tests/automated_rollback_test.go` | VerifyCanaryRPSZero, failingDrainSignals |
| `src/features/cost-allocation/cost-allocation.module.go` | CheckAllocationRunExists, runID, err, ctx |
| `src/features/cost-allocation/tests/cost-allocation_constraints_test.go` | ok, isPrivilegeError, err, pqErr |
| `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go` | DelegatingSubject, Wait, TenantID, SessionID, Strategy, ... |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | closure@127, target, ctx, fn, CheckPolicyAdmission, ... |
| `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go` | stubEcosystem, EvaluatePreDeployGovernance, EvaluatePostDeployGovernance |
| `src/features/deployment-strategies/deployment-strategies.module.go` | ctx, CheckRolloutPlanExists, err, tenantID, plan, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | cs, pod, inspectEnvoySidecar |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | err, SetForcedError |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | SetForcedError, err |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | err, SetForcedError |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | err, SetForcedError |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | synced, start, latency, clusterReady, verified, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | clusterID, ctx, VerifyClusterReadiness |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | executeProbeChecks, allReady, probes, plan, probes, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | SetDisabled, disabled |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | ctx, err, exists, IsProjectIDRetired, projectID |
| `src/features/environment-management/tests/environment_management_pending_fixes_test.go` | VerifyArtifactForPromotion |
| `src/features/environment-management/tests/environment_management_test_doubles_test.go` | CheckDryRunViolations, flow |
| `src/features/environment-management/tests/environment_registry_test.go` | Check, stubAuthorizer, VerifyDelegationScope, actions, VerifyImpersonation |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.schema.go` | ValidateSyncCommand, cmd |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | LastKnownGoodRevision, Reconciliation, ProjectEnforcesSig, ID, Mechanism, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | hasPlaintextData, pluginInjectsValues, allowedKey, projectEnforcesSig, roleReviewed, ... |
| `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go` | WorkflowExecution, hasFailures, Steps, DetermineFinalHealth |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | finalPhase, argoCD, err, manifests, fn, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | b, cmd, BenchmarkValidateSyncCommand, i |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_policy_test.go` | err, TestEvaluateSourceTrust, t, err, TestShouldRetryFailedSHA, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | prune, appName, revision, TriggerSync, dryRun, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go` | t, TestCanInitiateSync |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | err, TestGitOpsReconciliationGuardrailBlocksClusterScopedResource, t |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_schema_test.go` | invalidAppName, err, TestValidateSyncCommand, t, emptyTenant, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_secret_test.go` | TestEvaluateSecretInGitOpsPath, t, blockedPlugin, blockedPlaintext, allowed |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | appName, TestTenantGuardrailsPreventClusterScopedObjects, err, prune, dryRun, ... |
| `src/features/health-checks/internal/service/health-checks.service.go` | closure@51, res, CheckReadiness, ctx, CheckLiveness, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | disabled, SetDisabled |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | disabled, SetDisabled |
| `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go` | disabled, SetDisabled |
| `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go` | SetDisabled, disabled |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.generate.rules.go` | err, ScanFailure |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.engine.adapter.go` | run, Verify |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | closure@218, closure@221, critical, critical, cmd, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | ns, name, ObserveWorkloadReadiness, ctx, desired |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | hasImpersonateGrant, isTenantDelegation, EvaluateImpersonation, targetProtectedAdmin, tokenTenantID, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | ctx, ctx, err, payload, resp, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | closure@36, ctx, jti, subjectID, IsRevoked |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go` | err, ctx, ttl, ttl, leaseKey, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | OIDCIntrospectorPort |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | ctx, callerMTLS, VerifyImpersonation, hasImpersonateGrant, targetProtectedAdmin |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | queueLatency, subjectID, introspectFn, closure@1052, rawToken, ... |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | stubRevocationStore, revoked, RevokeJTI, IsRevoked, RevokeSubject |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | PastPointOfNoReturn, SagaStepSpec, Name, StepID, Compensation, ... |
| `src/features/self-service-provisioning/internal/domain/machines/self-service-provisioning.machine.go` | from, ProvisioningState, to, ValidateTransition |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | markers, syncStatus, marker, BuildTeardownDAGOrder, principalID, ... |
| `src/features/self-service-provisioning/internal/domain/workflows/self-service-provisioning.saga.workflow.go` | forwardPossible, ResolvePointOfNoReturnAction, BuildProvisioningSagaSteps, pastPointOfNoReturn |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | dnsName, closure@79, HasRetentionDecision, closure@61, tenantID, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go` | tenantID, ListIntents, ctx, limit, closure@59 |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go` | resourceID, IsDNSInCooldown, ctx, ctx, dnsName, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | limit, closure@84, tenantID, ListIntents, ctx |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | act, t, dag, err, err, ... |
| `src/features/service-templates/tests/service_templates_constraints_test.go` | kind, pe, err, isPortKindErr |
| `src/features/service-templates/tests/service_templates_rest_test.go` | VerifyDelegationScope, tenant, AuthenticateAndAuthorizeHTTP, Check, stubAuthorizer, ... |
| `src/infra/clients/argocd/client.go` | payload, appName, err, idempotencyKey, revision, ... |
| `src/infra/clients/argocd/types.go` | Revision, Strategy, DryRun, SyncRequestPayload, Prune |
| `src/infra/clients/cloudresource/manifest_generator.go` | ValidateIAMRole, role |
| `src/infra/middleware/api_contract_v2_test.go` | Check |
| `src/infra/observability/tracer.go` | err, val, attrs, ctx, fn, ... |
| `src/shared/errors/application.error.go` | appErr, err, IsConflictError, IsDownstreamUnavailableError, appErr, ... |
| `src/shared/kernel/capabilities/authz/authz.go` | Decision, Authorizer |

## Connected Communities

- **infrastructure/adapters +23 dirs** (21 cross-edges)
- **infrastructure/adapters +41 dirs** (21 cross-edges)
- **infrastructure/adapters +59 dirs** (13 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (12 cross-edges)
- **infrastructure/adapters +26 dirs** (12 cross-edges)
- **internal/contracts +15 dirs** (9 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (9 cross-edges)
- **infrastructure/adapters +68 dirs** (7 cross-edges)
- **automated-rollback/tests +38 dirs** (7 cross-edges)
- **internal/contracts +23 dirs** (6 cross-edges)
- **environment-management/tests +28 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (6 cross-edges)
- **infra/observability +27 dirs** (6 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (6 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (5 cross-edges)
- **infrastructure/adapters +7 dirs** (4 cross-edges)
- **infra/db +7 dirs** (4 cross-edges)
- **features/gitops-reconciliation · TestTransitionSyncStateValidFlow** (4 cross-edges)
- **infrastructure/adapters +39 dirs** (3 cross-edges)
- **rest/v1 +14 dirs** (3 cross-edges)
- **infrastructure/lifecycle +9 dirs** (2 cross-edges)
- **infrastructure/adapters +8 dirs** (2 cross-edges)
- **infra/middleware +32 dirs** (2 cross-edges)
- **infrastructure/adapters +33 dirs** (2 cross-edges)
- **internal/contracts +8 dirs** (2 cross-edges)
- **rest/v1 +4 dirs · writeRegistryErr** (1 cross-edges)
- **features/gitops-reconciliation · EvaluateSyncWindow** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateKMSKeyCustody** (1 cross-edges)
- **infrastructure/adapters +16 dirs · NewHTTPClient** (1 cross-edges)
- **features/kubernetes-workload-provisioning · ValidateKubernetesAPIVersions** (1 cross-edges)
- **internal/service +11 dirs** (1 cross-edges)
- **automated-rollback/tests +8 dirs** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateCostAndChargebackLa…** (1 cross-edges)
- **health-checks/internal** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (1 cross-edges)
- **features/automated-rollback · TestPrometheusPeerAdapter_Parse…** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateMeshSecurity_Produc…** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateMeshCRDCompatibilit…** (1 cross-edges)
- **clients/argocd** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateSecretVolumeMounts_…** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-497")
explore(operation:"context", task:"understand app/bridges +46 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
