---
name: gortex-infrastructure-adapters-41-dirs
description: "Work in the infrastructure/adapters +41 dirs area — 971 symbols across 56 files (65% cohesion)"
---

# infrastructure/adapters +41 dirs

971 symbols | 56 files | 65% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:go.opentelemetry.io/otel/attribute`
- `external-call::dep:go.opentelemetry.io/otel/trace`
- `src/features/automated-rollback/internal/service/automated-rollback.settings.service.go`
- `src/features/autoscaling/internal/api/rest/v1/autoscaling.rest.handler.go`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/autoscaling/internal/service/autoscaling.service.go`
- `src/features/cost-allocation/internal/api/rest/v1/cost-allocation.rest.handler.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go`
- `src/features/deployment-orchestrator/internal/service/deployment-orchestrator.service.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go`
- `src/features/deployment-strategies/tests/port_conformance_test.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go`
- `src/features/environment-management/internal/service/environment-management.registry.service.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/ports/gitops-reconciliation.repository.port.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/image-security/image-security.module.go`
- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/workflows/image-security.workflow.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.postgres.repository.adapter.go`
- `src/features/image-security/internal/service/image-security.service.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.trace.adapter.go`
- `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.memory.repository.adapter.go`
- `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.postgres.repository.adapter.go`
- `src/features/platform-regime/internal/infrastructure/ports/platform-regime.repository.port.go`
- `src/features/platform-regime/internal/service/platform-regime.service.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.streaming-reaper.lifecycle.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/infra/clients/resilience/executor.go`
- `src/infra/middleware/api_contract_v2_test.go`
- `src/infra/middleware/http_chain.middleware.go`
- `src/infra/middleware/rbac.middleware.go`
- `src/infra/observability/instrument/carrier.go`
- `src/infra/observability/instrument/http.go`
- `src/infra/observability/instrument/span.go`
- `src/infra/observability/metrics.go`
- `src/infra/observability/tracer.go`
- `src/shared/errors/application.error.go`
- `src/shared/kernel/capabilities/authz/authz.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Caller, FuncForPC |
| `external-call::dep:go.opentelemetry.io/otel/attribute` | go.opentelemetry.io/otel/attribute |
| `external-call::dep:go.opentelemetry.io/otel/trace` | go.opentelemetry.io/otel/trace |
| `src/features/automated-rollback/internal/service/automated-rollback.settings.service.go` | out, in, err, UpdateSettings, ctx, ... |
| `src/features/autoscaling/internal/api/rest/v1/autoscaling.rest.handler.go` | meta, evaluation, evaluationOutcome, attrs, closure@42, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | Evaluation, Allowed, Violations |
| `src/features/autoscaling/internal/service/autoscaling.service.go` | invariants, EvaluatePlan, plan, closure@40, input, ... |
| `src/features/cost-allocation/internal/api/rest/v1/cost-allocation.rest.handler.go` | ctx, status, data, w, writeSuccess, ... |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | allocation, ctx, violation, annotateAllocation |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | ctx, req, ProvisionAndDeploy, closure@257 |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go` | run, closure@78, setOrchestratorDBAttrs, SaveRun, ctx, ... |
| `src/features/deployment-orchestrator/internal/service/deployment-orchestrator.service.go` | ctx, StartDeployment, rawReq, closure@70 |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | err, GetCanaryHealth, errKind, ctx, dynClient, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go` | closure@92, MeshTrafficAdapter, err, tenantID, workloadID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go` | tenantID, notFound, CreatePlan, closure@80, strategyTypeStr, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | QueryMetricSamples, window, err, tenantID, closure@121, ... |
| `src/features/deployment-strategies/tests/port_conformance_test.go` | err, ctx, name, report, workloadID, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | repositoryTxAttrs |
| `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go` | listPreviewNamespaces, ctx, closure@165 |
| `src/features/environment-management/internal/service/environment-management.registry.service.go` | closure@1623, closure@1643, ev, relayOneOutbox, err, ... |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | ctx, ctx, spanName, r, sc, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | Enqueue, FetchUnpublished, ctx, closure@54, closure@183, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/ports/gitops-reconciliation.repository.port.go` | OutboxPort |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | InspectDrift, executeStatefulRollback, reconciliationID, tenantID, ctx, ... |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | tenantID, providedRoster, TriggerReconciliation, closure@549, ctx |
| `src/features/image-security/image-security.module.go` | entries, staleCount, executeRescanTick, cutoff, kErr, ... |
| `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go` | HandleInventoryByDigest, w, r, verdict, closure@131, ... |
| `src/features/image-security/internal/contracts/image-security.types.go` | HighestPriority, WaiverApplied, ExpiresAt, ExceptionID, Prio0Count, ... |
| `src/features/image-security/internal/domain/workflows/image-security.workflow.go` | now, closure@56, runCVEPolicyStep, closure@139, isProd, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.postgres.repository.adapter.go` | ctx, tenantID, waiver, tenantID, db, ... |
| `src/features/image-security/internal/service/image-security.service.go` | ctx, rescanned, q, reason, recordOpenVulnMetrics, ... |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.trace.adapter.go` | repositoryTxAttrs |
| `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.memory.repository.adapter.go` | GetActive, ctx, closure@77, GetByID, k, ... |
| `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.postgres.repository.adapter.go` | op, tenantID, ensureReady, ctx |
| `src/features/platform-regime/internal/infrastructure/ports/platform-regime.repository.port.go` | PlatformRegimeRepositoryPort |
| `src/features/platform-regime/internal/service/platform-regime.service.go` | violations, tenantID, ctx, closure@83, res, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | v, violationSpanAttrs |
| `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.streaming-reaper.lifecycle.go` | ctx, ctx, Stop, closure@80, run, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | RetentionDecision, DecidedAt, Decision, DecidedBy, TenantID, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | closure@70, closure@52, AcquireSagaLock, ctx, ctx, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go` | reservationID, ctx, mu, MemoryProvisioningReservationAdapter, Release, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go` | finalState, operationID, serviceKey, closure@94, ctx, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go` | SetTenantCeiling, closure@116, reservationID, ctx, db, ... |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | ProvisioningGovernancePort, ProvisioningReservationPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | port |
| `src/infra/clients/resilience/executor.go` | ctx, operation, err, release, delay, ... |
| `src/infra/middleware/api_contract_v2_test.go` | err, subject, VerifyImpersonation, AuthenticateAndAuthorizeHTTP, stubAuthz, ... |
| `src/infra/middleware/http_chain.middleware.go` | w, pattern, validDiagnosticHeaders, isHealthProbePath, cfg, ... |
| `src/infra/middleware/rbac.middleware.go` | verifyOverrides, err, evaluateAuthorization, w, r, ... |
| `src/infra/observability/instrument/carrier.go` | finish, span, origin, fn, extra, ... |
| `src/infra/observability/instrument/http.go` | status, next, markStatus, name, Unwrap, ... |
| `src/infra/observability/instrument/span.go` | line, originErr, err, SpanResult, extra, ... |
| `src/infra/observability/metrics.go` | count, IncImageSecurityQuarantined, prio, RecordImageSecurityOpenVulns |
| `src/infra/observability/tracer.go` | name, describeApplicationError, ctx, WithClientSpan, fn, ... |
| `src/shared/errors/application.error.go` | message, NewAPIVersionMismatchError |
| `src/shared/kernel/capabilities/authz/authz.go` | Issuer, TenantID, GroupMemberships, ClientType, SubjectContext, ... |

## Entry Points

- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleInventoryByDigest`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go::PostgresOrchestratorRepository.UpdateRun`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go::PostgresOrchestratorRepository.SaveRun`

## Connected Communities

- **infrastructure/adapters +59 dirs** (36 cross-edges)
- **infrastructure/adapters +68 dirs** (29 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (25 cross-edges)
- **rest/v1 +8 dirs** (22 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (22 cross-edges)
- **infrastructure/adapters +7 dirs** (19 cross-edges)
- **. +4 dirs** (16 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (15 cross-edges)
- **infra/observability +27 dirs** (12 cross-edges)
- **rest/v1 +5 dirs · writeDomainError** (11 cross-edges)
- **automated-rollback/tests +38 dirs** (10 cross-edges)
- **infrastructure/adapters +23 dirs** (10 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (8 cross-edges)
- **image-security/internal · StoredScanRecord** (8 cross-edges)
- **infrastructure/adapters +3 dirs · mapKubernetesError** (7 cross-edges)
- **role-based-access-control/tests +12 dirs** (7 cross-edges)
- **internal/contracts +23 dirs** (7 cross-edges)
- **infra/middleware +32 dirs** (7 cross-edges)
- **infrastructure/adapters +26 dirs** (6 cross-edges)
- **infrastructure/adapters +1 dirs · ClientSpan** (6 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (6 cross-edges)
- **automated-rollback/tests +8 dirs** (5 cross-edges)
- **environment-management/tests +28 dirs** (4 cross-edges)
- **infrastructure/adapters +39 dirs** (4 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (4 cross-edges)
- **infrastructure/adapters +9 dirs** (4 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (4 cross-edges)
- **infrastructure/adapters +8 dirs** (4 cross-edges)
- **infrastructure/adapters +33 dirs** (4 cross-edges)
- **app/bridges +46 dirs** (4 cross-edges)
- **internal/contracts +15 dirs** (3 cross-edges)
- **clients/resilience · runAttemptLoop** (3 cross-edges)
- **. +7 dirs** (3 cross-edges)
- **rest/v1 +14 dirs** (2 cross-edges)
- **infra/middleware · AllowPrincipalRequest** (2 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (2 cross-edges)
- **features/platform-regime · TestPlatformRegimeServiceLifecy…** (2 cross-edges)
- **internal/contracts +19 dirs** (2 cross-edges)
- **google +9 dirs** (2 cross-edges)
- **features/image-security · TestImageSecurityStateMachine_T…** (2 cross-edges)
- **rest/v1 +3 dirs · mapIdentityErrStatus** (1 cross-edges)
- **rest/v1 +2 dirs · failHandler** (1 cross-edges)
- **rest/v1 +4 dirs · writeMappedErr** (1 cross-edges)
- **cmd/idp +5 dirs** (1 cross-edges)
- **features/identity-integration** (1 cross-edges)
- **infra/observability +2 dirs** (1 cross-edges)
- **clients/rollouts +5 dirs** (1 cross-edges)
- **features/deployment-strategies · abortRollout** (1 cross-edges)
- **deployment-orchestrator/internal · DeploymentRun** (1 cross-edges)
- **rest/v1 +4 dirs · writeRegistryErr** (1 cross-edges)
- **features/image-security · EvaluateImageSecurityPolicy** (1 cross-edges)
- **platform-regime/internal · PlatformRegimePolicyRecord** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **observability/instrument** (1 cross-edges)
- **features/automated-rollback · RollbackPolicyConfig** (1 cross-edges)
- **infrastructure/adapters +5 dirs · IdentityService** (1 cross-edges)
- **automated-rollback/internal** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-432")
explore(operation:"context", task:"understand infrastructure/adapters +41 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleInventoryByDigest"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
