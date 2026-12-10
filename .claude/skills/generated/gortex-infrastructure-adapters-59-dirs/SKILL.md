---
name: gortex-infrastructure-adapters-59-dirs
description: "Work in the infrastructure/adapters +59 dirs area — 967 symbols across 81 files (68% cohesion)"
---

# infrastructure/adapters +59 dirs

967 symbols | 81 files | 68% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:k8s.io/apimachinery/pkg/apis/meta/v1/unstructured`
- `src/features/automated-rollback/internal/contracts/automated-rollback.schema.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.types.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/controlplane.adapter.go`
- `src/features/autoscaling/internal/contracts/autoscaling.schema.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/deployment-orchestrator/internal/domain/rules/deployment-orchestrator.rules.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.schema.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/domain/rules/disaster-recovery.rules.go`
- `src/features/disaster-recovery/tests/disaster_recovery_test.go`
- `src/features/environment-management/internal/contracts/environment-management.schema.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.bootstrap.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.githost.http.adapter.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.schema.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_secret_test.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/image-security/internal/contracts/image-security.schema.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go`
- `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.schema.go`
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
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/policy-as-code/tests/policy_rules_machine_test.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go`
- `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go`
- `src/features/service-catalog/internal/contracts/service-catalog.schema.go`
- `src/features/service-catalog/internal/contracts/service-catalog.types.go`
- `src/features/service-templates/internal/api/rest/v1/service-templates.rest.handler.go`
- `src/features/service-templates/internal/contracts/service-templates.schema.go`
- `src/features/service-templates/internal/contracts/service-templates.types.go`
- `src/features/service-templates/internal/domain/machines/service-templates.template.machine.go`
- `src/features/service-templates/tests/service_templates_schema_test.go`
- `src/infra/clients/backup/types.go`
- `src/infra/clients/certificates/generator.go`
- `src/infra/clients/cloudresource/manifest_generator.go`
- `src/infra/clients/gateway/route_generator.go`
- `src/infra/clients/gateway/types.go`
- `src/infra/clients/gitops/committer.go`
- `src/infra/clients/kms/envelope_engine.go`
- `src/infra/clients/kms/mock_kms.go`
- `src/infra/clients/kms/types.go`
- `src/infra/clients/kubernetes/client.go`
- `src/infra/clients/kubernetes/kubernetes_test.go`
- `src/infra/config/config.go`
- `src/infra/middleware/http_chain.middleware.go`
- `src/infra/middleware/ingress_meta.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | strings, ToUpper, TrimLeft, Sum256, HasPrefix, ... |
| `external-call::dep:k8s.io/apimachinery/pkg/apis/meta/v1/unstructured` | k8s.io/apimachinery/pkg/apis/meta/v1/unstructured |
| `src/features/automated-rollback/internal/contracts/automated-rollback.schema.go` | ValidatePreflightInput, NormalizeServiceName, err, err, raw, ... |
| `src/features/automated-rollback/internal/contracts/automated-rollback.types.go` | ResetBreakerInput, ApprovedBy, RootCause, ServiceName, TenantID |
| `src/features/automated-rollback/internal/infrastructure/adapters/controlplane.adapter.go` | namespace, namespace, drain, NewK8sArgoRolloutsAdapter, dyn |
| `src/features/autoscaling/internal/contracts/autoscaling.schema.go` | input, plan, evaluateIdentity, workload |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | ctx, billingAccountID, UpsertTenantBillingAccount, tenantID, closure@177 |
| `src/features/deployment-orchestrator/internal/domain/rules/deployment-orchestrator.rules.go` | applyDeployDefaults, normalizeDeployFields, req, req, NormalizeAndValidate, ... |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go` | ValidateStartRolloutInput |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | u, updateRolloutContainerImage, err, targetImage, setErr, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go` | obj, ok, destMap, found, updatedDests, ... |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | err, validateAndCheckActive, err, plan, ctx, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.schema.go` | ValidateFenceDatasetCommand, tier, cmd, validateFloorsForTier, ValidateDeclareIncidentCommand, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | TenantID, Scope, PlanID, Actor, DeclareIncidentCommand, ... |
| `src/features/disaster-recovery/internal/domain/rules/disaster-recovery.rules.go` | secondApprover, declarer, initiator, ValidateTwoPersonFailover, ValidateTwoPersonDeclaration, ... |
| `src/features/disaster-recovery/tests/disaster_recovery_test.go` | cmdViolateRTO, err, TestDRPlanValidationAndFloors, err, TestTwoPersonRuleEnforcement, ... |
| `src/features/environment-management/internal/contracts/environment-management.schema.go` | ValidateCreatePromotionRequest, topo, ValidateInitializeProjectCommand, ValidateCreateFlowRequest, req, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | allRegionsHavePrefix, regions, ValidateDataClassesForRegions, low, dc, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | roles, kmsKey, hasPrimitiveRole, env, TerraformBackend, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.bootstrap.http.adapter.go` | resolveBootstrapAdminToken, err, explicit, t, ts, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go` | b, resolvePlanHashFromBuild, sum |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.githost.http.adapter.go` | cp, base, NewGitHostAdapter, cfg, base |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.schema.go` | p, ValidateWebhookPayload |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | SecretBackendConfig, CSIDriverName, TenantID, Name, TriggeredSyncs, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | cfg, ValidateSecretMechanismConfig |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go` | cfg, resolveExternalSecretRef, resolveSealedSecretRef, ref, cfg, ... |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | signature, closure@119, IngestWebhook, ctx, ctx, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_secret_test.go` | t, tc, TestValidateSecretMechanismConfig, tests, closure@67 |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | r, RedirectURI, q, fallback, HandleOIDCAuthorize, ... |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | method, identityProjectID, GenerateCITrustTerraformHCL, sig, m, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | repoSlug, ResolveRepositoryID, target, resp, err, ... |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | rid, isNumericRepoID, err, v, ctx, ... |
| `src/features/image-security/internal/contracts/image-security.schema.go` | ValidateImageScanCommand, cmd |
| `src/features/image-security/internal/contracts/image-security.types.go` | WorkloadExposure |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | unknownSLA, ClassifyVulnerabilityPriority, now, cfg, recordVulnMetrics, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | baseURL, timeout, SetBearerToken, timeout, NewGCPArtifactAnalysisAdapter, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go` | token, SetBearerToken |
| `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.schema.go` | body, action, body, FromAPIDelete, RetentionDecision, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go` | runbookURL, err, normalizedTier, pager, ValidateWorkloadCommand, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | Enabled, DatasetFencingEnabled, cmd, CronSchedule, StandbyCluster, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | ValidateJITSubjectIdentity, normalizedTier, ValidateIncidentAndOnCallRules, resources, reg, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | err, validateProvisionInputs, err, cmd |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | err, closure@577, cmd2, t, closure@634, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_schema_test.go` | TestValidateWorkloadCommand, err, err, valid, invalidNamespace, ... |
| `src/features/platform-regime/internal/contracts/platform-regime.schema.go` | validateRegimeCommandRetentionAndResidency, validateRegimeCommandIdentity, validateRegimeCommandKMSAndRecovery, cmd, reg, ... |
| `src/features/platform-regime/internal/contracts/platform-regime.types.go` | StandbyRegionCount, RTOMinutesTier1, Jurisdiction, KMSKeyCustodyMode, AuditRetentionDays, ... |
| `src/features/policy-as-code/internal/contracts/policy.contracts.go` | DetectionPair, WorkloadID, err, validateEnums, TenantID, ... |
| `src/features/policy-as-code/internal/domain/rules/policy.rules.go` | expr, ValidateCELRuleExpression, ch, expr, parenCount, ... |
| `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go` | ExternalID, AuditScanFinding, activeExceptions, Namespace, scanWorkloadFindings, ... |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | input, isProtectedNamespaceBlocked, cleanNamespace |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | namespace, tenantID, validateWorkloadQueryParams, workloadID |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | closure@241, tenantID, ListActiveViolations, policyID, ctx |
| `src/features/policy-as-code/tests/policy_rules_machine_test.go` | validExpressions, TestPolicyRules_ValidateCELRuleExpression, expr, t, invalidExpressions, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | res, err, r, maxChild, measureDAGDepth, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | err, err, Incident, decodeTicketApproval, resp, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go` | base, path, path, path, sidecarURL |
| `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go` | validReq, err, unauthorizedApproverReq, err, err, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | validateReservationBasics, sum, plan, canonical, ComputePlanHash, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go` | closure@40, ctx, approval, RecordApproval |
| `src/features/service-catalog/internal/contracts/service-catalog.schema.go` | input, ValidateRegisterServiceInput |
| `src/features/service-catalog/internal/contracts/service-catalog.types.go` | Name, TenantID, Owner, ID, Lifecycle, ... |
| `src/features/service-templates/internal/api/rest/v1/service-templates.rest.handler.go` | r, err, mapTargetStatusToEvent, dto, sub, ... |
| `src/features/service-templates/internal/contracts/service-templates.schema.go` | ParameterSpecDTO, Key, SemVer, InstantiateDTOToDomain, dto, ... |
| `src/features/service-templates/internal/contracts/service-templates.types.go` | ParameterSpec, Key, Key, TemplateAnswer, Variant, ... |
| `src/features/service-templates/internal/domain/machines/service-templates.template.machine.go` | TemplateLifecycleEvent |
| `src/features/service-templates/tests/service_templates_schema_test.go` | err, TestSchema_DTOConversions, ctx, err, err, ... |
| `src/infra/clients/backup/types.go` | cfg, ValidateBackupPlanConfig |
| `src/infra/clients/certificates/generator.go` | spec, validateCertificateSpec |
| `src/infra/clients/cloudresource/manifest_generator.go` | spec, err, ValidateMetadata, meta, validateAndResolveDNS |
| `src/infra/clients/gateway/route_generator.go` | Path, matchDTO, pathType, m, pathValue, ... |
| `src/infra/clients/gateway/types.go` | PathValue, PathType, h, Validate, Validate, ... |
| `src/infra/clients/gitops/committer.go` | validateCommitRequest, req |
| `src/infra/clients/kms/envelope_engine.go` | decodeEnvelopeFields, dek, err, err, env, ... |
| `src/infra/clients/kms/mock_kms.go` | actualCiphertext, nonce, Decrypt, err, RegisterKey, ... |
| `src/infra/clients/kms/types.go` | Algorithm, KeyURI, EncryptedDEK, CreatedAt, DecryptedPayload, ... |
| `src/infra/clients/kubernetes/client.go` | masterURL, isInClusterEndpoint, trimmed |
| `src/infra/clients/kubernetes/kubernetes_test.go` | TestIsInClusterEndpoint, tc, t, cases, got |
| `src/infra/config/config.go` | AllowedOrigins, APICORSConfig |
| `src/infra/middleware/http_chain.middleware.go` | corsMiddleware, corsCfg, ct, origin, hasValidMutationContentType, ... |
| `src/infra/middleware/ingress_meta.go` | extractTraceID, r, parts, tp, sc |
| `src/shared/errors/application.error.go` | fields, NewValidationError, message |

## Entry Points

- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleOIDCAuthorize`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go::TestValidateIncidentAndOnCallRules`

## Connected Communities

- **gitops-reconciliation/tests +44 dirs** (55 cross-edges)
- **infrastructure/adapters +23 dirs** (13 cross-edges)
- **infrastructure/adapters +68 dirs** (10 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (9 cross-edges)
- **automated-rollback/tests +38 dirs** (8 cross-edges)
- **infrastructure/adapters +41 dirs** (8 cross-edges)
- **infrastructure/adapters +39 dirs** (7 cross-edges)
- **internal/contracts +15 dirs** (7 cross-edges)
- **internal/contracts +23 dirs** (6 cross-edges)
- **. +4 dirs** (6 cross-edges)
- **infrastructure/adapters +26 dirs** (6 cross-edges)
- **. +7 dirs** (5 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (4 cross-edges)
- **app/bridges +46 dirs** (3 cross-edges)
- **infrastructure/adapters +16 dirs · NewHTTPClient** (3 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (3 cross-edges)
- **role-based-access-control/tests +12 dirs** (3 cross-edges)
- **internal/contracts +19 dirs** (3 cross-edges)
- **domain/rules +6 dirs** (3 cross-edges)
- **internal/contracts · FromAPIRequest** (2 cross-edges)
- **infrastructure/adapters +7 dirs** (2 cross-edges)
- **infra/observability +27 dirs** (2 cross-edges)
- **infrastructure/adapters +33 dirs** (2 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (2 cross-edges)
- **. +6 dirs · VerifyWebhookHMAC** (2 cross-edges)
- **identity-integration/internal** (1 cross-edges)
- **infrastructure/adapters +5 dirs · IdentityService** (1 cross-edges)
- **internal/contracts +8 dirs** (1 cross-edges)
- **infra/middleware +32 dirs** (1 cross-edges)
- **features/policy-as-code · TestPolicyRules_NonExceptableCa…** (1 cross-edges)
- **internal/contracts · ValidateSignalInput** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateSpecApprovalProduct…** (1 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (1 cross-edges)
- **environment-management/tests +28 dirs** (1 cross-edges)
- **cost-allocation/internal · Allocation** (1 cross-edges)
- **rest/v1 +14 dirs** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **features/environment-management · callControlPlaneTypedJSON** (1 cross-edges)
- **rest/v1 +2 dirs · completeRequest** (1 cross-edges)
- **rest/v1 +4 dirs · writeMappedErr** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-730")
explore(operation:"context", task:"understand infrastructure/adapters +59 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleOIDCAuthorize"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
