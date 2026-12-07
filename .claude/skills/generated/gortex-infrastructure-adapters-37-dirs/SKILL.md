---
name: gortex-infrastructure-adapters-37-dirs
description: "Work in the infrastructure/adapters +37 dirs area — 999 symbols across 64 files (48% cohesion)"
---

# infrastructure/adapters +37 dirs

999 symbols | 64 files | 48% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/workload__imagesecurity.bridge.go`
- `src/app/bridges/workload__policy.bridge.go`
- `src/cmd/idp/installer.go`
- `src/cmd/idp/main.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go`
- `src/features/deployment-strategies/deployment-strategies.module.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go`
- `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/kubernetes-workload-provisioning/index.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.kms.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/policy-as-code/index.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/policy-as-code/policy-as-code.module.go`
- `src/features/role-based-access-control/internal/domain/machines/role-based-access-control.machine.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/internal/infrastructure/queries/role-based-access-control.queries.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/role-based-access-control.module.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/service-catalog/index.go`
- `src/features/service-catalog/internal/service/service-catalog.service.go`
- `src/features/service-catalog/service-catalog.module.go`
- `src/infra/clients/resilience/http_client.go`
- `src/infra/middleware/pagination.go`
- `src/infra/observability/logger.go`
- `src/shared/errors/application.error.go`
- `src/shared/kernel/kernel.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | TrimRight, TrimLeft, ReplaceAll, string |
| `src/app/bridges/bridges_test.go` | subjectID, tenantID, GetActiveExceptionForWorkload, GetServiceOwner, workloadName, ... |
| `src/app/bridges/workload__imagesecurity.bridge.go` | res, ctx, namespace, repo, err, ... |
| `src/app/bridges/workload__policy.bridge.go` | closure@55, workloadName, namespace, GetActiveExceptionForWorkload, tenantID, ... |
| `src/cmd/idp/installer.go` | kindClusterExists, checkOut, out, line, query, ... |
| `src/cmd/idp/main.go` | client, tenantID, token, splitDeployTarget, raw, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go` | mapToLineKey, value, values, line, wanted, ... |
| `src/features/deployment-strategies/deployment-strategies.module.go` | err, ctx, plan, tenantID, planID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | QueryMetricSamples, key, ctx, copied, tenantID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | SetWorkloadFenced, fenced, key, key, workloadID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | tenantID, ScaleCanaryReplicas, tenantID, ctx, SetCanaryHealth, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | ctx, err, CheckMeshHealth |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | GetActiveExecutionForWorkload, exec, workloadID, tenantID, copied |
| `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go` | kind, errKind, ctx, workloadID, mappedErr, ... |
| `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go` | NewDisasterRecoveryCLIHandlerWithConfig, baseURL, tenantID, NewDisasterRecoveryCLIHandler, token |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | dbInstance, dbInstance, planName, topology, primaryRegion, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | GetRoutingPolicy, SyncSecretsToDR, ScaleWorkloads, planName, ctx, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | planID, key, GetRestoreOpByID, p, GetPlanByIdempotencyKey, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | ctx, err, SavePlan, plan |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | timeout, suBase, bearerToken, rmBase, NewGCPHTTPProvisionerAdapter, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | projectID, ExecutedSteps, targetID, stackName, projectID, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | ctx, closure@142, SaveEnvironment, env |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go` | rec, SaveProject, fromStatus, closure@80, err, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go` | record, Update, closure@134, ctx, record, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | TriggerSync, dryRun, repoURL, ctx, ctx, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | prune, GetDetailedDrift, GetApplicationStatus, appName, MockFullArgoClient, ... |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | verifier, ComputePKCES256Challenge, sum |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | resp, NewHTTPIdentityClientsAdapter, bearerToken, trimmed, repoSlug, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | st, tenantID, reason, it, ok, ... |
| `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go` | IdentityRepositoryPort |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | ctx, resolveCITrustRepoID, tenantID, ctx, appName, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | NewGCPArtifactAnalysisAdapter, bearerToken, baseURL, projectID, baseURL, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go` | timeout, baseURL, NewHTTPScannerAdapter, timeout |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | entry, GetActiveWaiver, imageDigest, digest, SetImageCVEs, ... |
| `src/features/kubernetes-workload-provisioning/index.go` | ApproverID, ActivePolicyException, PublicID |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | fallback, explicitPath, effectiveMode, primary, resolveFallback, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | namespace, vsYAML, namespace, quota, pb, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.kms.adapter.go` | ctx, plaintext, additionalData, err, keyURI, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | exists, record, lookupKey, found, GetByIdempotencyKey, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go` | correlationID, record, id, tier, resolveExternalID, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | fallback, clean, closure@592, tenantID, fallbackID, ... |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | exc, ctx, tenantID, err, namespace, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | workloadName, ctx, tenantID, ctx, GetActiveExceptionForWorkload, ... |
| `src/features/policy-as-code/index.go` | ApproverID, PublicID, ActiveWorkloadException |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | err, ctx, v, execInsertViolation |
| `src/features/policy-as-code/policy-as-code.module.go` | GetActiveExceptionForWorkload, exc, ctx, namespace, workloadName, ... |
| `src/features/role-based-access-control/internal/domain/machines/role-based-access-control.machine.go` | event, TransitionGrantStatus, GrantTransitionEvent, current |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | pdEndpoint, pdToken, apiToken, NewHTTPOIDCIntrospectorAdapter, HTTPOIDCIntrospectorAdapter, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | subjectID, ctx, role, closure@256, tenantID, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go` | path, base, path, path, sidecarURL |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | OIDCIntrospectorPort |
| `src/features/role-based-access-control/internal/infrastructure/queries/role-based-access-control.queries.go` | subjectID, BuildExistsCommand, ttl, jti, BuildRevocationSubKey, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | gErr, subjectID, closure@585, ctx, subjectID, ... |
| `src/features/role-based-access-control/role-based-access-control.module.go` | sessionID, tenantID, ForceRevokeIdentitySession, ctx, reason, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go` | msg, WriteErrorEnvelope, status, w, code, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | failedZone, costCenter, requestID, z, ValidateTraceabilityLabels, ... |
| `src/features/service-catalog/index.go` | Status, ID, Name, CatalogServiceSummary, Owner |
| `src/features/service-catalog/internal/service/service-catalog.service.go` | closure@60, id, tenantID, ctx, GetService |
| `src/features/service-catalog/service-catalog.module.go` | tenantID, err, GetServiceOwner, desc, serviceID, ... |
| `src/infra/clients/resilience/http_client.go` | RedirectErrMessage, Timeout, msg, BlockRedirects, cfg, ... |
| `src/infra/middleware/pagination.go` | sortKey, payloadBytes, EncodeCursor, filterHash, mac, ... |
| `src/infra/observability/logger.go` | key, Any, val |
| `src/shared/errors/application.error.go` | detail, fieldErrs, status, Code, message, ... |
| `src/shared/kernel/kernel.go` | Error |

## Connected Communities

- **internal/contracts +44 dirs** (34 cross-edges)
- **clients/cloudresource +14 dirs** (31 cross-edges)
- **infrastructure/adapters +19 dirs** (19 cross-edges)
- **infrastructure/adapters +28 dirs · make** (12 cross-edges)
- **infrastructure/adapters +13 dirs** (11 cross-edges)
- **infrastructure/adapters +44 dirs** (11 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (10 cross-edges)
- **domain/rules +24 dirs** (9 cross-edges)
- **infra/middleware +41 dirs** (8 cross-edges)
- **internal/contracts +14 dirs** (8 cross-edges)
- **infrastructure/adapters +6 dirs** (7 cross-edges)
- **infrastructure/adapters +21 dirs** (7 cross-edges)
- **infrastructure/adapters · withTenantTx** (4 cross-edges)
- **clients/gateway +16 dirs** (4 cross-edges)
- **cmd/idp +6 dirs** (4 cross-edges)
- **. +8 dirs · EncodeToString** (3 cross-edges)
- **role-based-access-control/tests +10 dirs** (3 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (2 cross-edges)
- **infrastructure/adapters +3 dirs** (2 cross-edges)
- **infrastructure/adapters +27 dirs** (2 cross-edges)
- **pkg/api +1 dirs** (2 cross-edges)
- **infrastructure/adapters +10 dirs** (2 cross-edges)
- **features/gitops-reconciliation · DiffManifests** (2 cross-edges)
- **rest/v1 +11 dirs · WriteDomainError** (1 cross-edges)
- **clients/resilience +2 dirs** (1 cross-edges)
- **infra/observability +19 dirs** (1 cross-edges)
- **identity-integration/internal** (1 cross-edges)
- **features/image-security +1 dirs** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TransitionWorkloadState** (1 cross-edges)
- **infrastructure/adapters · applyRolloutMutation** (1 cross-edges)
- **clients/rollouts +6 dirs** (1 cross-edges)
- **clients/rollouts +5 dirs** (1 cross-edges)
- **app/bridges +6 dirs · RecordIntegrationCall** (1 cross-edges)
- **internal/service +8 dirs** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **infra/middleware +4 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-450")
explore(operation:"context", task:"understand infrastructure/adapters +37 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
