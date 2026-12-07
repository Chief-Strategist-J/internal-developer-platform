---
name: gortex-domain-rules-24-dirs
description: "Work in the domain/rules +24 dirs area — 817 symbols across 29 files (80% cohesion)"
---

# domain/rules +24 dirs

817 symbols | 29 files | 80% cohesion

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
- `src/features/deployment-orchestrator/deployment-orchestrator.module.go`
- `src/features/deployment-orchestrator/index.go`
- `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go`
- `src/features/health-checks/health-checks.module.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go`
- `src/infra/clients/cluster/posture_validator.go`
- `src/infra/clients/cluster/types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | append |
| `src/app/bridges/orchestrator__governance.bridge.go` | EvaluatePostDeployGovernance, exists, err, err, reports, ... |
| `src/app/modules.go` | out, m, Lifecycles, out, Routes, ... |
| `src/features/autoscaling/autoscaling.module.go` | replicas, err, defaultEvaluatePlanInput, tenantID, namespace, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | Tier, ConsumerMaxReplicas, RolloutSurgePods, ClusterState, Vertical, ... |
| `src/features/autoscaling/internal/domain/rules/autoscaling.rules.go` | out, out, EvaluateSignalNotIdle, out, EvaluateCeilingsChain, ... |
| `src/features/autoscaling/internal/domain/rules/autoscaling.serverless.rules.go` | out, out, db, out, out, ... |
| `src/features/autoscaling/tests/autoscaling_fixtures_test.go` | all, compliantPlan, closure@81, closure@95, negativeCase, ... |
| `src/features/autoscaling/tests/autoscaling_test.go` | got, code, tt, err, TestEvaluatePubSubConsumerFloor_CompliantConsumerAllowed, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go` | rule, lines, violations, violations, EvaluateUnlabelled, ... |
| `src/features/deployment-orchestrator/deployment-orchestrator.module.go` | eco |
| `src/features/deployment-orchestrator/index.go` | Allowed, EcosystemStageReport, Namespace, Replicas, ServiceName, ... |
| `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go` | StageResult, Message, DurationMs, Status, Stage |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | buildGateStage, stages, hasIdentity, spec, err, ... |
| `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go` | EvaluatePostDeployGovernance, stubEcosystem, EvaluatePreDeployGovernance |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | MetricName, ID, ThresholdValue, Verdict, CorrelationID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | run, RecordAnalysisRun |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | violations, api, violations, violations, violations, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go` | m, b, out, collectIAMFindings, iam |
| `src/features/health-checks/health-checks.module.go` | CheckReadiness, ctx |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | RecordAuditEvent, ev |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | Rule, Message, AdmissionViolation |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | validateActivePassiveDR, violations, violations, imgViolations, violations, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | event, ctx, RecordTimelineEvent |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | PolicyViolation, ExternalID, verdict, Severity, policy, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | req, roleDefs, roleName, collectEffectivePermissions, effective, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go` | ev, EnqueueAuditEvent, ctx |
| `src/infra/clients/cluster/posture_validator.go` | remediation, evaluateDatabaseEncryptionControl, remediation, remediation, passed, ... |
| `src/infra/clients/cluster/types.go` | Remediation, BinaryAuthorization, Description, PostureCheckResult, ClusterID, ... |

## Connected Communities

- **clients/cloudresource +14 dirs** (27 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (19 cross-edges)
- **infrastructure/adapters +28 dirs · make** (8 cross-edges)
- **infra/observability +19 dirs** (6 cross-edges)
- **infrastructure/adapters +44 dirs** (5 cross-edges)
- **clients/gateway +16 dirs** (5 cross-edges)
- **clients/resilience +17 dirs** (5 cross-edges)
- **features · mapToViolation** (5 cross-edges)
- **internal/contracts +44 dirs** (5 cross-edges)
- **infrastructure/adapters +37 dirs** (3 cross-edges)
- **infrastructure/adapters +28 dirs · int** (3 cross-edges)
- **cmd/idp +16 dirs** (2 cross-edges)
- **infrastructure/adapters +10 dirs** (1 cross-edges)
- **infra/middleware +41 dirs** (1 cross-edges)
- **app/bridges +19 dirs** (1 cross-edges)
- **infrastructure/adapters +21 dirs** (1 cross-edges)
- **features/cost-allocation · SelectRuleSet** (1 cross-edges)
- **. +3 dirs** (1 cross-edges)
- **infrastructure/adapters +19 dirs** (1 cross-edges)
- **cost-allocation/internal · StatementLine** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-159")
explore(operation:"context", task:"understand domain/rules +24 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
