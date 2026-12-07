---
name: gortex-internal-contracts-44-dirs
description: "Work in the internal/contracts +44 dirs area — 621 symbols across 57 files (68% cohesion)"
---

# internal/contracts +44 dirs

621 symbols | 57 files | 68% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/autoscaling/internal/contracts/autoscaling.schema.go`
- `src/features/deployment-orchestrator/internal/domain/rules/deployment-orchestrator.rules.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.schema.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/domain/rules/disaster-recovery.rules.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/disaster-recovery/tests/disaster_recovery_test.go`
- `src/features/environment-management/internal/contracts/environment-management.schema.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.schema.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/image-security/internal/contracts/image-security.schema.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_schema_test.go`
- `src/features/platform-regime/internal/contracts/platform-regime.schema.go`
- `src/features/platform-regime/internal/contracts/platform-regime.types.go`
- `src/features/policy-as-code/internal/contracts/policy.contracts.go`
- `src/features/policy-as-code/internal/domain/rules/policy.rules.go`
- `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/policy-as-code/tests/policy_rules_machine_test.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/features/service-catalog/internal/contracts/service-catalog.schema.go`
- `src/features/service-catalog/internal/contracts/service-catalog.types.go`
- `src/infra/clients/backup/types.go`
- `src/infra/clients/certificates/generator.go`
- `src/infra/clients/cloudresource/manifest_generator.go`
- `src/infra/clients/gateway/route_generator.go`
- `src/infra/clients/gateway/types.go`
- `src/infra/clients/gitops/committer.go`
- `src/infra/clients/kms/envelope_engine.go`
- `src/infra/config/config.go`
- `src/infra/middleware/http_chain.middleware.go`
- `src/infra/middleware/pagination.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | PathEscape, TrimSpace, ToLower, HasPrefix |
| `src/features/autoscaling/internal/contracts/autoscaling.schema.go` | evaluateIdentity, workload, plan, input |
| `src/features/deployment-orchestrator/internal/domain/rules/deployment-orchestrator.rules.go` | req, NormalizeAndValidate, req, req, normalizeDeployFields |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go` | ValidateStartRolloutInput |
| `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go` | httpRoutes, ok, err, found, extractCanaryWeight, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.schema.go` | ValidateCreateDRPlanCommand, ValidateInitiateFailoverCommand, cmd, validateFloorsForTier, ValidateDeclareIncidentCommand, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | DatasetID, DurationMins, FenceDatasetCommand, DeclareIncidentCommand, Approver, ... |
| `src/features/disaster-recovery/internal/domain/rules/disaster-recovery.rules.go` | secondApprover, ValidateTwoPersonDeclaration, initiator, approver, declarer, ... |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | ctx, epoch, cmd, closure@400, FenceDataset, ... |
| `src/features/disaster-recovery/tests/disaster_recovery_test.go` | err, err, cmdViolateRTO, err, t, ... |
| `src/features/environment-management/internal/contracts/environment-management.schema.go` | c, req, ValidateUpsertEnvType, req, req, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | hasPrimitiveRole, r, lower, roles |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.schema.go` | ValidateWebhookPayload, p |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | Branch, EventType, RepositoryURL, GitOpsWebhookPayload, CommitSHA, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | cfg, ValidateSecretMechanismConfig |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go` | cfg, cfg, resolveExternalSecretRef, ref, resolveCSISecretRef, ... |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | r, firstNonEmpty, q, fallback, TenantID, ... |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | ValidateLogoutSignalClaims, m, repoID, issuer, sig, ... |
| `src/features/image-security/internal/contracts/image-security.schema.go` | ValidateImageScanCommand, cmd |
| `src/features/image-security/internal/contracts/image-security.types.go` | WorkloadExposure |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | unknownSLA, now, ClassifyVulnerabilityPriority, exposure, v, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | SetBearerToken, token |
| `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go` | SetBearerToken, token |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go` | cmd, tier, err, validateWorkloadOptions, normalizedTier, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | MultiClusterDRConfig, Namespace, ComputeWorkloadSpecHash, EncryptionKeyKMS, IncludeVolumeData, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | ValidateDecommissionDecision, tier, resources, subjectID, normalizedTier, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | validateProvisionInputs, err, cmd, err |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | closure@542, closure@653, closure@549, approved, err, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_schema_test.go` | invalidCPU, err, invalidReplicas, err, invalidNamespace, ... |
| `src/features/platform-regime/internal/contracts/platform-regime.schema.go` | cmd, cmd, reg, cmd, validateRegimeCommandTopology, ... |
| `src/features/platform-regime/internal/contracts/platform-regime.types.go` | DataResidencyRegions, AuditRetentionDays, RPOMinutesTier1, CorrelationID, StandbyRegionCount, ... |
| `src/features/policy-as-code/internal/contracts/policy.contracts.go` | trimmedNamespace, TenantID, UpdatedAt, CorrelationID, trimmedName, ... |
| `src/features/policy-as-code/internal/domain/rules/policy.rules.go` | expr, trimmed, ch, ValidateCELRuleExpression, expr, ... |
| `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go` | AuditScanFinding, policy, Namespace, Enforcement, WorkloadID, ... |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | isProtectedNamespaceBlocked, cleanNamespace, input |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go` | now, workloadID, GetExceptionByID, matching, id, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | tenantID, namespace, workloadID, validateWorkloadQueryParams |
| `src/features/policy-as-code/tests/policy_rules_machine_test.go` | err, expr, expr, err, t, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | measureDAGDepth, req, maxChild, roleLower, node, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | normalizedID, isPagerDuty, httpClient, status, pagerDutyIncidentResponse, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | BreakGlassTicketVerifierPort |
| `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go` | unauthorizedApproverReq, err, shortReasonReq, ceilingExceededReq, err, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | req, canonical, sum, plan, ComputePlanHash, ... |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | reserveBeforeEffect, tenantID, tenantID, err, spec, ... |
| `src/features/service-catalog/internal/contracts/service-catalog.schema.go` | ValidateRegisterServiceInput, input |
| `src/features/service-catalog/internal/contracts/service-catalog.types.go` | Owner, Lifecycle, TenantID, RegisterServiceInput, ID, ... |
| `src/infra/clients/backup/types.go` | cfg, ValidateBackupPlanConfig |
| `src/infra/clients/certificates/generator.go` | validateCertificateSpec, spec |
| `src/infra/clients/cloudresource/manifest_generator.go` | ValidateMetadata, meta, validateAndResolveDNS, err, spec |
| `src/infra/clients/gateway/route_generator.go` | matchDTO, buildCustomMatch, pathType, Path, pathValue, ... |
| `src/infra/clients/gateway/types.go` | r, Validate, Headers, Validate, PathValue, ... |
| `src/infra/clients/gitops/committer.go` | validateCommitRequest, req |
| `src/infra/clients/kms/envelope_engine.go` | err, ciphertext, env, err, err, ... |
| `src/infra/config/config.go` | AllowedOrigins, APICORSConfig |
| `src/infra/middleware/http_chain.middleware.go` | closure@211, corsCfg, r, h, hdrVer, ... |
| `src/infra/middleware/pagination.go` | defaultLimit, defaultLimit, cfg, parsed, trimmed, ... |
| `src/shared/errors/application.error.go` | fields, message, NewValidationError |

## Entry Points

- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleOIDCAuthorize`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go::TestValidateIncidentAndOnCallRules`

## Connected Communities

- **gitops-reconciliation/tests +35 dirs** (42 cross-edges)
- **clients/cloudresource +14 dirs** (10 cross-edges)
- **clients/gateway +16 dirs** (7 cross-edges)
- **rest/v1 +11 dirs · HandlerFunc** (7 cross-edges)
- **domain/rules +24 dirs** (6 cross-edges)
- **infrastructure/adapters +21 dirs** (4 cross-edges)
- **. +8 dirs · EncodeToString** (4 cross-edges)
- **infrastructure/adapters +19 dirs** (4 cross-edges)
- **infrastructure/adapters +44 dirs** (4 cross-edges)
- **infrastructure/adapters +6 dirs** (4 cross-edges)
- **internal/contracts +14 dirs** (4 cross-edges)
- **. +7 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +5 dirs · NewForbiddenError** (3 cross-edges)
- **infra/middleware +41 dirs** (2 cross-edges)
- **infrastructure/adapters +1 dirs** (2 cross-edges)
- **infrastructure/adapters +28 dirs · make** (2 cross-edges)
- **internal/service +8 dirs** (2 cross-edges)
- **infrastructure/adapters +28 dirs · int** (2 cross-edges)
- **features/policy-as-code · TestPolicyRules_NonExceptableCa…** (1 cross-edges)
- **infra/config +2 dirs** (1 cross-edges)
- **infrastructure/adapters +5 dirs** (1 cross-edges)
- **infrastructure/adapters +13 dirs** (1 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (1 cross-edges)
- **infra/observability +19 dirs** (1 cross-edges)
- **infrastructure/adapters +10 dirs** (1 cross-edges)
- **infra/middleware +4 dirs** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateSpecApprovalProduct…** (1 cross-edges)
- **deployment-orchestrator/internal · executeParallelGates** (1 cross-edges)
- **. +2 dirs · applyIntEnvOverrides** (1 cross-edges)
- **infrastructure/adapters +3 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-582")
explore(operation:"context", task:"understand internal/contracts +44 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleOIDCAuthorize"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
