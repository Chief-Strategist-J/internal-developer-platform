---
name: gortex-infra-middleware-32-dirs
description: "Work in the infra/middleware +32 dirs area — 1099 symbols across 45 files (77% cohesion)"
---

# infra/middleware +32 dirs

1099 symbols | 45 files | 77% cohesion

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
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/tests/disaster_recovery_api_test.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/tests/environment_management_test.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_e2e_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go`
- `src/features/identity-integration/identity-integration.module.go`
- `src/features/identity-integration/index.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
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
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go`
- `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go`
- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.merge3.adapter.go`
- `src/infra/middleware/api_contract.go`
- `src/infra/middleware/api_contract_v2_test.go`
- `src/infra/middleware/http_chain.middleware.go`
- `src/infra/middleware/idempotency_effect.go`
- `src/infra/middleware/idempotency_meta_test.go`
- `src/infra/observability/instrument/depth.go`
- `src/shared/types/envelope.types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | json, Repeat, NewReader, NewRecorder, rsa, ... |
| `src/app/bridges/bridges_test.go` | orchMux, res, delReq, delRec, t, ... |
| `src/app/bridges/identity__rbac.bridge.go` | disabled, SetDisabled |
| `src/app/bridges/orchestrator__identity.bridge.go` | disabled, SetDisabled |
| `src/app/bridges/workload__identity.bridge.go` | res, SetDisabled, detail, ctx, err, ... |
| `src/features/autoscaling/tests/autoscaling_rest_test.go` | TestRest_ValidationFailureMapsTo422, prob, rec, body, rec, ... |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | repo, NewCostAllocationService |
| `src/features/cost-allocation/tests/cost-allocation_rest_test.go` | bad, prob, rec, body, t, ... |
| `src/features/deployment-orchestrator/deployment-orchestrator.module.go` | mux, RegisterRoutes |
| `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go` | t, nReq, err, TestDeploymentOrchestratorEndToEndHappyBlockedAndFailClosed, nRec, ... |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go` | s, NewDisasterRecoveryHandler |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | bodyReader, buf, token, method, req, ... |
| `src/features/disaster-recovery/tests/disaster_recovery_api_test.go` | reqCheck, reqEpoch, wDrill, req, svc, ... |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | FlowKind |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | f, apisJSON, c, marshalClassJSON, raw, ... |
| `src/features/environment-management/tests/environment_management_test.go` | t, rec2, attachBody, prov, mux, ... |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | s, NewGitOpsReconciliationHandler |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_e2e_test.go` | parentSpanHex, body, t, gotTraceID, err, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | cases, t, server, cleanup, tc, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | resp, refreshed, t, payloadBytes, MockFullArgoClient, ... |
| `src/features/identity-integration/identity-integration.module.go` | svc, RegisterRoutes, reason, err, interval, ... |
| `src/features/identity-integration/index.go` | AgentID, WorkloadIdentityResult, EnvUID, SPIFFEID, ServiceName, ... |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | NewIdentityHandler, svc |
| `src/features/identity-integration/tests/identity_integration_golden_spans_test.go` | file, TestIdentityGoldenSpanTree_ErrorOriginNoDuplicateExceptions, errType, ok, a, ... |
| `src/features/identity-integration/tests/identity_integration_test.go` | appCI, ciData, replayReq, blocked, TestIdentityJWKSPreSessionRevocationDelegationCookiesAndTerraform, ... |
| `src/features/image-security/image-security.module.go` | RegisterRoutes, Lifecycles, mux |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | sbom, digest, SetImageSBOM |
| `src/features/image-security/tests/image_security_full_test.go` | shRec, problem, vexPayload, mod, body, ... |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go` | handler, prob, getReq, cmd, t, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | namespace, quota, ctx, defaultQuota, q, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.governance.port.go` | IdentityGuardPort |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | IdentityGuard |
| `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go` | s, NewPolicyAsCodeHandler |
| `src/features/policy-as-code/internal/api/rest/v1/policy_as_code_handler_test.go` | scanRec, scanBody, viol, rec, req, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go` | marshalSidecarBody, opaInputWrapper, Input, req |
| `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go` | t, exporter, ctx, name, TestRoleBasedAccessControlE2E_NewPhase3EndpointsAndTracing, ... |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | t, crAdapter, resp, router, idempMW, ... |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.merge3.adapter.go` | ourPath, ancPath, err, stdout, mergeFileViaGit, ... |
| `src/infra/middleware/api_contract.go` | cfg, ConfigureAPIContract |
| `src/infra/middleware/api_contract_v2_test.go` | handler, TestContractChain_Precedence_And_Safety, h, closure@311, called, ... |
| `src/infra/middleware/http_chain.middleware.go` | reqPattern, ContractChain, closure@116, preAuthLimiter, cfg, ... |
| `src/infra/middleware/idempotency_effect.go` | ok, ctx, opID, t, SetOperationID |
| `src/infra/middleware/idempotency_meta_test.go` | TestWriteIdempotencyError_PopulatesMetaAndEchoHeaders, prob, req, rec, err, ... |
| `src/infra/observability/instrument/depth.go` | String |
| `src/shared/types/envelope.types.go` | Data, Success, ApiResponse, Error, Meta, ... |

## Entry Points

- `src/features/identity-integration/tests/identity_integration_test.go::TestIdentityJWKSPreSessionRevocationDelegationCookiesAndTerraform`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go::TestGitOpsDriftInspectionEndpoint`
- `src/features/disaster-recovery/tests/disaster_recovery_api_test.go::TestDisasterRecoveryAPIRoutes`
- `src/features/image-security/tests/image_security_full_test.go::TestImageSecurity_VEXQuarantineAndRescan`
- `src/features/identity-integration/tests/identity_integration_test.go::TestIdentityRESTAPIClosedSchemaEnvelopeETagAndFlows`

## Connected Communities

- **environment-management/tests +28 dirs** (42 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (29 cross-edges)
- **infrastructure/adapters +39 dirs** (18 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (16 cross-edges)
- **infrastructure/adapters +11 dirs · TestSelfService_INV09_INV10_EC0…** (16 cross-edges)
- **infrastructure/adapters +26 dirs** (14 cross-edges)
- **rest/v1 +8 dirs** (14 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (10 cross-edges)
- **infra/observability +27 dirs** (10 cross-edges)
- **rest/v1 +14 dirs** (7 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (6 cross-edges)
- **. +9 dirs** (6 cross-edges)
- **infrastructure/adapters +59 dirs** (6 cross-edges)
- **infrastructure/adapters +68 dirs** (6 cross-edges)
- **infra · DefaultAPIConfig** (6 cross-edges)
- **features/cost-allocation · compliantInput** (5 cross-edges)
- **rest/v1 · handleError** (5 cross-edges)
- **features/gitops-reconciliation · TestGitOpsReconciliationOutboxE…** (5 cross-edges)
- **. +6 dirs · Getenv** (4 cross-edges)
- **features/deployment-orchestrator · BuildModule** (4 cross-edges)
- **rest/v1 +2 dirs · completeRequest** (4 cross-edges)
- **role-based-access-control/tests +12 dirs** (4 cross-edges)
- **rest/v1 · newHandlerErr** (4 cross-edges)
- **infra/middleware +5 dirs** (4 cross-edges)
- **features/image-security · BuildModule** (4 cross-edges)
- **app/bridges +10 dirs** (3 cross-edges)
- **automated-rollback/tests +38 dirs** (3 cross-edges)
- **infrastructure/lifecycle +9 dirs** (3 cross-edges)
- **rest/v1 +2 dirs · failHandler** (3 cross-edges)
- **features/autoscaling +2 dirs** (2 cross-edges)
- **infrastructure/adapters +33 dirs** (2 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (2 cross-edges)
- **infrastructure/adapters +41 dirs** (2 cross-edges)
- **infrastructure/adapters +5 dirs · IdentityService** (2 cross-edges)
- **app/bridges +6 dirs · TestEnvCostBridge_ResolveAndFai…** (2 cross-edges)
- **service-templates/tests +1 dirs · assertGoldenInstantiateTree** (2 cross-edges)
- **cmd/idp +14 dirs** (2 cross-edges)
- **infra/middleware · AllowPrincipalRequest** (2 cross-edges)
- **rest/v1 +4 dirs · writeRegistryErr** (2 cross-edges)
- **internal/contracts +19 dirs** (2 cross-edges)
- **rest/v1 +1 dirs** (2 cross-edges)
- **infra/middleware +3 dirs** (1 cross-edges)
- **infrastructure/adapters +3 dirs · mapKubernetesError** (1 cross-edges)
- **rest/v1 +5 dirs · writeDomainError** (1 cross-edges)
- **app/bridges +1 dirs · VerifyCallerAuthorization** (1 cross-edges)
- **environment-management/internal · CrossEnvFlow** (1 cross-edges)
- **features/identity-integration +4 dirs** (1 cross-edges)
- **infrastructure/adapters +3 dirs · runStateConformance** (1 cross-edges)
- **infrastructure/adapters +23 dirs** (1 cross-edges)
- **infra/db +7 dirs** (1 cross-edges)
- **infra · NewIdempotencyMiddlewareWithSto…** (1 cross-edges)
- **infra/middleware +1 dirs · TestPagination_SignedCursor_And…** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **infrastructure/adapters · ListProjects** (1 cross-edges)
- **rest/v1 · RegisterRoutes · self-service-provisioning.router** (1 cross-edges)
- **features/autoscaling · TestSchema_RejectsMalformedInput** (1 cross-edges)
- **rest/v1 · RegisterRoutes · cost-allocation.router** (1 cross-edges)
- **cmd/idp +4 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-705")
explore(operation:"context", task:"understand infra/middleware +32 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/identity-integration/tests/identity_integration_test.go::TestIdentityJWKSPreSessionRevocationDelegationCookiesAndTerraform"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
