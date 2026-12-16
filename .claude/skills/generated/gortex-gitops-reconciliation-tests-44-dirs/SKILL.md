---
name: gortex-gitops-reconciliation-tests-44-dirs
description: "Work in the gitops-reconciliation/tests +44 dirs area — 749 symbols across 54 files (59% cohesion)"
---

# gitops-reconciliation/tests +44 dirs

749 symbols | 54 files | 59% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/cmd/idp/main.go`
- `src/cmd/idp/tunnel_adapter.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.types.go`
- `src/features/automated-rollback/internal/domain/rules/automated-rollback.rules.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/forensic_k8s.adapter.go`
- `src/features/automated-rollback/internal/service/automated-rollback.service.go`
- `src/features/automated-rollback/tests/automated_rollback_extensions_test.go`
- `src/features/automated-rollback/tests/automated_rollback_forensic_adapters_test.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/environment-management/environment-management.module.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/internal/service/environment-management.registry.service.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/image-security/internal/service/image-security.service.go`
- `src/features/image-security/tests/image_security_rules_test.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.scm.adapter.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.drift.service.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go`
- `src/features/platform-regime/tests/platform_regime_test.go`
- `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go`
- `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/policy-as-code/tests/policy_service_workflow_test.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go`
- `src/features/service-templates/tests/service_templates_architecture_test.go`
- `src/infra/clients/gitops/gitops_test.go`
- `src/infra/clients/resilience/bulkhead.go`
- `src/infra/middleware/api_contract.go`
- `src/infra/observability/instrument/instrument_test.go`
- `src/shared/errors/application.error.go`
- `src/shared/kernel/capabilities/authz/authz.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Trim, len, Parse, New, Split |
| `src/cmd/idp/main.go` | base, target, name, parts, base, ... |
| `src/cmd/idp/tunnel_adapter.go` | tailCaptureWriter, buf, max, Write, p |
| `src/features/automated-rollback/internal/contracts/automated-rollback.types.go` | PrincipalRoles, ApprovedByRole, AllCanaryStepsHaveAnalysis, StableHealthy, TargetSHA, ... |
| `src/features/automated-rollback/internal/domain/rules/automated-rollback.rules.go` | services, policy, EvaluateFirstDeploy, now, in, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/forensic_k8s.adapter.go` | expires, items, closure@264, pods, quarantinedPodsFrom, ... |
| `src/features/automated-rollback/internal/service/automated-rollback.service.go` | decision, applyFirstDeployGate, ctx, clean, reasons, ... |
| `src/features/automated-rollback/tests/automated_rollback_extensions_test.go` | r, ctx, svc, want, repo, ... |
| `src/features/automated-rollback/tests/automated_rollback_forensic_adapters_test.go` | err, err, t, pod, err, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go` | gapDays, EvaluateExportGaps |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | injected, isPodReady, pod, sidecarHealthy, sidecarInjected, ... |
| `src/features/environment-management/environment-management.module.go` | out, topo, in, mapBootstrapProfiles, mapped, ... |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | DisplayName, RoleKeys, AccountID, BootstrapSAProfile, Roles |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | id, cleanPrefix, ValidateRegionsSubset, prefix, GenerateOpaqueProjectID, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | flows, idx, dst, Role, Member, ... |
| `src/features/environment-management/internal/service/environment-management.registry.service.go` | pid, ctx, addRegions, region, envClass, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | SyncWave, Resources, GroupManifestsBySyncWave, SortBySyncWave, currentBatch, ... |
| `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go` | manifests, span, PlanReconciliationDAG, ctx, closure@57, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | ctx, branch, repoURL, closure@197, RefreshAppsForRepo |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | b, b, i, BenchmarkExecuteReconciliationPlan, i, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | TestSyncWaveGroupingRule, manifests, batches, t |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go` | manifests, t, sorted, TestSortBySyncWave |
| `src/features/image-security/internal/contracts/image-security.types.go` | ImageDigest, PodSlotImageRef, SourceRepo, BuilderID, IsSignedCommit, ... |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | ValidateImageProvenance, slotOk, list, prov, slotViolations, ... |
| `src/features/image-security/internal/service/image-security.service.go` | wErr, vexList, applyWaiversAndVEX, ctx, vexErr, ... |
| `src/features/image-security/tests/image_security_rules_test.go` | allowlist, t, ok, provValid, violations, ... |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.scm.adapter.go` | Commits |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.drift.service.go` | stackParts, p, key |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go` | trimmed, urlPath, extractWorkloadID, parts, id |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | ListTimelineEvents, limit, matched, i, end, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | err, validatePlatformRegime, res, cmd, ctx |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | cfg, cmd, violations, violations, t, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go` | steps, i, err, ctx, expected, ... |
| `src/features/platform-regime/tests/platform_regime_test.go` | regime, violations, ok, cmd, t, ... |
| `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go` | trimmed, urlPath, parts, parts, extractPolicyID, ... |
| `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go` | buildActiveExceptionSet, active, exc, exceptions, ts |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | policy, EvaluatedRuleCount, activeExceptions, input, TenantID, ... |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | input, populateAdmissionContext, ctx, policies, persistAdmissionViolations, ... |
| `src/features/policy-as-code/tests/policy_service_workflow_test.go` | t, err, policyInput, repo, testCases, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | r, extractSubjectIDFromRequest, parts, parts, trimmed, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | PermissionUsageRecord, EvaluatedAt, NextCursor, Action, AccessGrantPage, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | FlattenRoleHierarchyPermissions, roles, roleDefs, roles, AnalyzeLeastPrivilege, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | scanRolePermissionRow, closure@372, name, rawPerms, err, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | roles, p, perms, roles, r, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | usage, usage, staleWindow, roleFindings, f, ... |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | pruned, report, now, t, roles, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go` | EnqueueAuditEvent, ev, ctx |
| `src/features/service-templates/tests/service_templates_architecture_test.go` | total, countASTParams, fl, total, f |
| `src/infra/clients/gitops/gitops_test.go` | files, t, ctx, err, res, ... |
| `src/infra/clients/resilience/bulkhead.go` | InFlight |
| `src/infra/middleware/api_contract.go` | advanceJSONBoundsStack, stack, stack, delim, maxItems, ... |
| `src/infra/observability/instrument/instrument_test.go` | spans, ev, err, hasStack, wg, ... |
| `src/shared/errors/application.error.go` | out, e, out, maxItems, buildSortedFieldErrors, ... |
| `src/shared/kernel/capabilities/authz/authz.go` | Resource, Action |

## Connected Communities

- **automated-rollback/tests +38 dirs** (40 cross-edges)
- **infrastructure/adapters +39 dirs** (36 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (18 cross-edges)
- **infrastructure/adapters +68 dirs** (15 cross-edges)
- **environment-management/tests +28 dirs** (15 cross-edges)
- **infrastructure/adapters +26 dirs** (15 cross-edges)
- **infrastructure/adapters +23 dirs** (12 cross-edges)
- **infrastructure/adapters +59 dirs** (9 cross-edges)
- **infrastructure/adapters +41 dirs** (8 cross-edges)
- **automated-rollback/tests +6 dirs** (6 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (6 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (6 cross-edges)
- **internal/contracts +23 dirs** (5 cross-edges)
- **rest/v1 +14 dirs** (5 cross-edges)
- **infra/observability +27 dirs** (4 cross-edges)
- **internal/contracts +19 dirs** (3 cross-edges)
- **role-based-access-control/tests +12 dirs** (3 cross-edges)
- **. +4 dirs** (3 cross-edges)
- **infrastructure/adapters +6 dirs** (2 cross-edges)
- **clients/rollouts +6 dirs** (2 cross-edges)
- **internal/infrastructure · withFeatureTx** (2 cross-edges)
- **. +7 dirs** (2 cross-edges)
- **infra/middleware +32 dirs** (2 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (2 cross-edges)
- **infrastructure/adapters +33 dirs** (2 cross-edges)
- **infrastructure/adapters +8 dirs** (2 cross-edges)
- **infrastructure/lifecycle +9 dirs** (1 cross-edges)
- **google +9 dirs** (1 cross-edges)
- **clients/argocd** (1 cross-edges)
- **clients/gitops** (1 cross-edges)
- **app/bridges +46 dirs** (1 cross-edges)
- **platform-regime/internal · PlatformRegimePolicyRecord** (1 cross-edges)
- **features/policy-as-code · TestPolicyViolationPersistenceA…** (1 cross-edges)
- **cmd/idp +5 dirs** (1 cross-edges)
- **automated-rollback/tests +8 dirs** (1 cross-edges)
- **infrastructure-as-code/tests +3 dirs** (1 cross-edges)
- **. +2 dirs · applyIntEnvOverrides** (1 cross-edges)
- **features/automated-rollback · RollbackPolicyConfig** (1 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (1 cross-edges)
- **features/policy-as-code · TestPolicyRules_NonExceptableCa…** (1 cross-edges)
- **. +2 dirs · BuildPprofURL** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-391")
explore(operation:"context", task:"understand gitops-reconciliation/tests +44 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
