---
name: gortex-automated-rollback-tests-38-dirs
description: "Work in the automated-rollback/tests +38 dirs area — 1286 symbols across 53 files (78% cohesion)"
---

# automated-rollback/tests +38 dirs

1286 symbols | 53 files | 78% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/orchestrator__governance.bridge.go`
- `src/app/modules.go`
- `src/features/automated-rollback/automated-rollback.module.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go`
- `src/features/automated-rollback/internal/domain/rules/automated-rollback.rules.go`
- `src/features/automated-rollback/tests/automated_rollback_extensions_test.go`
- `src/features/automated-rollback/tests/automated_rollback_forensics_test.go`
- `src/features/automated-rollback/tests/automated_rollback_test.go`
- `src/features/autoscaling/autoscaling.module.go`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/autoscaling/internal/domain/rules/autoscaling.rules.go`
- `src/features/autoscaling/internal/domain/rules/autoscaling.serverless.rules.go`
- `src/features/autoscaling/tests/autoscaling_fixtures_test.go`
- `src/features/autoscaling/tests/autoscaling_test.go`
- `src/features/cost-allocation/internal/contracts/cost-allocation.types.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go`
- `src/features/cost-allocation/tests/cost-allocation_fixtures_test.go`
- `src/features/cost-allocation/tests/cost-allocation_guardrails_test.go`
- `src/features/cost-allocation/tests/cost-allocation_rules_test.go`
- `src/features/deployment-orchestrator/index.go`
- `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go`
- `src/features/environment-management/tests/environment_management_test_doubles_test.go`
- `src/features/environment-management/tests/environment_registry_test.go`
- `src/features/health-checks/health-checks.module.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/infrastructure-as-code/infrastructure-as-code.module.go`
- `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.types.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.approval.rules.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.policy.rules.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.rules.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.publisher.adapter.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.state.adapter.go`
- `src/features/infrastructure-as-code/tests/infrastructure_as_code_rules_test.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/service-templates/internal/contracts/service-templates.schema.go`
- `src/features/service-templates/internal/contracts/service-templates.types.go`
- `src/features/service-templates/internal/domain/rules/parameter-validation.rules.go`
- `src/features/service-templates/tests/service_templates_test_helpers_test.go`
- `src/infra/clients/cluster/posture_validator.go`
- `src/infra/clients/cluster/types.go`
- `src/infra/config/iac.config.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Compile, slices, append, Contains |
| `src/app/bridges/orchestrator__governance.bridge.go` | Health, err, msg, err, countReport, ... |
| `src/app/modules.go` | out, Routes, m, out |
| `src/features/automated-rollback/automated-rollback.module.go` | rb, out, buildLifecycles, svc, out, ... |
| `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go` | overrides, probe, fields, name, ok, ... |
| `src/features/automated-rollback/internal/domain/rules/automated-rollback.rules.go` | EvaluatePreflight, out, targetSHA, checkFreezeAndBreaker, entry, ... |
| `src/features/automated-rollback/tests/automated_rollback_extensions_test.go` | AppendOutboxEvent, eventType |
| `src/features/automated-rollback/tests/automated_rollback_forensics_test.go` | name, name, DeleteCanaryPod, IsolateCanaryPod, name, ... |
| `src/features/automated-rollback/tests/automated_rollback_test.go` | t, TestRules_PreflightBlocksContractMigrationAndFrozenSHA, freeze, dec, pol, ... |
| `src/features/autoscaling/autoscaling.module.go` | replicas, replicas, workloadName, EvaluateWorkloadPlan, ctx, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | StatefulBudgetSeconds, Disruption, OnSpot, TierPolicy, DeadLetterConfigured, ... |
| `src/features/autoscaling/internal/domain/rules/autoscaling.rules.go` | out, out, input, out, out, ... |
| `src/features/autoscaling/internal/domain/rules/autoscaling.serverless.rules.go` | out, out, out, plan, isBacklogSignal, ... |
| `src/features/autoscaling/tests/autoscaling_fixtures_test.go` | closure@98, closure@123, ceilingCases, closure@82, closure@132, ... |
| `src/features/autoscaling/tests/autoscaling_test.go` | t, got, db, got, TestEvaluateKafkaPartitionCapping_WithinPartitionsAllowed, ... |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | Location, ExportDataset, RetentionLocked, DataBearing, Approver, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go` | missing, lines, violations, out, EvaluateOptimiserAction, ... |
| `src/features/cost-allocation/tests/cost-allocation_fixtures_test.go` | total, code, lines, violations, line, ... |
| `src/features/cost-allocation/tests/cost-allocation_guardrails_test.go` | got, t, TestBudget_SpendCapOnProductionPages, got, TestBudget_IncompleteAndUnapprovedOverrunTicketed, ... |
| `src/features/cost-allocation/tests/cost-allocation_rules_test.go` | input, TestAllocation_EstimateSourceBlocksPublication, input, got, TestAllocation_UnlabelledSpendIsHeldInPlatformAndTicketed, ... |
| `src/features/deployment-orchestrator/index.go` | TenantID, EcosystemStageReport, Status, Replicas, TargetSHA, ... |
| `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go` | StageResult, Stage, Message, DurationMs, Status |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | buildGateStages, stages, spec, passMsg, reason, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | run, RecordAnalysisRun |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | dst, findings, in, expectedFolder, findings, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | apis, resolveRequiredGCPAPIs, apis, envType, a |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go` | r, cloudBuildStep, iam, Args, collectIAMFindings, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go` | steps, planHash, steps, missing, planArgs, ... |
| `src/features/environment-management/tests/environment_management_test_doubles_test.go` | ExecuteStepWithPlan, targetID, planHash, stepID |
| `src/features/environment-management/tests/environment_registry_test.go` | req, AuthenticateAndAuthorizeHTTP |
| `src/features/health-checks/health-checks.module.go` | CheckReadiness, ctx |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | ev, RecordAuditEvent |
| `src/features/infrastructure-as-code/infrastructure-as-code.module.go` | it, sc, in, out, catalogFromConfig, ... |
| `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.types.go` | PlannedResource, KeyLabel, Name, IAMActions, Address, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.approval.rules.go` | roles, RequiredRoles, cost, roles, p, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.policy.rules.go` | m, out, r, out, hasAction, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.rules.go` | v, checkInputType, ok, inputs, ok, ... |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.publisher.adapter.go` | Publish, ev |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.state.adapter.go` | Restore, stackKey |
| `src/features/infrastructure-as-code/tests/infrastructure_as_code_rules_test.go` | name, in, TestRules_ValidateInputs_Branches, err, cases, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | AdmissionViolation, Rule, Message |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | prodCrit, namespace, violations, violations, imgViolations, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | event, ctx, RecordTimelineEvent |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | verdict, DetectionPair, PolicyID, Enforcement, applyAdmissionViolation, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | effective, collectEffectivePermissions, roleName, effective, roleDefs, ... |
| `src/features/service-templates/internal/contracts/service-templates.schema.go` | toProblemFields, fields, out, f, out |
| `src/features/service-templates/internal/contracts/service-templates.types.go` | Detail, RuleID, DomainFieldViolation, Pointer |
| `src/features/service-templates/internal/domain/rules/parameter-validation.rules.go` | validateSingleAnswer, err, ptr, ptr, spec, ... |
| `src/features/service-templates/tests/service_templates_test_helpers_test.go` | in, trees, repoURL, FetchRepoFiles, openedPR, ... |
| `src/infra/clients/cluster/posture_validator.go` | compliant, spec, remediation, spec, remediation, ... |
| `src/infra/clients/cluster/types.go` | ClusterID, Passed, ProjectID, BackupAgentEnabled, Description, ... |
| `src/infra/config/iac.config.go` | AllowedTypes, Tolerant, DataBearing, Inputs, IaCModuleConfig, ... |
| `src/shared/errors/application.error.go` | Rule, Pointer, ProblemFieldError, Detail |

## Connected Communities

- **gitops-reconciliation/tests +44 dirs** (39 cross-edges)
- **infrastructure/adapters +23 dirs** (34 cross-edges)
- **infrastructure/adapters +39 dirs** (14 cross-edges)
- **infrastructure/adapters +59 dirs** (13 cross-edges)
- **infra/observability +27 dirs** (7 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (6 cross-edges)
- **features/cost-allocation · compliantInput** (6 cross-edges)
- **infrastructure/adapters +41 dirs** (5 cross-edges)
- **internal/contracts +19 dirs** (5 cross-edges)
- **infrastructure/adapters +68 dirs** (4 cross-edges)
- **cmd/idp +14 dirs** (3 cross-edges)
- **infrastructure/adapters +33 dirs** (3 cross-edges)
- **domain/rules +6 dirs** (2 cross-edges)
- **app/bridges +46 dirs** (2 cross-edges)
- **. +1 dirs · assignSettingValue** (2 cross-edges)
- **infrastructure/adapters +6 dirs** (2 cross-edges)
- **internal/service +11 dirs** (2 cross-edges)
- **features/automated-rollback · NewOutboxRelayLifecycle** (1 cross-edges)
- **. +2 dirs · applyIntEnvOverrides** (1 cross-edges)
- **cost-allocation/internal · StatementLine** (1 cross-edges)
- **features/cost-allocation · SelectRuleSet** (1 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (1 cross-edges)
- **features/infrastructure-as-code · TestRules_UpgradeJustification_…** (1 cross-edges)
- **role-based-access-control/tests +12 dirs** (1 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (1 cross-edges)
- **automated-rollback/tests +6 dirs** (1 cross-edges)
- **internal/contracts +15 dirs** (1 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (1 cross-edges)
- **app/bridges +1 dirs · TestOrchestratorRollbackBridge_…** (1 cross-edges)
- **features/automated-rollback · TestQuarantineReaperLifecycleRu…** (1 cross-edges)
- **infra/middleware +32 dirs** (1 cross-edges)
- **features/automated-rollback +3 dirs** (1 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-243")
explore(operation:"context", task:"understand automated-rollback/tests +38 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
