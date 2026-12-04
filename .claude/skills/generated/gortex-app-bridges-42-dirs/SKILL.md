---
name: gortex-app-bridges-42-dirs
description: "Work in the app/bridges +42 dirs area — 1238 symbols across 80 files (67% cohesion)"
---

# app/bridges +42 dirs

1238 symbols | 80 files | 67% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:go.opentelemetry.io/otel/attribute`
- `external-call::dep:go.opentelemetry.io/otel/trace`
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/cost__catalog.bridge.go`
- `src/app/bridges/deployment__dr.bridge.go`
- `src/app/bridges/gitops__rbac.bridge.go`
- `src/app/bridges/identity__rbac.bridge.go`
- `src/app/bridges/orchestrator__identity.bridge.go`
- `src/app/bridges/orchestrator__imagesecurity.bridge.go`
- `src/app/bridges/orchestrator__policy.bridge.go`
- `src/app/bridges/workload__identity.bridge.go`
- `src/app/bridges/workload__imagesecurity.bridge.go`
- `src/app/bridges/workload__policy.bridge.go`
- `src/app/bridges/workload__rbac.bridge.go`
- `src/app/bridges/workload__regime.bridge.go`
- `src/features/autoscaling/internal/api/rest/v1/autoscaling.rest.handler.go`
- `src/features/autoscaling/internal/service/autoscaling.service.go`
- `src/features/cost-allocation/index.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/deployment-orchestrator/index.go`
- `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go`
- `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fail_closed.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go`
- `src/features/deployment-strategies/tests/port_conformance_test.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/identity-integration/internal/contracts/identity-integration.types.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/image-security/image-security.module.go`
- `src/features/image-security/index.go`
- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/workflows/image-security.workflow.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.postgres.repository.adapter.go`
- `src/features/image-security/internal/service/image-security.service.go`
- `src/features/kubernetes-workload-provisioning/index.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.postgres.repository.adapter.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go`
- `src/infra/clients/resilience/circuit_breaker.go`
- `src/infra/clients/resilience/deadline.go`
- `src/infra/clients/resilience/executor.go`
- `src/infra/clients/resilience/resilience_test.go`
- `src/infra/observability/instrument/errors.go`
- `src/infra/observability/instrument/span.go`
- `src/infra/observability/metrics.go`
- `src/infra/observability/tracer.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | error, any, ReadAll, FormatInt, Caller, ... |
| `external-call::dep:go.opentelemetry.io/otel/attribute` | go.opentelemetry.io/otel/attribute |
| `external-call::dep:go.opentelemetry.io/otel/trace` | go.opentelemetry.io/otel/trace |
| `src/app/bridges/bridges_test.go` | AssessWorkloadImage, idTestPolGate, CheckWorkloadPolicy |
| `src/app/bridges/cost__catalog.bridge.go` | serviceID, start, ValidateServiceOwner, closure@53, err, ... |
| `src/app/bridges/deployment__dr.bridge.go` | ctx, fenced, err, start, workloadID, ... |
| `src/app/bridges/gitops__rbac.bridge.go` | out, req, start, EvaluateTaskLease, closure@53, ... |
| `src/app/bridges/identity__rbac.bridge.go` | subjectID, err, closure@49, start, RevokeSessionAndPAMGrants, ... |
| `src/app/bridges/orchestrator__identity.bridge.go` | closure@50, err, req, start, ctx, ... |
| `src/app/bridges/orchestrator__imagesecurity.bridge.go` | ctx, err, out, start, AssessWorkloadImage, ... |
| `src/app/bridges/orchestrator__policy.bridge.go` | req, err, ctx, out, start, ... |
| `src/app/bridges/workload__identity.bridge.go` | detail, bound, err, start, tenantID, ... |
| `src/app/bridges/workload__imagesecurity.bridge.go` | ctx, AssessWorkloadImage, err, out, req, ... |
| `src/app/bridges/workload__policy.bridge.go` | namespace, GetActiveExceptionForWorkload, closure@54, mapped, tenantID, ... |
| `src/app/bridges/workload__rbac.bridge.go` | EvaluateAsyncJobDrift, start, closure@53, err, req, ... |
| `src/app/bridges/workload__regime.bridge.go` | out, err, EvaluateWorkloadRegime, start, ctx, ... |
| `src/features/autoscaling/internal/api/rest/v1/autoscaling.rest.handler.go` | r, evaluationOutcome, status, meta, closure@44, ... |
| `src/features/autoscaling/internal/service/autoscaling.service.go` | plan, evaluation, input, mapPlanToAttributes, closure@40, ... |
| `src/features/cost-allocation/index.go` | Status, Name, CatalogServiceLabel, ID, Owner |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | allocation, annotateAllocation, ctx, violation |
| `src/features/deployment-orchestrator/index.go` | Allowed, DenyReason, BlockReason, Allowed, IdentityGateResult, ... |
| `src/features/deployment-orchestrator/internal/contracts/deployment-orchestrator.types.go` | RunStatus |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | ProvisionAndDeploy, ctx, req, closure@231 |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go` | ctx, ctx, ctx, fn, closure@52, ... |
| `src/features/deployment-orchestrator/tests/deployment_orchestrator_test.go` | CheckWorkloadPolicy, stubPolicyGate, allowed, reason |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | RolloutStatus, StrategyType |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | tenantID, startTime, PromoteStableRevision, err, errKind, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fail_closed.adapter.go` | GetCanaryHealth, PromoteStableRevision, ScaleCanaryReplicas |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | err, SetForcedError |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | err, SetForcedError |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | SetForcedError, err |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | SetForcedError, err |
| `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go` | ctx, workloadID, errKind, disabled, workloadID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go` | err, ctx, tenantID, GetPlan, CreatePlan, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | ctx, metricQuery, errKind, samples, startTime, ... |
| `src/features/deployment-strategies/tests/port_conformance_test.go` | port, err, workloadID, err, ctx, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | UpdatePlan, ctx, res, affected, plan, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | doJSON, readErr, err, payload, call, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go` | err, err, fn, tx, tenantID, ... |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | GitOpsWebhookResult, TriggeredSyncs, Accepted, RefreshedApps, Message |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | ctx, MemoryOutboxAdapter, Published, ctx, FetchUnpublished, ... |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | closure@189, reconciliationID, payload, tenantID, closure@572, ... |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | w, meta, r, setResponseHeaders, etagVersion |
| `src/features/identity-integration/internal/contracts/identity-integration.types.go` | LastCount, ReconciliationRoster, ActiveUsers |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | targetURL, ctx, out, integrationID, closure@105, ... |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | tenantID, closure@476, providedRoster, TriggerReconciliation, ctx |
| `src/features/image-security/image-security.module.go` | req, ctx, verdict, err, AssessWorkloadImage |
| `src/features/image-security/index.go` | Namespace, ScanStatus, Exposure, TenantID, Admitted, ... |
| `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go` | HandleCreateWaiver, status, r, status, closure@269, ... |
| `src/features/image-security/internal/contracts/image-security.types.go` | RuntimeDigestInventoryEntry, Reason, VEXID, ClusterID, Justification, ... |
| `src/features/image-security/internal/domain/workflows/image-security.workflow.go` | runSBOMGuardStep, now, runSecretsCheckStep, ctx, cmd, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | closure@129, allow, ctx, gcpOccurrenceList, queryOccurrences, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go` | path, path, ctx, integrationID, doJSON, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go` | out, tenantID, c, err, err, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.postgres.repository.adapter.go` | closure@334, mapPGError, tenantID, FindWorkloadsByDigest, generatePublicID, ... |
| `src/features/image-security/internal/service/image-security.service.go` | maxExceptionTTL, CreateWaiver, stmt, ListActiveVEXByDigest, cmd, ... |
| `src/features/kubernetes-workload-provisioning/index.go` | Allowed, RegimeEvaluationResult, Violations |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | filter, ListWorkloads, closure@504, ctx |
| `src/features/platform-regime/internal/infrastructure/adapters/platform-regime.postgres.repository.adapter.go` | Save, ctx, record, closure@31 |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | ctx, err, span, SaveViolation, err, ... |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | ctx, ListActivePolicies, closure@92, id, GetPolicy, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | TenantID, ResourceID, ID, DecidedBy, DecidedAt, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | ReleaseSagaLock, ctx, ctx, closure@61, intentID, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go` | Release, MemoryProvisioningReservationAdapter, ctx, ceilings, ceiling, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go` | approval, VerifyAndConsumeApproval, closure@40, ctx, expectedPlan, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go` | closure@94, ctx, closure@80, tenantID, dnsName, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | intent, closure@34, ListIntents, RecordIntent, ctx, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go` | closure@133, SetTenantCeiling, Commit, ctx, PostgresProvisioningReservationAdapter, ... |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | ProvisioningGovernancePort, ProvisioningReservationPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | port |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | RecordIntent |
| `src/infra/clients/resilience/circuit_breaker.go` | evaluateStateChange, Allow |
| `src/infra/clients/resilience/deadline.go` | ok, ctx, deadline, ValidateDeadlineBudget, connectTimeout, ... |
| `src/infra/clients/resilience/executor.go` | ctx, release, maxAttempts, attempt, err, ... |
| `src/infra/clients/resilience/resilience_test.go` | cfg, ctx, cancel, validCancel, t, ... |
| `src/infra/observability/instrument/errors.go` | Error |
| `src/infra/observability/instrument/span.go` | ClientSpan, originErr, minDepth, extra, attrs, ... |
| `src/infra/observability/metrics.go` | errKind, IncImageSecurityQuarantined, RecordImageSecurityOpenVulns, outcome, GetSSPMetrics, ... |
| `src/infra/observability/tracer.go` | describeApplicationError, attrs, attrs, err, fn, ... |
| `src/shared/errors/application.error.go` | appErr, NewDownstreamUnavailableError, err, IsNotFoundError, ApplicationError, ... |

## Entry Points

- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleInventory`
- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleVEX`
- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleInventoryByDigest`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/postgres.repository.adapter.go::PostgresOrchestratorRepository.UpdateRun`
- `src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleCreateWaiver`

## Connected Communities

- **clients/certificates +40 dirs** (63 cross-edges)
- **role-based-access-control/tests +48 dirs** (59 cross-edges)
- **infrastructure/adapters +41 dirs** (42 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (41 cross-edges)
- **infrastructure/adapters +16 dirs** (38 cross-edges)
- **app/bridges +30 dirs** (26 cross-edges)
- **domain/rules +26 dirs** (22 cross-edges)
- **rest/v1 +4 dirs · writeEnvelopeError** (20 cross-edges)
- **. +12 dirs** (20 cross-edges)
- **clients/cloudresource +24 dirs** (20 cross-edges)
- **infrastructure/adapters +15 dirs** (17 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (11 cross-edges)
- **clients/kms +16 dirs** (11 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (11 cross-edges)
- **infrastructure/adapters +9 dirs** (10 cross-edges)
- **clients/resilience +12 dirs** (10 cross-edges)
- **pkg/api +2 dirs · mapKubernetesError** (9 cross-edges)
- **infrastructure/adapters +25 dirs** (8 cross-edges)
- **infrastructure/adapters +7 dirs** (5 cross-edges)
- **infrastructure/adapters +24 dirs** (5 cross-edges)
- **clients/gateway +13 dirs** (5 cross-edges)
- **. +5 dirs · Read** (5 cross-edges)
- **features/image-security · TestImageSecurityStateMachine_T…** (3 cross-edges)
- **observability/instrument · TestDepthGating_SkipsBelowMinDe…** (3 cross-edges)
- **infrastructure/adapters +13 dirs** (3 cross-edges)
- **infrastructure/adapters +3 dirs** (2 cross-edges)
- **clients/rollouts +7 dirs** (2 cross-edges)
- **domain/rules +5 dirs** (2 cross-edges)
- **prometheus/client_golang +2 dirs** (2 cross-edges)
- **features/deployment-strategies +17 dirs** (2 cross-edges)
- **internal/contracts +9 dirs** (2 cross-edges)
- **. +4 dirs** (2 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **rest/v1 +18 dirs** (1 cross-edges)
- **. +5 dirs · VerifyWebhookHMAC** (1 cross-edges)
- **environment-management/tests +10 dirs** (1 cross-edges)
- **clients/resilience +2 dirs** (1 cross-edges)
- **features/image-security · TestValidatePodSlotsAdmission_D…** (1 cross-edges)
- **. +2 dirs · repoRelative** (1 cross-edges)
- **app/bridges +18 dirs** (1 cross-edges)
- **. +1 dirs · extractPrometheusSamples** (1 cross-edges)
- **clients/argocd +1 dirs** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **features/image-security · TestValidateImageProvenance_B01…** (1 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (1 cross-edges)
- **clients/resilience** (1 cross-edges)
- **features/environment-management · call** (1 cross-edges)
- **. +2 dirs · TestPrometheusAdapter_FailureIn…** (1 cross-edges)
- **features/identity-integration · TestIdentityDomainRulesAndPKCE** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-463")
explore(operation:"context", task:"understand app/bridges +42 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/image-security/internal/api/rest/v1/image-security.rest.handler.go::ImageSecurityHandler.HandleInventory"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
