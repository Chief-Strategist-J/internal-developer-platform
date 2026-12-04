---
name: gortex-domain-rules-26-dirs
description: "Work in the domain/rules +26 dirs area — 879 symbols across 30 files (79% cohesion)"
---

# domain/rules +26 dirs

879 symbols | 30 files | 79% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/orchestrator__governance.bridge.go`
- `src/app/modules.go`
- `src/features/autoscaling/autoscaling.module.go`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/autoscaling/internal/domain/rules/autoscaling.rules.go`
- `src/features/autoscaling/internal/domain/rules/autoscaling.serverless.rules.go`
- `src/features/autoscaling/tests/autoscaling_fixtures_test.go`
- `src/features/autoscaling/tests/autoscaling_test.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go`
- `src/features/deployment-orchestrator/index.go`
- `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go`
- `src/features/health-checks/health-checks.module.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/platform-regime/internal/contracts/platform-regime.types.go`
- `src/features/platform-regime/internal/domain/rules/platform-regime.rules.go`
- `src/infra/clients/cluster/posture_validator.go`
- `src/infra/clients/cluster/types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | append |
| `src/app/bridges/orchestrator__governance.bridge.go` | Environment, err, ctx, count, OrchestratorEcosystemBridge, ... |
| `src/app/modules.go` | out, modules, m, out, out, ... |
| `src/features/autoscaling/autoscaling.module.go` | namespace, replicas, EvaluateWorkloadPlan, namespace, tenantID, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | PodRangeSize, Canary, AllowedDisruptions, State, UsesTransactionPooler, ... |
| `src/features/autoscaling/internal/domain/rules/autoscaling.rules.go` | out, input, out, out, out, ... |
| `src/features/autoscaling/internal/domain/rules/autoscaling.serverless.rules.go` | out, serverless, evaluateHTTPScaleToZero, isBacklogSignal, plan, ... |
| `src/features/autoscaling/tests/autoscaling_fixtures_test.go` | operationsCases, all, all, closure@176, closure@84, ... |
| `src/features/autoscaling/tests/autoscaling_test.go` | t, input, t, spot, got, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go` | out, violations, lines, violations, input, ... |
| `src/features/deployment-orchestrator/index.go` | Replicas, EcosystemRequest, Namespace, Allowed, Environment, ... |
| `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go` | Stage, StageResult, Status, DurationMs, Message |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | secAllowed, polDur, stages, stages, stages, ... |
| `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go` | EvaluatePostDeployGovernance, EvaluatePreDeployGovernance, stubEcosystem |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | run, RecordAnalysisRun |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | ReadinessCheckResult, DependencyProbeResult, DependencyProbes, LatencyMs, Message, ... |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | tenantID, CheckReadiness, planID, result, err, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | appendTaggedFindings, item, in, violations, violations, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go` | out, out, ListAccessRequestsByEnv, envUID, a |
| `src/features/health-checks/health-checks.module.go` | CheckReadiness, ctx |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | ev, RecordAuditEvent |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | Rule, ExceptionApplied, Message, Violations, AdmissionReport, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | critical, violations, violations, critical, audViolations, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | RecordTimelineEvent, ctx, event |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | evaluateAdmission, ctx, mutations, closure@148, cmd |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | t, TestValidateImageSupplyChain_BreakglassBypass, violations, violations, validCfg, ... |
| `src/features/platform-regime/internal/contracts/platform-regime.types.go` | ComplianceViolation, Rule, Message |
| `src/features/platform-regime/internal/domain/rules/platform-regime.rules.go` | critical, ValidateWorkloadAgainstRegime, critical, critical, allowedReg, ... |
| `src/infra/clients/cluster/posture_validator.go` | compliant, remediation, spec, passed, spec, ... |
| `src/infra/clients/cluster/types.go` | Remediation, DataAccessLogsActive, ReleaseChannel, BackupAgentEnabled, Description, ... |

## Entry Points

- `src/app/bridges/orchestrator__governance.bridge.go::OrchestratorEcosystemBridge.EvaluatePostDeployGovernance`
- `src/app/bridges/orchestrator__governance.bridge.go::OrchestratorEcosystemBridge.EvaluatePreDeployGovernance`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go::ParallelGateRunnerAdapter.RunPreDeployGates`

## Connected Communities

- **role-based-access-control/tests +48 dirs** (47 cross-edges)
- **clients/cloudresource +24 dirs** (31 cross-edges)
- **clients/certificates +40 dirs** (12 cross-edges)
- **clients/gateway +13 dirs** (8 cross-edges)
- **app/bridges +42 dirs** (8 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (5 cross-edges)
- **app/bridges +18 dirs** (5 cross-edges)
- **features · mapToViolation** (5 cross-edges)
- **infrastructure/adapters +24 dirs** (4 cross-edges)
- **clients/resilience +12 dirs** (4 cross-edges)
- **infrastructure/adapters +16 dirs** (3 cross-edges)
- **infrastructure/adapters +41 dirs** (2 cross-edges)
- **infrastructure/adapters +13 dirs** (2 cross-edges)
- **environment-management/tests +10 dirs** (2 cross-edges)
- **autoscaling/tests · databaseCases** (2 cross-edges)
- **internal/contracts +9 dirs** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateMeshCRDCompatibilit…** (1 cross-edges)
- **. +3 dirs** (1 cross-edges)
- **cost-allocation/internal · StatementLine** (1 cross-edges)
- **features/cost-allocation · SelectRuleSet** (1 cross-edges)
- **app/bridges +30 dirs** (1 cross-edges)
- **infrastructure/adapters +9 dirs** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateSecretVolumeMounts_…** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateMeshSecurity_Produc…** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-335")
explore(operation:"context", task:"understand domain/rules +26 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/app/bridges/orchestrator__governance.bridge.go::OrchestratorEcosystemBridge.EvaluatePostDeployGovernance"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
