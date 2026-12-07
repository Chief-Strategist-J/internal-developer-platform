---
name: gortex-infrastructure-adapters-44-dirs
description: "Work in the infrastructure/adapters +44 dirs area — 1455 symbols across 70 files (67% cohesion)"
---

# infrastructure/adapters +44 dirs

1455 symbols | 70 files | 67% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:go.opentelemetry.io/otel/attribute`
- `external-call::dep:go.opentelemetry.io/otel/trace`
- `src/features/autoscaling/internal/api/rest/v1/autoscaling.rest.handler.go`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/autoscaling/internal/service/autoscaling.service.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go`
- `src/features/deployment-orchestrator/internal/service/deployment-orchestrator.service.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go`
- `src/features/deployment-strategies/tests/port_conformance_test.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go`
- `src/features/environment-management/tests/environment_registry_test.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/ports/gitops-reconciliation.repository.port.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/machines/image-security.machine.go`
- `src/features/image-security/internal/domain/workflows/image-security.workflow.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.postgres.repository.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/ports/image-security.repository.port.go`
- `src/features/image-security/internal/service/image-security.service.go`
- `src/features/image-security/tests/image_security_rules_test.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.memory.repository.adapter.go`
- `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.postgres.repository.adapter.go`
- `src/features/platform-regime/internal/infrastructure/ports/platform-regime.repository.port.go`
- `src/features/platform-regime/internal/service/platform-regime.service.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go`
- `src/infra/clients/resilience/executor.go`
- `src/infra/middleware/api_contract_v2_test.go`
- `src/infra/middleware/http_chain.middleware.go`
- `src/infra/middleware/idempotency.middleware.go`
- `src/infra/middleware/rbac.middleware.go`
- `src/infra/observability/instrument/depth.go`
- `src/infra/observability/instrument/instrument_test.go`
- `src/infra/observability/instrument/snapshot.go`
- `src/infra/observability/instrument/span.go`
- `src/infra/observability/metrics.go`
- `src/infra/observability/tracer.go`
- `src/shared/errors/application.error.go`
- `src/shared/kernel/capabilities/authz/authz.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Caller, error, FuncForPC |
| `external-call::dep:go.opentelemetry.io/otel/attribute` | go.opentelemetry.io/otel/attribute |
| `external-call::dep:go.opentelemetry.io/otel/trace` | go.opentelemetry.io/otel/trace |
| `src/features/autoscaling/internal/api/rest/v1/autoscaling.rest.handler.go` | cause, outcome, w, attrs, evaluationOutcome, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | Violations, Allowed, Evaluation |
| `src/features/autoscaling/internal/service/autoscaling.service.go` | closure@40, invariants, annotateEvaluation, mapPlanToAttributes, plan, ... |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | annotateAllocation, allocation, violation, ctx |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | req, closure@257, ProvisionAndDeploy, ctx |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go` | ctx, tenantID, queryErr, ctx, closure@150, ... |
| `src/features/deployment-orchestrator/internal/service/deployment-orchestrator.service.go` | ctx, StartDeployment, rawReq, closure@70 |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | preflight, resolveNamespace, err, limiter, errKind, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | err, SetForcedError |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | err, SetForcedError |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | SetForcedError, err |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | SetForcedError, err |
| `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go` | startTime, tenantID, disabled, err, weightPct, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go` | closure@45, closure@126, args, execUpdateExecutionStatus, scanErr, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | err, startTime, samples, closure@121, tenantID, ... |
| `src/features/deployment-strategies/tests/port_conformance_test.go` | err, err, ctx, report, runOrchestratorPortConformance, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | plan, ctx, ctx, datasetID, UpdatePlan, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | GetEnvironment, envUID, ctx, closure@185 |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go` | tenantID, err, err, err, ctx, ... |
| `src/features/environment-management/tests/environment_registry_test.go` | AuthenticateAndAuthorizeHTTP, req |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | ctx, span, w, meta, ctx, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | ctx, closure@146, closure@26, eventID, event, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/ports/gitops-reconciliation.repository.port.go` | OutboxPort |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | closure@201, executeStatefulRollback, tenantID, InspectDrift, closure@142, ... |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | providedRoster, closure@549, TriggerReconciliation, ctx, tenantID |
| `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go` | digestWorkloadsPayload, r, Workloads, HandleInventoryByDigest, err, ... |
| `src/features/image-security/internal/contracts/image-security.types.go` | Vulnerabilities, Justification, ID, HighestPriority, UnknownTriageSLAHours, ... |
| `src/features/image-security/internal/domain/machines/image-security.machine.go` | next, current, event, ImageScanEvent, TransitionScanState, ... |
| `src/features/image-security/internal/domain/workflows/image-security.workflow.go` | ctx, ctx, trusted, cmd, ctx, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.postgres.repository.adapter.go` | ctx, exec, tenantID, cveID, count, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | imageDigest, tenantID, ctx, r, tenantID, ... |
| `src/features/image-security/internal/infrastructure/ports/image-security.repository.port.go` | DigestVEXRepositoryPort, RuntimeInventoryRepositoryPort, ImageScanRepositoryPort, SecurityWaiverRepositoryPort, DigestQuarantineRepositoryPort |
| `src/features/image-security/internal/service/image-security.service.go` | tenantID, emitScanTransitionEvents, ctx, closure@323, err, ... |
| `src/features/image-security/tests/image_security_rules_test.go` | err, TestImageSecurityStateMachine_Transitions, err, s2, t, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | ctx, closure@334, ProvisionStep, BackendPolicyYAML, closure@337, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | GetWorkloadHealth, namespace, closure@557, workloadName, ctx |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | GetWorkload, id, ctx, tenantID, closure@494 |
| `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.memory.repository.adapter.go` | GetActive, closure@77, closure@59, v, closure@34, ... |
| `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.postgres.repository.adapter.go` | db, tx, tenantID, record, supersedePreviousActive, ... |
| `src/features/platform-regime/internal/infrastructure/ports/platform-regime.repository.port.go` | PlatformRegimeRepositoryPort |
| `src/features/platform-regime/internal/service/platform-regime.service.go` | input, ctx, res, EvaluateWorkloadCompliance, closure@83, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | violationSpanAttrs, v |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | ctx, ListActiveViolations, closure@101, tenantID, closure@241, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | ResourceClass, ResourceID, UntrackedIntents, TenantID, DecidedBy, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | AcquireSagaLock, tenantID, closure@88, ReleaseSagaLock, RunSweeper, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go` | ListIntents, limit, tenantID, ctx, closure@59 |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go` | reservations, closure@141, ceilings, Reserve, reservationID, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go` | approvalID, VerifyAndConsumeApproval, ctx, maxPeriodBudget, closure@66, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go` | IsDNSInCooldown, closure@68, operation, ctx, query, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | ListIntents, tenantID, ctx, limit, closure@84 |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go` | ctx, db, db, closure@38, closure@116, ... |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | ProvisioningGovernancePort, ProvisioningReservationPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | ctx, port, RunSweeper |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | RecordIntent |
| `src/infra/clients/resilience/executor.go` | err, isIdempotent, operation, ctx, Execute, ... |
| `src/infra/middleware/api_contract_v2_test.go` | stubAuthz, Check, subject, VerifyImpersonation, VerifyDelegationScope, ... |
| `src/infra/middleware/http_chain.middleware.go` | w, r, rejectChainViolations, limiter, cfg, ... |
| `src/infra/middleware/idempotency.middleware.go` | res, w, r, renderStorePreconditionOutcome |
| `src/infra/middleware/rbac.middleware.go` | impersonateUser, ctx, matchErr, subjectHasImpersonateGrant, ctx, ... |
| `src/infra/observability/instrument/depth.go` | Depth, ok, WithDepth, depthContextKey, d, ... |
| `src/infra/observability/instrument/instrument_test.go` | ctx, called, err, closure@43, TestDepthGating_SkipsBelowMinDepth, ... |
| `src/infra/observability/instrument/snapshot.go` | ctx, attrs, attrs, redacted, point, ... |
| `src/infra/observability/instrument/span.go` | RoleSpanSpec, fn, pc, span, markError, ... |
| `src/infra/observability/metrics.go` | IncImageSecurityQuarantined |
| `src/infra/observability/tracer.go` | ctx, fn, spanName, name, val, ... |
| `src/shared/errors/application.error.go` | errMsg, message, cause, NewInternalError, message, ... |
| `src/shared/kernel/capabilities/authz/authz.go` | ClientType, Classification, ExpiresAt, Authorizer, ID, ... |

## Entry Points

- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleInventoryByDigest`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go::PostgresOrchestratorRepository.UpdateRun`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go::PostgresOrchestratorRepository.SaveRun`

## Connected Communities

- **internal/contracts +44 dirs** (51 cross-edges)
- **infrastructure/adapters +37 dirs** (41 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (29 cross-edges)
- **infrastructure/adapters +13 dirs** (24 cross-edges)
- **rest/v1 +11 dirs · WriteDomainError** (22 cross-edges)
- **infrastructure/adapters +19 dirs** (21 cross-edges)
- **domain/rules +24 dirs** (21 cross-edges)
- **infrastructure/adapters +10 dirs** (19 cross-edges)
- **clients/cloudresource +14 dirs** (18 cross-edges)
- **infrastructure/adapters +28 dirs · make** (17 cross-edges)
- **rest/v1 +11 dirs · HandlerFunc** (17 cross-edges)
- **infra/middleware +41 dirs** (16 cross-edges)
- **rest/v1 +4 dirs** (11 cross-edges)
- **internal/contracts +14 dirs** (9 cross-edges)
- **infrastructure/adapters +21 dirs** (8 cross-edges)
- **infra/observability +12 dirs** (8 cross-edges)
- **infra/observability +19 dirs** (8 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (8 cross-edges)
- **clients/rollouts +6 dirs** (8 cross-edges)
- **app/bridges +6 dirs · RecordIntegrationCall** (8 cross-edges)
- **infrastructure/adapters +6 dirs** (7 cross-edges)
- **. +8 dirs · EncodeToString** (5 cross-edges)
- **clients/resilience +17 dirs** (5 cross-edges)
- **clients/gateway +16 dirs** (5 cross-edges)
- **infrastructure/adapters · applyRolloutMutation** (5 cross-edges)
- **infrastructure/adapters +28 dirs · int** (4 cross-edges)
- **infra/middleware +4 dirs** (4 cross-edges)
- **infrastructure/adapters +12 dirs · github.com/stretchr/testify/req…** (3 cross-edges)
- **internal/service +8 dirs** (3 cross-edges)
- **infra/middleware +6 dirs** (3 cross-edges)
- **cmd/idp +16 dirs** (2 cross-edges)
- **infrastructure/adapters +1 dirs** (2 cross-edges)
- **self-service-provisioning/internal** (2 cross-edges)
- **role-based-access-control/tests +10 dirs** (2 cross-edges)
- **infrastructure/adapters +3 dirs** (2 cross-edges)
- **infra/middleware · AllowPrincipalRequest** (2 cross-edges)
- **infrastructure/adapters +27 dirs** (2 cross-edges)
- **features/platform-regime · TestPlatformRegimeServiceLifecy…** (2 cross-edges)
- **deployment-orchestrator/internal · CanTransition** (1 cross-edges)
- **clients/resilience · runAttemptLoop** (1 cross-edges)
- **prometheus/client_golang +2 dirs** (1 cross-edges)
- **infrastructure/adapters +5 dirs** (1 cross-edges)
- **pkg/api +1 dirs** (1 cross-edges)
- **features/gitops-reconciliation · SyncCommand** (1 cross-edges)
- **rest/v1 +3 dirs · mapIdentityErrStatus** (1 cross-edges)
- **infra/db +6 dirs** (1 cross-edges)
- **deployment-orchestrator/internal · DeploymentRun** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **features/image-security · EvaluateImageSecurityPolicy** (1 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **features/identity-integration · TestIdentityDomainRulesAndPKCE** (1 cross-edges)
- **clients/backup** (1 cross-edges)
- **internal/service · handleFailedSync** (1 cross-edges)
- **. +10 dirs** (1 cross-edges)
- **platform-regime/internal** (1 cross-edges)
- **rest/v1 +3 dirs · handleError** (1 cross-edges)
- **features/image-security · TestValidateImageProvenance_B01…** (1 cross-edges)
- **clients/rollouts +5 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-346")
explore(operation:"context", task:"understand infrastructure/adapters +44 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleInventoryByDigest"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
