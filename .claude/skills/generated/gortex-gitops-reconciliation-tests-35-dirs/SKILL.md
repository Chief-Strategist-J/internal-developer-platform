---
name: gortex-gitops-reconciliation-tests-35-dirs
description: "Work in the gitops-reconciliation/tests +35 dirs area — 563 symbols across 45 files (59% cohesion)"
---

# gitops-reconciliation/tests +35 dirs

563 symbols | 45 files | 59% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/cmd/idp/main.go`
- `src/features/autoscaling/tests/autoscaling_test.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_outbox_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/image-security/internal/service/image-security.service.go`
- `src/features/image-security/tests/image_security_rules_test.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go`
- `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.postgres.repository.adapter.go`
- `src/features/platform-regime/tests/platform_regime_test.go`
- `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go`
- `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/policy-as-code/tests/policy_service_workflow_test.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/infra/clients/gateway/route_generator.go`
- `src/infra/clients/gateway/types.go`
- `src/infra/clients/gitops/committer.go`
- `src/infra/clients/gitops/gitops_test.go`
- `src/infra/clients/resilience/bulkhead.go`
- `src/infra/middleware/api_contract.go`
- `src/infra/observability/instrument/instrument_test.go`
- `src/shared/errors/application.error.go`
- `src/shared/kernel/capabilities/authz/authz.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Split, sort, New, SliceStable, copy, ... |
| `src/cmd/idp/main.go` | base, resolveImageServiceName, base, parts, target, ... |
| `src/features/autoscaling/tests/autoscaling_test.go` | TestEvaluateBudget_ApprovedOverrunAllowed, got, budget, t |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go` | EvaluateExportGaps, gapDays |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | isPodReady, aggregatePodHealth, sidecarHealthy, sidecarHealthy, cond, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go` | ListOutbox, out |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | batches, manifests, ResourceManifest, Name, batches, ... |
| `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go` | PlanReconciliationDAG, ctx, span, ExecuteReconciliationPlan, sorted, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | branch, ctx, closure@197, repoURL, RefreshAppsForRepo |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go` | cfg, resolveSealedSecretRef, ref |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_outbox_test.go` | cmd, outbox, svc, err, TestGitOpsReconciliationOutboxEventEmission, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | i, manifests, BenchmarkSortBySyncWave, b |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | batches, TestSyncWaveGroupingRule, t, manifests |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go` | TestSortBySyncWave, sorted, manifests, t |
| `src/features/image-security/internal/contracts/image-security.types.go` | ImageDigest, Attested, Slot, ImageName, PodSlotImageRef |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | slot, evaluateSlotAndProvenanceGuards, provOk, isProd, allowedRepos, ... |
| `src/features/image-security/internal/service/image-security.service.go` | applyWaiversAndVEX, vexList, w, cmd, vexErr, ... |
| `src/features/image-security/tests/image_security_rules_test.go` | okUnpinned, unpinnedSlots, TestValidatePodSlotsAdmission_DSLOT, slots, t, ... |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go` | extractWorkloadID, id, parts, urlPath, trimmed |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | end, offset, matched, end, workloadID, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | cmd, err, validatePlatformRegime, ctx, res |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | violations, violations, cmd, violations, violations, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go` | i, t, steps, cmd, expectedSteps, ... |
| `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.postgres.repository.adapter.go` | err, regionsRaw, regions, decodeResidencyRegions |
| `src/features/platform-regime/tests/platform_regime_test.go` | t, TestValidateWorkloadAgainstRegime, ok, cmd, violations, ... |
| `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go` | id, policyID, expectedSub, parts, urlPath, ... |
| `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go` | Policies, TotalPoliciesEvaluated, active, report, workload, ... |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | AdmissionVerdict, verdict, AppliedExceptions, isEvaluableAdmissionPolicy, verdict, ... |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | err, policy, workloadID, err, executeExceptionRequest, ... |
| `src/features/policy-as-code/tests/policy_service_workflow_test.go` | created, repo, adHocPolicy, input, policyInput, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | r, parts, extractGrantIDFromRequest, parts, extractSubjectIDFromRequest, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | HasMore, Items, AccessGrantPage, NextCursor |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | key, set, perms, p, BuildPermissionHashset |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | copied, ListEvents |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | roles, r, subjectToAuthzContext, sub, p, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | r, req, closure@345, roleDefs, flattenSubjectPermissions, ... |
| `src/infra/clients/gateway/route_generator.go` | rule, m, ruleDTO, Matches, rules, ... |
| `src/infra/clients/gateway/types.go` | Matches, BackendRefs, HTTPRouteRule |
| `src/infra/clients/gitops/committer.go` | files, file, sortedFiles, treeHasher, closure@70, ... |
| `src/infra/clients/gitops/gitops_test.go` | err, files, TestGitManifestCommitterSuccess, t, ctx, ... |
| `src/infra/clients/resilience/bulkhead.go` | InFlight |
| `src/infra/middleware/api_contract.go` | ok, stack, tok, maxDepth, stack, ... |
| `src/infra/observability/instrument/instrument_test.go` | spans, hasStack, t, inner, closure@58, ... |
| `src/shared/errors/application.error.go` | buildSortedFieldErrors, out, Detail, closure@148, e, ... |
| `src/shared/kernel/capabilities/authz/authz.go` | Action, Resource |

## Connected Communities

- **infrastructure/adapters +28 dirs · make** (29 cross-edges)
- **domain/rules +24 dirs** (26 cross-edges)
- **infrastructure/adapters +19 dirs** (19 cross-edges)
- **internal/contracts +44 dirs** (13 cross-edges)
- **infrastructure/adapters +44 dirs** (12 cross-edges)
- **clients/cloudresource +14 dirs** (10 cross-edges)
- **infrastructure/adapters +27 dirs** (9 cross-edges)
- **infrastructure/adapters +10 dirs** (8 cross-edges)
- **infra/observability +19 dirs** (6 cross-edges)
- **infra/middleware +41 dirs** (4 cross-edges)
- **gitops-reconciliation/tests +5 dirs · TestLivePostgresGitOpsReconcili…** (4 cross-edges)
- **clients/gateway +16 dirs** (4 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (3 cross-edges)
- **features/role-based-access-control · bfsHierarchyPermissions** (3 cross-edges)
- **infrastructure/adapters +37 dirs** (3 cross-edges)
- **. +8 dirs · EncodeToString** (2 cross-edges)
- **clients/rollouts +6 dirs** (2 cross-edges)
- **cmd/idp +6 dirs** (2 cross-edges)
- **rest/v1 +11 dirs · HandlerFunc** (2 cross-edges)
- **infrastructure/adapters +28 dirs · int** (2 cross-edges)
- **role-based-access-control/tests +10 dirs** (2 cross-edges)
- **infrastructure/adapters +21 dirs** (2 cross-edges)
- **app/bridges +19 dirs** (1 cross-edges)
- **role-based-access-control/internal · AnalyzeLeastPrivilege** (1 cross-edges)
- **features/policy-as-code · TestPolicyRules_ValidateExcepti…** (1 cross-edges)
- **cmd/idp +16 dirs** (1 cross-edges)
- **clients/gateway · HTTPRouteBackendRef** (1 cross-edges)
- **rest/v1 +11 dirs · WriteDomainError** (1 cross-edges)
- **infra/config +4 dirs** (1 cross-edges)
- **infra/observability +12 dirs** (1 cross-edges)
- **infrastructure/adapters +3 dirs** (1 cross-edges)
- **features/policy-as-code · TestPolicyViolationPersistenceA…** (1 cross-edges)
- **clients/gitops** (1 cross-edges)
- **features/gitops-reconciliation · BuildModule** (1 cross-edges)
- **features/image-security · TestValidateImageProvenance_B01…** (1 cross-edges)
- **platform-regime/internal** (1 cross-edges)
- **features/policy-as-code · TestPolicyRules_NonExceptableCa…** (1 cross-edges)
- **internal/service +8 dirs** (1 cross-edges)
- **features · mapToViolation** (1 cross-edges)
- **. +2 dirs · applyIntEnvOverrides** (1 cross-edges)
- **clients/argocd** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-301")
explore(operation:"context", task:"understand gitops-reconciliation/tests +35 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
