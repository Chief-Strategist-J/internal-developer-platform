---
name: gortex-infrastructure-adapters-68-dirs
description: "Work in the infrastructure/adapters +68 dirs area — 1636 symbols across 108 files (51% cohesion)"
---

# infrastructure/adapters +68 dirs

1636 symbols | 108 files | 51% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/workload__imagesecurity.bridge.go`
- `src/app/bridges/workload__policy.bridge.go`
- `src/cmd/idp/installer.go`
- `src/cmd/idp/main.go`
- `src/cmd/idp/tunnel_adapter.go`
- `src/features/automated-rollback/automated-rollback.module.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.outcome.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.schema.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.types.go`
- `src/features/automated-rollback/internal/domain/machines/automated-rollback.machine.go`
- `src/features/automated-rollback/internal/domain/rules/automated-rollback.rules.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/controlplane.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/fake_controlplane.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/forensic_fail_closed.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/memory_settings_outbox.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/notify_pagerduty.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/postgres_outbox.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/postgres_repository.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/postgres_settings.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/ports/automated-rollback.settings.ports.go`
- `src/features/automated-rollback/internal/infrastructure/queries/automated-rollback.queries.go`
- `src/features/automated-rollback/internal/service/automated-rollback.service.go`
- `src/features/automated-rollback/internal/service/automated-rollback.settings.service.go`
- `src/features/automated-rollback/tests/automated_rollback_gaps_test.go`
- `src/features/cost-allocation/cost-allocation.module.go`
- `src/features/cost-allocation/internal/api/rest/v1/cost-allocation.rest.handler.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go`
- `src/features/cost-allocation/internal/infrastructure/adapters/cost-allocation.memory.repository.adapter.go`
- `src/features/cost-allocation/tests/cost-allocation_postgres_test.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/environment-management/internal/api/rest/v1/environment-management.rest.handler.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go`
- `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go`
- `src/features/environment-management/internal/infrastructure/ports/environment-management.ports.go`
- `src/features/environment-management/internal/service/environment-management.registry.service.go`
- `src/features/environment-management/tests/environment_management_test_doubles_test.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.types.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.state.rules.go`
- `src/features/infrastructure-as-code/internal/domain/workflows/infrastructure-as-code.pipeline.workflow.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.engine.adapter.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.scm.adapter.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.state.adapter.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.drift.service.go`
- `src/features/infrastructure-as-code/tests/infrastructure_as_code_test_doubles_test.go`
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
- `src/features/policy-as-code/internal/domain/rules/policy.rules.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/policy-as-code/policy-as-code.module.go`
- `src/features/role-based-access-control/internal/domain/machines/role-based-access-control.machine.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/queries/role-based-access-control.queries.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/role-based-access-control.module.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/service-catalog/index.go`
- `src/features/service-catalog/internal/service/service-catalog.service.go`
- `src/features/service-catalog/service-catalog.module.go`
- `src/features/service-templates/internal/domain/rules/publish-gate.rules.go`
- `src/features/service-templates/internal/domain/rules/upgrade-merge.rules.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.postgres.repository.adapter.go`
- `src/features/service-templates/internal/service/service-templates.service.go`
- `src/features/service-templates/tests/service_templates_constraints_test.go`
- `src/features/service-templates/tests/service_templates_telemetry_test.go`
- `src/features/service-templates/tests/service_templates_test_helpers_test.go`
- `src/infra/clients/admission/cel_evaluator.go`
- `src/infra/clients/gitops/committer.go`
- `src/infra/middleware/api_contract.go`
- `src/infra/middleware/pagination.go`
- `src/infra/observability/instrument/instrument_test.go`
- `src/infra/observability/instrument/snapshot.go`
- `src/infra/observability/instrument/span.go`
- `src/infra/observability/rollback_metrics.go`
- `src/shared/errors/application.error.go`
- `src/shared/kernel/kernel.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | MarshalIndent, string, ReplaceAll, ValueOf, Base, ... |
| `src/app/bridges/bridges_test.go` | namespace, GetServiceOwner, sessionID, ForceRevokeIdentitySession, subjectID, ... |
| `src/app/bridges/workload__imagesecurity.bridge.go` | repo, tenantID, err, res, digest, ... |
| `src/app/bridges/workload__policy.bridge.go` | GetActiveExceptionForWorkload, spec, closure@55, namespace, ctx, ... |
| `src/cmd/idp/installer.go` | file, migrations, closure@99, query, kindClusterExists, ... |
| `src/cmd/idp/main.go` | token, AccessToken, fs, Replicas, splitDeployTarget, ... |
| `src/cmd/idp/tunnel_adapter.go` | Summary |
| `src/features/automated-rollback/automated-rollback.module.go` | dec, ctx, CheckReleaseAllowed, serviceName, tenantID, ... |
| `src/features/automated-rollback/internal/contracts/automated-rollback.outcome.go` | MarkFalsePositiveInput, EventType, JudgedBy, ID, AggregateID, ... |
| `src/features/automated-rollback/internal/contracts/automated-rollback.schema.go` | raw, ValidatePublicID, id |
| `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go` | UpdatedBy, readSettingValue, Version, TenantSettings, ptr, ... |
| `src/features/automated-rollback/internal/contracts/automated-rollback.types.go` | RolledBackSHAs, GitSyncedAt, RevertPRURL, Reason, CorrelationID, ... |
| `src/features/automated-rollback/internal/domain/machines/automated-rollback.machine.go` | Transition, candidate, to, from, from, ... |
| `src/features/automated-rollback/internal/domain/rules/automated-rollback.rules.go` | next, newFreezeRecord, cur, ApplyRollbackToFreeze, existing, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/controlplane.adapter.go` | ctx, IsolateQuarantinedPod, ctx, IsolateQuarantinedPod, closure@206, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/fake_controlplane.adapter.go` | OpenSignedRevertPR, ctx, IsolateQuarantinedPod, serviceName, tenantID, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/forensic_fail_closed.adapter.go` | PutObject, key, ctx, closure@122 |
| `src/features/automated-rollback/internal/infrastructure/adapters/memory_repository.adapter.go` | eventType, cp, eventKey, ok, publicID, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/memory_settings_outbox.adapter.go` | ok, GetSettings, published, SaveSettings, cp, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/notify_pagerduty.adapter.go` | links, routingKey, l, n, pagerDutyBody, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/postgres_outbox.adapter.go` | RecordOutboxFailure, tx, list, out, list, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/postgres_repository.adapter.go` | err, err, ctx, eventType, SaveRollbackAndFreeze, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/postgres_settings.adapter.go` | next, err, SaveSettings, ctx, next, ... |
| `src/features/automated-rollback/internal/infrastructure/ports/automated-rollback.settings.ports.go` | SettingsRepositoryPort, OutboxPort |
| `src/features/automated-rollback/internal/infrastructure/queries/automated-rollback.queries.go` | q, tenantID, serviceName, tenantID, dependency, ... |
| `src/features/automated-rollback/internal/service/automated-rollback.service.go` | fastTrack, ctx, clean, op, prURL, ... |
| `src/features/automated-rollback/internal/service/automated-rollback.settings.service.go` | roles, required, GetEffectiveSettings, out, closure@57, ... |
| `src/features/automated-rollback/tests/automated_rollback_gaps_test.go` | UpdateRollbackStatus, ctx, ev, eventType |
| `src/features/cost-allocation/cost-allocation.module.go` | tenantID, ctx, ResolveTenantBillingAccount |
| `src/features/cost-allocation/internal/api/rest/v1/cost-allocation.rest.handler.go` | mapPathToRunAction, path, tail, index |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go` | containsValue, value, wanted, values, mapToLineKey, ... |
| `src/features/cost-allocation/internal/infrastructure/adapters/cost-allocation.memory.repository.adapter.go` | billingAccountID, UpsertTenantBillingAccount, ok, tenantID, acct, ... |
| `src/features/cost-allocation/tests/cost-allocation_postgres_test.go` | randomSuffix |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | key, tenantID, fenced, workloadID, SetWorkloadFenced |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | exec, workloadID, copied, tenantID, GetActiveExecutionForWorkload |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | metricQuery, now, u, q, window, ... |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | ctx, planID, GetPlan, ctx, executionID, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | InitiateFailbackSwitchover, SyncSecretsToDR, primaryRegion, ScaleWorkloads, key, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | ctx, LockRoutingPolicy, topology, ctx, ctx, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | plan, err, SavePlan, ctx |
| `src/features/environment-management/internal/api/rest/v1/environment-management.rest.handler.go` | code, problemDetail, err, code, safeDetail, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | tfCfg, suffix, ResourceChanges, rawJSON, api, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go` | stepID, targetID, dirFlag, resolveCloudBuildStepForID |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go` | projectID, req, region, envUID, Cluster, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | closure@476, err, id, id, ctx, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go` | upsertProjectAndTransition, rec, ctx, prefix, err, ... |
| `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go` | op, runSubStep, ctx, fn |
| `src/features/environment-management/internal/infrastructure/ports/environment-management.ports.go` | GCPProjectProvisionerPort |
| `src/features/environment-management/internal/service/environment-management.registry.service.go` | tfCfg, ctx, err, envUID, renderPRMainHCL |
| `src/features/environment-management/tests/environment_management_test_doubles_test.go` | ok, projectID, key, perimeterID, stackName, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go` | record, ctx, Update, ctx, record, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | appName, appNameFromURL, DiffManifests, GetDetailedDrift, appName, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | ctx, appName, branch, RefreshAppsForRepo, ctx, ... |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | verifier, sum, ComputePKCES256Challenge |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | ok, tenantID, envUID, key, mappings, ... |
| `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go` | IdentityRepositoryPort |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | ctx, tenantID, ResolveWorkloadIdentity, appName, envUID |
| `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go` | extractDigestFromImageRef, idx, ref |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | reason, ctx, GetActiveWaiver, cveID, UpsertRuntimeInventory, ... |
| `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.types.go` | Address, DriftChange, WriterKind, WriterPrincipal, Security, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.state.rules.go` | due, due, ClassifyDrift, kind, now, ... |
| `src/features/infrastructure-as-code/internal/domain/workflows/infrastructure-as-code.pipeline.workflow.go` | status, DriftKey, tenant, Resumable, stack, ... |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.engine.adapter.go` | planAction, op |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.scm.adapter.go` | ok, key, ref, run, ref, ... |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.fake.state.adapter.go` | stackKey, Inspect |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.drift.service.go` | address, driftID, tenant, stack |
| `src/features/infrastructure-as-code/tests/infrastructure_as_code_test_doubles_test.go` | size, dbInput |
| `src/features/kubernetes-workload-provisioning/index.go` | ActivePolicyException, PublicID, ApproverID |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | workloadName, namespace, fallback, repo, project, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | namespace, workloadName, buildNamespaceYAML, quota, namespace, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.kms.adapter.go` | keyURI, plaintext, additionalData, ctx, EncryptSecret, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | record, primaryKey, exists, lookupKey, GetByIdempotencyKey, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go` | externalID, publicID, tier, source, resolveExternalID, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | deriveFallback, primary, fallbackID, explicitID, clean, ... |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | ctx, workloadName, err, exc, tenantID, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | tenantID, GetActiveExceptionForWorkload, workloadName, namespace, ctx |
| `src/features/policy-as-code/index.go` | ApproverID, ActiveWorkloadException, PublicID |
| `src/features/policy-as-code/internal/domain/rules/policy.rules.go` | ch |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | execInsertPolicy, err, ctx, policy, v, ... |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | namespace, err, tenantID, workloadName, ctx, ... |
| `src/features/policy-as-code/policy-as-code.module.go` | tenantID, err, ctx, GetActiveExceptionForWorkload, exc, ... |
| `src/features/role-based-access-control/internal/domain/machines/role-based-access-control.machine.go` | TransitionGrantStatus, GrantTransitionEvent, current, event |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | tenantID, tenantID, binding, subjectID, role, ... |
| `src/features/role-based-access-control/internal/infrastructure/queries/role-based-access-control.queries.go` | BuildExistsCommand, value, jti, key, key, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | grantID, subjectID, loadGrant, buildPermitCacheKey, err, ... |
| `src/features/role-based-access-control/role-based-access-control.module.go` | ctx, subjectID, reason, tenantID, ForceRevokeIdentitySession, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go` | msg, WriteErrorEnvelope, appErr, status, w, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | userID, owner, requestID, costCenter, z, ... |
| `src/features/service-catalog/index.go` | Owner, CatalogServiceSummary, ID, Name, Status |
| `src/features/service-catalog/internal/service/service-catalog.service.go` | GetService, ctx, tenantID, id, closure@60 |
| `src/features/service-catalog/service-catalog.module.go` | serviceID, tenantID, desc, GetServiceOwner, ctx, ... |
| `src/features/service-templates/internal/domain/rules/publish-gate.rules.go` | b, a, pathsOverlap |
| `src/features/service-templates/internal/domain/rules/upgrade-merge.rules.go` | targetSemVer, BuildUpgradeBranchName, cleanVer, cleanID, templateID |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.postgres.repository.adapter.go` | tx, ctx, err, tx, pr, ... |
| `src/features/service-templates/internal/service/service-templates.service.go` | manifest, out, files, appendLineageFile, err, ... |
| `src/features/service-templates/tests/service_templates_constraints_test.go` | cleanupAdapterTestTenants, tenantA, db, tenantB |
| `src/features/service-templates/tests/service_templates_telemetry_test.go` | gotErrType, kv, sp, key, assertOriginFlagAttr, ... |
| `src/features/service-templates/tests/service_templates_test_helpers_test.go` | status, tenantID, UpsertTenantRef |
| `src/infra/clients/admission/cel_evaluator.go` | workloadActivation, ResolveName, input, name |
| `src/infra/clients/gitops/committer.go` | sigHasher, signCommit, commitSHA, signKeyID |
| `src/infra/middleware/api_contract.go` | data, nonNullData, emptyObject, rv |
| `src/infra/middleware/pagination.go` | tenant, sortKey, filterHash, mac, EncodeCursor, ... |
| `src/infra/observability/instrument/instrument_test.go` | spans, attrs, a, t, sr, ... |
| `src/infra/observability/instrument/snapshot.go` | Value, class, attrs, raw, mac, ... |
| `src/infra/observability/instrument/span.go` | abs, Feature, spec, Role, RoleSpanSpec, ... |
| `src/infra/observability/rollback_metrics.go` | ObserveRollbackDetectToStable, mode, RecordRollbackOutcome, ObserveRollbackGitSync, d, ... |
| `src/shared/errors/application.error.go` | Code, status, Instance, normalizeCatalogCode, code, ... |
| `src/shared/kernel/kernel.go` | Error |

## Connected Communities

- **infrastructure/adapters +41 dirs** (49 cross-edges)
- **infrastructure/adapters +23 dirs** (26 cross-edges)
- **automated-rollback/tests +38 dirs** (26 cross-edges)
- **infrastructure/adapters +59 dirs** (24 cross-edges)
- **infrastructure/adapters +26 dirs** (22 cross-edges)
- **infrastructure/adapters +39 dirs** (16 cross-edges)
- **infra/middleware +32 dirs** (15 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (15 cross-edges)
- **internal/contracts +15 dirs** (14 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (13 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (11 cross-edges)
- **infra/observability +27 dirs** (9 cross-edges)
- **infrastructure/adapters +7 dirs** (8 cross-edges)
- **rest/v1 +14 dirs** (7 cross-edges)
- **infrastructure/adapters +9 dirs** (7 cross-edges)
- **internal/contracts +23 dirs** (7 cross-edges)
- **infrastructure/adapters +1 dirs · ClientSpan** (7 cross-edges)
- **google +9 dirs** (6 cross-edges)
- **. +7 dirs** (5 cross-edges)
- **rest/v1 +4 dirs · writeRegistryErr** (5 cross-edges)
- **cmd/idp +14 dirs** (5 cross-edges)
- **automated-rollback/tests +8 dirs** (4 cross-edges)
- **infrastructure/adapters +33 dirs** (4 cross-edges)
- **role-based-access-control/tests +12 dirs** (4 cross-edges)
- **features/automated-rollback · RollbackPolicyConfig** (4 cross-edges)
- **internal/service +11 dirs** (3 cross-edges)
- **cmd/idp +4 dirs** (3 cross-edges)
- **infrastructure/adapters · ListProjects** (3 cross-edges)
- **internal/infrastructure · withFeatureTx** (3 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (3 cross-edges)
- **environment-management/tests +28 dirs** (3 cross-edges)
- **. +4 dirs** (3 cross-edges)
- **rest/v1 +4 dirs · writeMappedErr** (2 cross-edges)
- **observability/instrument** (2 cross-edges)
- **. +6 dirs · VerifyWebhookHMAC** (2 cross-edges)
- **features/cost-allocation · compliantInput** (2 cross-edges)
- **infrastructure/adapters +16 dirs · NewHTTPClient** (2 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (2 cross-edges)
- **infra/db +7 dirs** (2 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (2 cross-edges)
- **infrastructure/adapters +1 dirs · BeginFeatureTx** (2 cross-edges)
- **environment-management/internal · scanEnvClass** (1 cross-edges)
- **clients/resilience · runAttemptLoop** (1 cross-edges)
- **infrastructure/adapters +3 dirs · unavailable** (1 cross-edges)
- **infrastructure/adapters +1 dirs · hmacSHA256** (1 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (1 cross-edges)
- **features/automated-rollback · EvaluateFreezeGate** (1 cross-edges)
- **. +3 dirs · resolveConfig** (1 cross-edges)
- **cmd/idp +5 dirs** (1 cross-edges)
- **features/automated-rollback · BuildExecutionSteps** (1 cross-edges)
- **infrastructure/adapters +6 dirs** (1 cross-edges)
- **. +3 dirs · TestAdapter_ThreeWayMergeCleanA…** (1 cross-edges)
- **features/automated-rollback · TestEvaluateGitSyncBoundary** (1 cross-edges)
- **environment-management/internal · AccessRequest** (1 cross-edges)
- **rest/v1 +8 dirs** (1 cross-edges)
- **features/environment-management · Promotion** (1 cross-edges)
- **features/deployment-strategies · abortRollout** (1 cross-edges)
- **environment-management/internal · TerraformRenderedConfig** (1 cross-edges)
- **infra · DefaultAPIConfig** (1 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (1 cross-edges)
- **app/bridges +1 dirs · AssessWorkloadImage** (1 cross-edges)
- **features/gitops-reconciliation · EvaluateDriftSeverity** (1 cross-edges)
- **app/bridges +46 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-369")
explore(operation:"context", task:"understand infrastructure/adapters +68 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
