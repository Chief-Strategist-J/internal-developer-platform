---
name: gortex-app-bridges-29-dirs
description: "Work in the app/bridges +29 dirs area — 905 symbols across 42 files (82% cohesion)"
---

# app/bridges +29 dirs

905 symbols | 42 files | 82% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/identity__rbac.bridge.go`
- `src/app/bridges/orchestrator__identity.bridge.go`
- `src/app/bridges/workload__identity.bridge.go`
- `src/features/autoscaling/tests/autoscaling_rest_test.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/cost-allocation/tests/cost-allocation_rest_test.go`
- `src/features/deployment-orchestrator/deployment-orchestrator.module.go`
- `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.router.go`
- `src/features/disaster-recovery/tests/disaster_recovery_api_test.go`
- `src/features/environment-management/environment-management.module.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go`
- `src/features/environment-management/tests/environment_management_test.go`
- `src/features/environment-management/tests/environment_registry_test.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.router.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_e2e_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go`
- `src/features/identity-integration/internal/contracts/identity-integration.types.go`
- `src/features/identity-integration/tests/identity_integration_golden_spans_test.go`
- `src/features/identity-integration/tests/identity_integration_test.go`
- `src/features/image-security/image-security.module.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/image-security/tests/image_security_full_test.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.governance.port.go`
- `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go`
- `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go`
- `src/features/policy-as-code/internal/api/rest/v1/policy_as_code_handler_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go`
- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go`
- `src/infra/config/config.go`
- `src/infra/middleware/idempotency.middleware.go`
- `src/infra/middleware/idempotency_meta_test.go`
- `src/infra/observability/instrument/depth.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | NewReader, bytes, httptest, NewRecorder, GenerateKey, ... |
| `src/app/bridges/bridges_test.go` | res, wErr, rev, ciBody, delReq, ... |
| `src/app/bridges/identity__rbac.bridge.go` | disabled, SetDisabled |
| `src/app/bridges/orchestrator__identity.bridge.go` | hopTimeout, SetDisabled, disabled, OrchestratorIdentityBridge, provider, ... |
| `src/app/bridges/workload__identity.bridge.go` | SetDisabled, provider, hopTimeout, provider, WorkloadIdentityBridge, ... |
| `src/features/autoscaling/tests/autoscaling_rest_test.go` | body, err, env, rec, TestRest_TenantComesFromHeaderOnly, ... |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | repo, NewCostAllocationService |
| `src/features/cost-allocation/tests/cost-allocation_rest_test.go` | TestRest_WireMoneyIsStringSerialized, body, bad, TestRest_BlockedStatementCannotPublishViaApi, body, ... |
| `src/features/deployment-orchestrator/deployment-orchestrator.module.go` | RegisterRoutes, mux |
| `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go` | bReq, TestDeploymentOrchestratorEndToEndHappyBlockedAndFailClosed, getReq, noClusterMod, nReq, ... |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go` | NewDisasterRecoveryHandler, s |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.router.go` | rbacMiddle, NewDisasterRecoveryRouter, h, m, handler, ... |
| `src/features/disaster-recovery/tests/disaster_recovery_api_test.go` | drillCmd, wEmpty, cloud, mux, planCmd, ... |
| `src/features/environment-management/environment-management.module.go` | mux, RegisterRoutes |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | FlowKind |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | marshalClassJSON, marshalEnvJSON, err, ctx, idsJSON, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go` | s |
| `src/features/environment-management/tests/environment_management_test.go` | rec2, prov, listRec, attachBody, mux, ... |
| `src/features/environment-management/tests/environment_registry_test.go` | typeReq, retireReq, stub, t, rec, ... |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | s, NewGitOpsReconciliationHandler |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.router.go` | h, NewGitOpsReconciliationRouter, handler, m, rbacMiddle, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_e2e_test.go` | gotTraceID, err, TestGitOpsReconciliationE2ETraceHierarchyAndPropagation, cleanup, t, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | t, server, cleanup, TestGitOpsReconciliationAdversarialEdgeCases, closure@142, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | data, refreshed, data, w, req, ... |
| `src/features/identity-integration/internal/contracts/identity-integration.types.go` | Alg, Nonce, Issuer, EventType, Subject, ... |
| `src/features/identity-integration/tests/identity_integration_golden_spans_test.go` | a, n, errType, ok, t, ... |
| `src/features/identity-integration/tests/identity_integration_test.go` | err, usrID, auditReq, issRec, sessID, ... |
| `src/features/image-security/image-security.module.go` | mux, Lifecycles, RegisterRoutes |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | digest, SetImageSBOM, sbom |
| `src/features/image-security/tests/image_security_full_test.go` | rawWaiver, scanner, mod, TestImageSecurity_VEXQuarantineAndRescan, mux, ... |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go` | resp, err, err, t, TestProvisionWorkloadHttpMalformedPayload, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | ctx, quota, defaultQuota, exists, GetNamespaceQuota, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.governance.port.go` | IdentityGuardPort |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | IdentityGuard |
| `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go` | s, NewPolicyAsCodeHandler |
| `src/features/policy-as-code/internal/api/rest/v1/policy_as_code_handler_test.go` | t, handler, tRec, handler, tReq, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go` | seen, streamRec, err, svc, errorSeen, ... |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | router, TestSelfService_EC02_IdempotencyReplayAndMismatch, mux, resp, spec2, ... |
| `src/infra/config/config.go` | ReconIntervalSeconds, IdentityProjectID, BreakglassHolders, GitHostBaseURL, SessionMaxSeconds, ... |
| `src/infra/middleware/idempotency.middleware.go` | NewIdempotencyMiddlewareWithAddr, addr, NewIdempotencyMiddleware, m |
| `src/infra/middleware/idempotency_meta_test.go` | req, t, TestWriteIdempotencyError_PopulatesMetaAndEchoHeaders, err, rec, ... |
| `src/infra/observability/instrument/depth.go` | String |

## Entry Points

- `src/features/identity-integration/tests/identity_integration_test.go::TestIdentityJWKSPreSessionRevocationDelegationCookiesAndTerraform`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go::TestGitOpsDriftInspectionEndpoint`
- `src/features/disaster-recovery/tests/disaster_recovery_api_test.go::TestDisasterRecoveryAPIRoutes`
- `src/features/image-security/tests/image_security_full_test.go::TestImageSecurity_VEXQuarantineAndRescan`
- `src/features/identity-integration/tests/identity_integration_test.go::TestIdentityRESTAPIClosedSchemaEnvelopeETagAndFlows`

## Connected Communities

- **gitops-reconciliation/tests +49 dirs** (22 cross-edges)
- **infrastructure/adapters +13 dirs** (20 cross-edges)
- **clients/gateway +13 dirs** (19 cross-edges)
- **infrastructure/adapters +22 dirs** (18 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (17 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (12 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (10 cross-edges)
- **rest/v1 +18 dirs** (8 cross-edges)
- **infrastructure/adapters +42 dirs** (7 cross-edges)
- **features/deployment-strategies +26 dirs** (7 cross-edges)
- **features/cost-allocation · compliantInput** (5 cross-edges)
- **infrastructure/adapters +16 dirs** (5 cross-edges)
- **app/bridges +42 dirs** (5 cross-edges)
- **rest/v1 · handleError · policy-as-code.rest.handler** (5 cross-edges)
- **clients/kubernetes +1 dirs** (4 cross-edges)
- **internal/contracts +3 dirs** (4 cross-edges)
- **rest/v1 +2 dirs** (4 cross-edges)
- **features/deployment-orchestrator** (4 cross-edges)
- **rest/v1 +7 dirs** (3 cross-edges)
- **clients/certificates +40 dirs** (3 cross-edges)
- **app/bridges +15 dirs · BuildModule** (3 cross-edges)
- **features/image-security · BuildModule** (3 cross-edges)
- **features/environment-management · BuildModule** (3 cross-edges)
- **domain/rules +26 dirs** (3 cross-edges)
- **. +7 dirs** (3 cross-edges)
- **features/role-based-access-control · TestRBACPermitCacheAndAuditOutb…** (2 cross-edges)
- **cmd/idp +6 dirs** (2 cross-edges)
- **features/cost-allocation · BuildModule** (2 cross-edges)
- **clients/cloudresource +25 dirs** (2 cross-edges)
- **infrastructure/adapters · withTenantTx** (2 cross-edges)
- **infrastructure/adapters +23 dirs** (2 cross-edges)
- **features/identity-integration · TestIdentityGoldenSpanTree_Happ…** (2 cross-edges)
- **. +2 dirs · TestPrometheusAdapter_FailureIn…** (2 cross-edges)
- **features/image-security +1 dirs** (2 cross-edges)
- **clients/resilience +13 dirs** (2 cross-edges)
- **features/autoscaling · TestSchema_RejectsMalformedInput** (2 cross-edges)
- **rest/v1 · RegisterRoutes · cost-allocation.router** (1 cross-edges)
- **features/cost-allocation · runRepositoryConformance** (1 cross-edges)
- **pkg/api +2 dirs · mapKubernetesError** (1 cross-edges)
- **. +1 dirs · TestService_EvaluatePlan_Honour…** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)
- **app/bridges +15 dirs · describeService** (1 cross-edges)
- **environment-management/internal · TerraformRenderedConfig** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-459")
explore(operation:"context", task:"understand app/bridges +29 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/identity-integration/tests/identity_integration_test.go::TestIdentityJWKSPreSessionRevocationDelegationCookiesAndTerraform"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
