---
name: gortex-environment-management-tests-28-dirs
description: "Work in the environment-management/tests +28 dirs area — 2162 symbols across 61 files (79% cohesion)"
---

# environment-management/tests +28 dirs

2162 symbols | 61 files | 79% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/stretchr/testify/require`
- `external-call::dep:k8s.io/client-go/kubernetes/fake`
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/cost__catalog.bridge.go`
- `src/app/bridges/workload__policy.bridge.go`
- `src/app/bridges/workload__rbac.bridge.go`
- `src/cmd/idp/main.go`
- `src/cmd/idp/supervisor.go`
- `src/features/automated-rollback/tests/automated_rollback_forensic_adapters_test.go`
- `src/features/automated-rollback/tests/automated_rollback_forensics_test.go`
- `src/features/automated-rollback/tests/automated_rollback_gaps_test.go`
- `src/features/automated-rollback/tests/automated_rollback_trace_e2e_test.go`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/cost-allocation/index.go`
- `src/features/environment-management/environment-management.module.go`
- `src/features/environment-management/index.go`
- `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go`
- `src/features/environment-management/internal/api/rest/v1/environment-management.router.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/domain/machines/environment-management.machine.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/internal/domain/workflows/environment-management.lifecycle.workflow.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go`
- `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go`
- `src/features/environment-management/internal/infrastructure/ports/environment-management.ports.go`
- `src/features/environment-management/internal/infrastructure/ports/environment-management.registry.ports.go`
- `src/features/environment-management/internal/service/environment-management.registry.service.go`
- `src/features/environment-management/internal/service/environment-management.service.go`
- `src/features/environment-management/tests/environment_management_part_b_test.go`
- `src/features/environment-management/tests/environment_management_pending_fixes_test.go`
- `src/features/environment-management/tests/environment_management_port_conformance_test.go`
- `src/features/environment-management/tests/environment_management_postgres_integration_test.go`
- `src/features/environment-management/tests/environment_management_routes_test.go`
- `src/features/environment-management/tests/environment_management_rules_machine_test.go`
- `src/features/environment-management/tests/environment_management_tenant_isolation_postgres_test.go`
- `src/features/environment-management/tests/environment_management_test.go`
- `src/features/environment-management/tests/environment_management_test_doubles_test.go`
- `src/features/environment-management/tests/environment_management_trace_e2e_test.go`
- `src/features/environment-management/tests/environment_registry_test.go`
- `src/features/image-security/tests/image_security_full_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/infra/clients/argocd/argocd_test.go`
- `src/infra/clients/argocd/client.go`
- `src/infra/clients/argocd/types.go`
- `src/infra/clients/cloudresource/cloud_resource_test.go`
- `src/infra/clients/cluster/cluster_test.go`
- `src/infra/clients/kubernetes/client.go`
- `src/infra/clients/kubernetes/kubernetes_test.go`
- `src/infra/clients/resilience/circuit_breaker.go`
- `src/infra/clients/resilience/resilience_test.go`
- `src/infra/clients/resilience/types.go`
- `src/infra/db/db.tenant-scope.go`
- `src/infra/middleware/idempotency.middleware.go`
- `src/infra/middleware/rbac.middleware.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | NewTicker, x509, WithValue, WithTimeout, EncodeToMemory, ... |
| `external-call::dep:github.com/stretchr/testify/require` | github.com/stretchr/testify/require |
| `external-call::dep:k8s.io/client-go/kubernetes/fake` | k8s.io/client-go/kubernetes/fake |
| `src/app/bridges/bridges_test.go` | err, err, ccPort, res, err, ... |
| `src/app/bridges/cost__catalog.bridge.go` | catalog, serviceID, NewCostCatalogBridge, closure@54, CostCatalogBridge, ... |
| `src/app/bridges/workload__policy.bridge.go` | SetDisabled, disabled |
| `src/app/bridges/workload__rbac.bridge.go` | SetDisabled, disabled |
| `src/cmd/idp/main.go` | subArgs, ctx, sub, tpErr, err, ... |
| `src/cmd/idp/supervisor.go` | app, ctx, drainCtx, err, app, ... |
| `src/features/automated-rollback/tests/automated_rollback_forensic_adapters_test.go` | tc, t, closure@132, TestForensicStorePortConformance_S3AndGCS |
| `src/features/automated-rollback/tests/automated_rollback_forensics_test.go` | key, DisableFlags, flags, PutObject |
| `src/features/automated-rollback/tests/automated_rollback_gaps_test.go` | auth, s, port, TestHTTPFeatureFlagAdapterConformance, closure@134, ... |
| `src/features/automated-rollback/tests/automated_rollback_trace_e2e_test.go` | repo, sp, req2, t, hasLine, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | Environment |
| `src/features/cost-allocation/index.go` | CatalogServiceLabel, Name, ID, Owner, CatalogLabelBridge, ... |
| `src/features/environment-management/environment-management.module.go` | repo, cfg, realK8s, cfg, su, ... |
| `src/features/environment-management/index.go` | NewModule, deps |
| `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go` | svc, NewEnvironmentRegistryHandler |
| `src/features/environment-management/internal/api/rest/v1/environment-management.router.go` | handler, regHandler, SetRoutePaths, NewEnvironmentManagementRouter, paths, ... |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | DriftScanSummary, BreakGlassApprovers, AppRef, Version, ApproverRoles, ... |
| `src/features/environment-management/internal/domain/machines/environment-management.machine.go` | allowed, to, next, TransitionEnvironmentState, from |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | req, sourceType, ValidateRetireRequest, decision, targetEnv, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | owned, res, flows, err, env, ... |
| `src/features/environment-management/internal/domain/workflows/environment-management.lifecycle.workflow.go` | ID, CompensationStep, Step, mode, BuildAddRegionWorkflowSteps, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go` | AccessContextBaseURL, BearerToken, err, CloudBillingBaseURL, GitHubOwner, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go` | b, targetID, ExecuteTerraformPlanStep, vErr, mode, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | SetEndpoints, endpoints |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | SaveOperation, state, regJSON, env, GetEnvClass, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go` | SystemClock, NewID, UUIDGenerator, Now |
| `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go` | runLoop, runOnce, svc, interval, SetDriftInterval, ... |
| `src/features/environment-management/internal/infrastructure/ports/environment-management.ports.go` | ProjectRepositoryPort |
| `src/features/environment-management/internal/infrastructure/ports/environment-management.registry.ports.go` | IDGeneratorPort, ClockPort, EnvironmentRegistryRepositoryPort |
| `src/features/environment-management/internal/service/environment-management.registry.service.go` | err, dErr, err, op, ctx, ... |
| `src/features/environment-management/internal/service/environment-management.service.go` | provisioner, clock, repo, NewEnvironmentManagementServiceWithClock |
| `src/features/environment-management/tests/environment_management_part_b_test.go` | cp, tokenCreatorTargets, err, err, regRepo, ... |
| `src/features/environment-management/tests/environment_management_pending_fixes_test.go` | srv, ctx, router, err, reqPeer, ... |
| `src/features/environment-management/tests/environment_management_port_conformance_test.go` | cnt, flow, t, err, err, ... |
| `src/features/environment-management/tests/environment_management_postgres_integration_test.go` | typeID, env, classID, res, err, ... |
| `src/features/environment-management/tests/environment_management_routes_test.go` | routes, TestReaperStartFailsClosedWithoutDriftInterval, TestKernelRoutesExposeSpecifiedMethods, err, lc, ... |
| `src/features/environment-management/tests/environment_management_rules_machine_test.go` | err, regSvc, err, renderedCfg, regRepo, ... |
| `src/features/environment-management/tests/environment_management_tenant_isolation_postgres_test.go` | t, typeID, tx, err, flow, ... |
| `src/features/environment-management/tests/environment_management_test.go` | closure@106, t, adapter, err, err, ... |
| `src/features/environment-management/tests/environment_management_test_doubles_test.go` | newMemoryRepositoryAdapter, mu, c, p, t, ... |
| `src/features/environment-management/tests/environment_management_trace_e2e_test.go` | router, made, spans, err, body, ... |
| `src/features/environment-management/tests/environment_registry_test.go` | preview, badTenantRec, err, accRec, grant, ... |
| `src/features/image-security/tests/image_security_full_test.go` | err, err, okSrv, ver, TestImageSecurityHTTPScanner_FailureInjectionAndKillSwitch, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | m, shutdown, ctx, code, TestMain, ... |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | srv, err, t, err, closure@108, ... |
| `src/infra/clients/argocd/argocd_test.go` | client, t, cfg, resCfg, client, ... |
| `src/infra/clients/argocd/client.go` | config, resConfig, transport, timeout, timeout, ... |
| `src/infra/clients/argocd/types.go` | InsecureSkipVerify, ConnectTimeout, BaseURL, AuthToken, Timeout, ... |
| `src/infra/clients/cloudresource/cloud_resource_test.go` | ctx, err, client, spec, TestMetadataValidationFailure, ... |
| `src/infra/clients/cluster/cluster_test.go` | spec, client, client, ctx, err, ... |
| `src/infra/clients/kubernetes/client.go` | config, clientset, NewKubernetesClient |
| `src/infra/clients/kubernetes/kubernetes_test.go` | client, TestKubernetesClientResourceQuota, client, created, err, ... |
| `src/infra/clients/resilience/circuit_breaker.go` | State |
| `src/infra/clients/resilience/resilience_test.go` | t, cancel, err, TestDeadlineBudgetValidation, cfg, ... |
| `src/infra/clients/resilience/types.go` | DefaultResilienceConfig, CircuitState |
| `src/infra/db/db.tenant-scope.go` | tenantID, WithPlatformScope, WithTenantScope, ctx, ctx |
| `src/infra/middleware/idempotency.middleware.go` | NewIdempotencyMiddleware, code, b, WriteHeader, Write |
| `src/infra/middleware/rbac.middleware.go` | authorizer, NewRBACMiddleware |

## Entry Points

- `src/features/environment-management/tests/environment_management_pending_fixes_test.go::TestCreateBilling_MandatoryRetention_AuditExpanded_FreezeAndPAMApproval`
- `src/features/environment-management/tests/environment_management_rules_machine_test.go::TestPromotionEmergency_ReaperLifecycle_AndPreviewTeardownBlock`
- `src/features/environment-management/tests/environment_registry_test.go::TestDownloadConfigBundle_JSONAndZip_ReadAuthz_AndOrphanReaper`
- `src/features/environment-management/tests/environment_registry_test.go::TestEnvironmentRegistryLifecycleAndInvariants`
- `src/features/environment-management/tests/environment_registry_test.go::TestEnvironmentRegistryHTTPRoutes`

## Connected Communities

- **infra/middleware +32 dirs** (106 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (46 cross-edges)
- **automated-rollback/tests +38 dirs** (37 cross-edges)
- **. +9 dirs** (31 cross-edges)
- **infrastructure/adapters +68 dirs** (31 cross-edges)
- **infrastructure/adapters +59 dirs** (29 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (26 cross-edges)
- **infrastructure/adapters +39 dirs** (24 cross-edges)
- **features/environment-management · callControlPlaneTypedJSON** (16 cross-edges)
- **infrastructure/adapters +41 dirs** (15 cross-edges)
- **internal/contracts +19 dirs** (14 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (13 cross-edges)
- **infrastructure/adapters +16 dirs · NewHTTPClient** (12 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (11 cross-edges)
- **internal/contracts +15 dirs** (10 cross-edges)
- **infra/observability +27 dirs** (9 cross-edges)
- **infrastructure/adapters +11 dirs · TestSelfService_INV09_INV10_EC0…** (9 cross-edges)
- **environment-management/internal · CrossEnvFlow** (8 cross-edges)
- **cmd/idp +14 dirs** (8 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (8 cross-edges)
- **cmd/idp +6 dirs** (7 cross-edges)
- **infrastructure/adapters +26 dirs** (7 cross-edges)
- **infrastructure/adapters · doGCPTypedJSON** (7 cross-edges)
- **automated-rollback/tests +6 dirs** (6 cross-edges)
- **infrastructure/adapters +33 dirs** (6 cross-edges)
- **features/environment-management · Promotion** (6 cross-edges)
- **rest/v1 +4 dirs · writeRegistryErr** (5 cross-edges)
- **infrastructure/adapters +23 dirs** (5 cross-edges)
- **. +6 dirs · Getenv** (4 cross-edges)
- **environment-management/internal · ClassifyTerraformDrift** (4 cross-edges)
- **role-based-access-control/tests +12 dirs** (4 cross-edges)
- **environment-management/internal · ResolveAndGuardConfig** (3 cross-edges)
- **internal/contracts +23 dirs** (3 cross-edges)
- **environment-management/internal · EphemeralPreview** (3 cross-edges)
- **app/bridges +46 dirs** (3 cross-edges)
- **environment-management/internal · TerraformRenderedConfig** (3 cross-edges)
- **. +4 dirs** (3 cross-edges)
- **environment-management/internal · BuildDownloadConfigBundle** (2 cross-edges)
- **app/bridges +10 dirs** (2 cross-edges)
- **infrastructure/adapters · ListProjects** (2 cross-edges)
- **infrastructure-as-code/tests +3 dirs** (2 cross-edges)
- **. +3 dirs · resolveConfig** (2 cross-edges)
- **cmd/idp +5 dirs** (2 cross-edges)
- **app/bridges +3 dirs · EvaluateWorkloadRegime** (2 cross-edges)
- **infrastructure/lifecycle +9 dirs** (2 cross-edges)
- **infrastructure/adapters · submitAndWaitCloudBuild** (2 cross-edges)
- **service-templates/tests +1 dirs · assertGoldenInstantiateTree** (2 cross-edges)
- **environment-management/internal · AccessRequest** (2 cross-edges)
- **clients/rollouts +5 dirs** (2 cross-edges)
- **infrastructure/adapters +7 dirs** (2 cross-edges)
- **features/environment-management · wireTokenProvider** (2 cross-edges)
- **cmd/idp +4 dirs** (2 cross-edges)
- **google +9 dirs** (1 cross-edges)
- **features/environment-management · BootstrapGCPResult** (1 cross-edges)
- **role-based-access-control/internal** (1 cross-edges)
- **environment-management/internal · scanEnvClass** (1 cross-edges)
- **infrastructure/adapters · envEncodedJSON** (1 cross-edges)
- **features/gitops-reconciliation +2 dirs** (1 cross-edges)
- **infra · DefaultAPIConfig** (1 cross-edges)
- **features/kubernetes-workload-provisioning +2 dirs** (1 cross-edges)
- **environment-management/internal · executeReaperSteps** (1 cross-edges)
- **features/environment-management · TestEnvironmentManagementPostgr…** (1 cross-edges)
- **features/role-based-access-control · attachSidecarPDP** (1 cross-edges)
- **. +2 dirs · LoadCLISettings** (1 cross-edges)
- **infra/chassis +1 dirs** (1 cross-edges)
- **app/bridges +4 dirs · WorkloadPolicyBridge** (1 cross-edges)
- **infrastructure/adapters +1 dirs · ClientSpan** (1 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (1 cross-edges)
- **clients/resilience · runAttemptLoop** (1 cross-edges)
- **rest/v1 · RegisterRoutes · automated-rollback.router** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-370")
explore(operation:"context", task:"understand environment-management/tests +28 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/environment-management/tests/environment_management_pending_fixes_test.go::TestCreateBilling_MandatoryRetention_AuditExpanded_FreezeAndPAMApproval"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
