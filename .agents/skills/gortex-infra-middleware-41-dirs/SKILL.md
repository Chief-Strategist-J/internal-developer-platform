---
name: gortex-infra-middleware-41-dirs
description: "Work in the infra/middleware +41 dirs area — 1089 symbols across 62 files (80% cohesion)"
---

# infra/middleware +41 dirs

1089 symbols | 62 files | 80% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/google/uuid`
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/gitops__rbac.bridge.go`
- `src/app/bridges/identity__rbac.bridge.go`
- `src/app/bridges/orchestrator__identity.bridge.go`
- `src/app/bridges/workload__identity.bridge.go`
- `src/app/bridges/workload__imagesecurity.bridge.go`
- `src/features/autoscaling/autoscaling.module.go`
- `src/features/autoscaling/tests/autoscaling_rest_test.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/cost-allocation/tests/cost-allocation_rest_test.go`
- `src/features/deployment-orchestrator/deployment-orchestrator.module.go`
- `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.router.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/disaster-recovery/tests/disaster_recovery_api_test.go`
- `src/features/environment-management/environment-management.module.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/tests/environment_management_test.go`
- `src/features/environment-management/tests/environment_registry_test.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.router.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_e2e_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go`
- `src/features/identity-integration/tests/identity_integration_test.go`
- `src/features/image-security/image-security.module.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/image-security/tests/image_security_full_test.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.governance.port.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go`
- `src/features/platform-regime/internal/service/platform-regime.service.go`
- `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go`
- `src/features/policy-as-code/internal/api/rest/v1/policy_as_code_handler_test.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go`
- `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go`
- `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.router.go`
- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go`
- `src/features/service-catalog/internal/api/rest/v1/service-catalog.router.go`
- `src/infra/middleware/api_contract.go`
- `src/infra/middleware/api_contract_v2_test.go`
- `src/infra/middleware/http_chain.middleware.go`
- `src/infra/middleware/idempotency.middleware.go`
- `src/infra/middleware/idempotency_effect.go`
- `src/infra/middleware/idempotency_meta_test.go`
- `src/infra/middleware/rbac.middleware.go`
- `src/infra/observability/instrument/depth.go`
- `src/infra/observability/instrument/instrument_test.go`
- `src/infra/observability/instrument/span.go`
- `src/infra/observability/observability_test.go`
- `src/main.go`
- `src/shared/types/envelope.types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | NewReader, bytes, GenerateKey, Indent, context, ... |
| `external-call::dep:github.com/google/uuid` | github.com/google/uuid |
| `src/app/bridges/bridges_test.go` | scimBody, issRec, rev, ciBody, b2, ... |
| `src/app/bridges/gitops__rbac.bridge.go` | NewGitopsRBACBridge, rbacProvider |
| `src/app/bridges/identity__rbac.bridge.go` | disabled, SetDisabled |
| `src/app/bridges/orchestrator__identity.bridge.go` | disabled, SetDisabled |
| `src/app/bridges/workload__identity.bridge.go` | WorkloadIdentityBridge, bound, VerifyWorkloadIdentity, ctx, disabled, ... |
| `src/app/bridges/workload__imagesecurity.bridge.go` | provider, NewWorkloadImageSecurityBridge |
| `src/features/autoscaling/autoscaling.module.go` | ModuleDeps, IdempotencyMiddleware, RBACMiddleware |
| `src/features/autoscaling/tests/autoscaling_rest_test.go` | req, rec, body, t, t, ... |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | repo, NewCostAllocationService |
| `src/features/cost-allocation/tests/cost-allocation_rest_test.go` | body, method, rec, mux, err, ... |
| `src/features/deployment-orchestrator/deployment-orchestrator.module.go` | RegisterRoutes, mux |
| `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go` | raw, t, noClusterMod, TestDeploymentOrchestratorEndToEndHappyBlockedAndFailClosed, nRec, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go` | sanitizeUUID, val, err |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go` | NewDisasterRecoveryHandler, s |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.router.go` | m, NewDisasterRecoveryRouter, h |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | bodyReader, err, err, token, bodyReader, ... |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | DB, Cluster, ServiceDeps, Traffic, deps, ... |
| `src/features/disaster-recovery/tests/disaster_recovery_api_test.go` | reqEmpty, cloud, w, fenceBody, breakglassCmd, ... |
| `src/features/environment-management/environment-management.module.go` | RegisterRoutes, mux |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | FlowKind |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | err, err, svcJSON, err, ctx, ... |
| `src/features/environment-management/tests/environment_management_test.go` | createBody, rec1, TestEnvironmentManagementREST_CreateNewAndAttachExisting, attachBody, prov, ... |
| `src/features/environment-management/tests/environment_registry_test.go` | unkReq, patchNoMatch, doMuxReq, req, okRec, ... |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | NewGitOpsReconciliationHandler, s |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.router.go` | m, NewGitOpsReconciliationRouter, h |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_e2e_test.go` | spans, parentSpanHex, expectedSpans, err, rr, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | closure@142, cleanup, cases, server, TestGitOpsReconciliationAdversarialEdgeCases, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | req, cmd, resp, svc, err, ... |
| `src/features/identity-integration/tests/identity_integration_test.go` | ciRec, authRec, patchNoMatch, mux, getCB, ... |
| `src/features/image-security/image-security.module.go` | RegisterRoutes, mux, Lifecycles |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | digest, SetImageSBOM, sbom |
| `src/features/image-security/tests/image_security_full_test.go` | rawInv, TestImageSecurityREST_AssessWaiversAndInventory, t, mux, runCtx, ... |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go` | t, getRec, TestGetWorkloadHttpSuccess, t, getReq, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | defaultQuota, q, quota, namespace, err, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.governance.port.go` | IdentityGuardPort |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | deriveCorrelationID, err, correlationID |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | IdentityGuard |
| `src/features/platform-regime/internal/service/platform-regime.service.go` | now, buildRegimePolicyRecord, rawID, fallback, val, ... |
| `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go` | NewPolicyAsCodeHandler, s |
| `src/features/policy-as-code/internal/api/rest/v1/policy_as_code_handler_test.go` | transitionPayload, resolveRec, policyPayload, listRec, body, ... |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | buildViolationRecord, now, p, spec, prepareNewException, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | tx, WithTx, ctx |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go` | Input, req, opaInputWrapper, marshalSidecarBody |
| `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go` | leaseRec, grantRepo, ok, handler, leaseFailReq, ... |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.router.go` | rbacM, NewSelfServiceProvisioningRouter, idempM, handler |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | body, body2, body, reconRec, handler, ... |
| `src/features/service-catalog/internal/api/rest/v1/service-catalog.router.go` | m |
| `src/infra/middleware/api_contract.go` | cfg, err, dec, maxItems, maxDepth, ... |
| `src/infra/middleware/api_contract_v2_test.go` | pageReq, h, closure@236, sub, i, ... |
| `src/infra/middleware/http_chain.middleware.go` | closure@116, preAuthLimiter, reqPattern, cfg, ContractChain, ... |
| `src/infra/middleware/idempotency.middleware.go` | NewIdempotencyMiddleware |
| `src/infra/middleware/idempotency_effect.go` | SetOperationID, ok, opID, t, ctx |
| `src/infra/middleware/idempotency_meta_test.go` | prob, rec, req, TestWriteIdempotencyError_PopulatesMetaAndEchoHeaders, t, ... |
| `src/infra/middleware/rbac.middleware.go` | RBACMiddleware, authorizer, authorizer, NewRBACMiddleware |
| `src/infra/observability/instrument/depth.go` | String |
| `src/infra/observability/instrument/instrument_test.go` | spans, t, wg, closure@130, TestLaunch_CarriesContextAndRecoversPanic, ... |
| `src/infra/observability/instrument/span.go` | ctx, TraceID |
| `src/infra/observability/observability_test.go` | rec, t, closure@87, TestTelemetryMiddlewareClientErrorStatus, handler, ... |
| `src/main.go` | resCfg, rbacMW, deps, idempMW, out, ... |
| `src/shared/types/envelope.types.go` | ApiResponse, Meta, Data, Success, Error, ... |

## Entry Points

- `src/features/identity-integration/tests/identity_integration_test.go::TestIdentityJWKSPreSessionRevocationDelegationCookiesAndTerraform`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go::TestGitOpsDriftInspectionEndpoint`
- `src/features/disaster-recovery/tests/disaster_recovery_api_test.go::TestDisasterRecoveryAPIRoutes`
- `src/features/image-security/tests/image_security_full_test.go::TestImageSecurity_VEXQuarantineAndRescan`
- `src/features/identity-integration/tests/identity_integration_test.go::TestIdentityRESTAPIClosedSchemaEnvelopeETagAndFlows`

## Connected Communities

- **infrastructure/adapters +27 dirs** (31 cross-edges)
- **clients/gateway +16 dirs** (26 cross-edges)
- **infrastructure/adapters +19 dirs** (23 cross-edges)
- **infrastructure/adapters +12 dirs · github.com/stretchr/testify/req…** (22 cross-edges)
- **infrastructure/adapters +28 dirs · make** (16 cross-edges)
- **rest/v1 +11 dirs · WriteDomainError** (14 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (13 cross-edges)
- **infra/observability +19 dirs** (10 cross-edges)
- **rest/v1 +3 dirs · handleError** (8 cross-edges)
- **infrastructure/adapters +37 dirs** (7 cross-edges)
- **rest/v1 +11 dirs · HandlerFunc** (7 cross-edges)
- **infra/config +2 dirs** (6 cross-edges)
- **features/identity-integration +5 dirs** (6 cross-edges)
- **infra/observability +12 dirs** (6 cross-edges)
- **app/bridges +10 dirs** (5 cross-edges)
- **gitops-reconciliation/tests +5 dirs · TestLivePostgresGitOpsReconcili…** (5 cross-edges)
- **internal/contracts +44 dirs** (5 cross-edges)
- **features/cost-allocation · compliantInput** (5 cross-edges)
- **role-based-access-control/tests +10 dirs** (5 cross-edges)
- **infra/middleware +5 dirs** (4 cross-edges)
- **infrastructure/lifecycle +11 dirs** (4 cross-edges)
- **. +6 dirs** (4 cross-edges)
- **clients/kubernetes +1 dirs** (4 cross-edges)
- **rest/v1 +8 dirs** (4 cross-edges)
- **features/cost-allocation · BuildModule** (3 cross-edges)
- **rest/v1 · newHandlerErr** (3 cross-edges)
- **clients/cloudresource +14 dirs** (3 cross-edges)
- **domain/rules +24 dirs** (3 cross-edges)
- **features/autoscaling · TestSchema_RejectsMalformedInput** (3 cross-edges)
- **infra/middleware +6 dirs** (3 cross-edges)
- **rest/v1 +3 dirs · writeError** (3 cross-edges)
- **infra/middleware +4 dirs** (3 cross-edges)
- **features/image-security · BuildModule** (3 cross-edges)
- **infrastructure/adapters +44 dirs** (3 cross-edges)
- **infrastructure/adapters · withTenantTx** (2 cross-edges)
- **app/bridges +6 dirs · RecordIntegrationCall** (2 cross-edges)
- **infrastructure/adapters +28 dirs · int** (2 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (2 cross-edges)
- **clients/resilience +17 dirs** (2 cross-edges)
- **infra/middleware · AllowPrincipalRequest** (2 cross-edges)
- **app/bridges +6 dirs · TestDeploymentDRBridge_FailsClo…** (1 cross-edges)
- **infrastructure/adapters +21 dirs** (1 cross-edges)
- **src +3 dirs** (1 cross-edges)
- **app/bridges +6 dirs · PolicyAsCodeModule** (1 cross-edges)
- **rest/v1 +4 dirs** (1 cross-edges)
- **app/bridges +2 dirs** (1 cross-edges)
- **. +8 dirs · EncodeToString** (1 cross-edges)
- **features · runRepositoryConformance** (1 cross-edges)
- **cmd/idp +16 dirs** (1 cross-edges)
- **infra/db +6 dirs** (1 cross-edges)
- **features/kubernetes-workload-provisioning · ModuleDeps** (1 cross-edges)
- **rest/v1 · RegisterRoutes · cost-allocation.router** (1 cross-edges)
- **features/deployment-strategies · BuildModule** (1 cross-edges)
- **pkg/api +1 dirs** (1 cross-edges)
- **rest/v1 · RegisterRoutes · self-service-provisioning.router** (1 cross-edges)
- **infrastructure/adapters +5 dirs** (1 cross-edges)
- **rest/v1 +1 dirs** (1 cross-edges)
- **features/gitops-reconciliation · BuildModule** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-531")
explore(operation:"context", task:"understand infra/middleware +41 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/identity-integration/tests/identity_integration_test.go::TestIdentityJWKSPreSessionRevocationDelegationCookiesAndTerraform"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
