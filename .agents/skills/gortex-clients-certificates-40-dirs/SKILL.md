---
name: gortex-clients-certificates-40-dirs
description: "Work in the clients/certificates +40 dirs area — 598 symbols across 56 files (67% cohesion)"
---

# clients/certificates +40 dirs

598 symbols | 56 files | 67% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/autoscaling/internal/contracts/autoscaling.schema.go`
- `src/features/deployment-orchestrator/internal/domain/rules/deployment-orchestrator.rules.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.schema.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/domain/rules/disaster-recovery.rules.go`
- `src/features/disaster-recovery/tests/disaster_recovery_test.go`
- `src/features/environment-management/internal/contracts/environment-management.schema.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.schema.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_schema_test.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/image-security/internal/contracts/image-security.schema.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_schema_test.go`
- `src/features/platform-regime/internal/api/rest/v1/platform-regime.rest.handler.go`
- `src/features/platform-regime/internal/contracts/platform-regime.schema.go`
- `src/features/platform-regime/internal/contracts/platform-regime.types.go`
- `src/features/platform-regime/tests/platform_regime_test.go`
- `src/features/policy-as-code/internal/contracts/policy.contracts.go`
- `src/features/policy-as-code/internal/domain/rules/policy.rules.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go`
- `src/features/policy-as-code/internal/infrastructure/ports/policy.repository.port.go`
- `src/features/policy-as-code/tests/policy_rules_machine_test.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/service-catalog/internal/contracts/service-catalog.schema.go`
- `src/features/service-catalog/internal/contracts/service-catalog.types.go`
- `src/infra/clients/backup/types.go`
- `src/infra/clients/certificates/certificate_test.go`
- `src/infra/clients/certificates/generator.go`
- `src/infra/clients/certificates/types.go`
- `src/infra/clients/cloudresource/manifest_generator.go`
- `src/infra/clients/gateway/route_generator.go`
- `src/infra/clients/gateway/types.go`
- `src/infra/clients/gitops/committer.go`
- `src/infra/clients/gitops/gitops_test.go`
- `src/infra/clients/gitops/types.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | SetCookie, Slice, New, ToLower, TrimRight, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.schema.go` | evaluateIdentity, input, workload, plan |
| `src/features/deployment-orchestrator/internal/domain/rules/deployment-orchestrator.rules.go` | req, NormalizeAndValidate |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go` | ValidateStartRolloutInput |
| `src/features/deployment-strategies/internal/infrastructure/adapters/argo_rollouts.adapter.go` | targetImage, first, podSpec, containers, ok, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/mesh_traffic.adapter.go` | destMap, extractCanaryWeight, ok, spec, ok, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.schema.go` | tier, rpo, ValidateCreateDRPlanCommand, cmd, validateFloorsForTier, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | Initiator, DurationMins, Namespace, EvidenceLinks, TenantID, ... |
| `src/features/disaster-recovery/internal/domain/rules/disaster-recovery.rules.go` | secondApprover, approver, initiator, ValidateTwoPersonDeclaration, declarer, ... |
| `src/features/disaster-recovery/tests/disaster_recovery_test.go` | err, err, err, cmdValid, err, ... |
| `src/features/environment-management/internal/contracts/environment-management.schema.go` | ValidateCreatePromotionRequest, ValidateCreateEnvironmentRequest, req, c, t, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | r, hasPrimitiveRole, roles, lower |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | suBase, bearerToken, NewGCPHTTPProvisionerAdapter, rmBase, timeout, ... |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.schema.go` | cmd, p, ValidateWebhookPayload, ValidateSyncCommand |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | GitOpsWebhookPayload, CommitSHA, RepositoryURL, EventType, Author, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | ValidateSecretMechanismConfig, cfg |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | b, i, cmd, BenchmarkValidateSyncCommand |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_schema_test.go` | t, err, emptyIdempotency, err, err, ... |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | ExpectedNonce, Code, State, Claims, RawIDToken, ... |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | m, trust, GenerateCITrustTerraformHCL, sig, ref, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | bearerToken, timeout, NewHTTPIdentityClientsAdapter, timeout, WithGitHostBaseURL, ... |
| `src/features/image-security/internal/contracts/image-security.schema.go` | ValidateImageScanCommand, cmd |
| `src/features/image-security/internal/contracts/image-security.types.go` | WorkloadExposure |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | exposure, v, ClassifyVulnerabilityPriority |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | bearerToken, baseURL, token, SetBearerToken, projectID, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go` | token, SetBearerToken |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go` | ValidateWorkloadCommand, normalizedTier, cmd, ValidateOnCallAndRunbook, normalizedTier, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | Reason, StandbyCluster, StandbyRegion, LockBackups, TenantID, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | pager, violations, GeneratePeerAuthenticationYAML, violations, subjectID, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | closure@730, hash2, closure@754, closure@723, hash1, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_schema_test.go` | invalidCPU, t, TestValidateWorkloadCommand, err, err, ... |
| `src/features/platform-regime/internal/api/rest/v1/platform-regime.rest.handler.go` | meta, r, err, cmd, decoder, ... |
| `src/features/platform-regime/internal/contracts/platform-regime.schema.go` | reg, cmd, ValidateCreateRegimePolicyCommand |
| `src/features/platform-regime/internal/contracts/platform-regime.types.go` | ComputeRegimePolicyPublicID, rawID, hasher, clean, digest |
| `src/features/platform-regime/tests/platform_regime_test.go` | err, err, err, valid, err, ... |
| `src/features/policy-as-code/internal/contracts/policy.contracts.go` | trimmedNamespace, Validate, Validate, trimmedExtID, trimmedNamespace, ... |
| `src/features/policy-as-code/internal/domain/rules/policy.rules.go` | bracketCount, externalID, IsRuleExceptable, trimmed, parenCount, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go` | policy, byExtID, GetPolicyByPublicID, policies, matching, ... |
| `src/features/policy-as-code/internal/infrastructure/ports/policy.repository.port.go` | PolicyRepositoryPort |
| `src/features/policy-as-code/tests/policy_rules_machine_test.go` | allowedRules, r, expr, err, t, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | ValidateJITRequest, ok, hasPermissionInHashset, ok, set, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go` | err, shortReasonReq, err, nodesProxyReq, err, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | sum, plan, canonical, ComputePlanHash |
| `src/features/service-catalog/internal/contracts/service-catalog.schema.go` | input, ValidateRegisterServiceInput |
| `src/features/service-catalog/internal/contracts/service-catalog.types.go` | Lifecycle, ID, TenantID, Owner, Name, ... |
| `src/infra/clients/backup/types.go` | cfg, ValidateBackupPlanConfig |
| `src/infra/clients/certificates/certificate_test.go` | err, caSpec, caYAML, t, acmeSpec, ... |
| `src/infra/clients/certificates/generator.go` | spec, manifest, manifest, GenerateIssuerYAML |
| `src/infra/clients/certificates/types.go` | IssuerSpec, CAServerSecretName, Email, ServerURL, Type, ... |
| `src/infra/clients/cloudresource/manifest_generator.go` | meta, ValidateMetadata |
| `src/infra/clients/gateway/route_generator.go` | buildCustomMatch, pathType, m, pathType, Path, ... |
| `src/infra/clients/gateway/types.go` | PathType, r, Validate, HTTPRouteMatch, Validate, ... |
| `src/infra/clients/gitops/committer.go` | treeHasher, Commit, req, treeSHA, file, ... |
| `src/infra/clients/gitops/gitops_test.go` | committer, err, err, ctx, TestGitManifestCommitterValidation, ... |
| `src/infra/clients/gitops/types.go` | CommitResult, Branch, Author, SignKeyID, CommitSHA, ... |
| `src/shared/errors/application.error.go` | message, NewValidationError |

## Entry Points

- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go::TestValidateIncidentAndOnCallRules`

## Connected Communities

- **role-based-access-control/tests +48 dirs** (43 cross-edges)
- **rest/v1 +4 dirs · writeEnvelopeError** (12 cross-edges)
- **clients/cloudresource +24 dirs** (11 cross-edges)
- **clients/gateway +13 dirs** (8 cross-edges)
- **. +5 dirs · Read** (6 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (6 cross-edges)
- **domain/rules +26 dirs** (6 cross-edges)
- **app/bridges +42 dirs** (5 cross-edges)
- **infrastructure/adapters +41 dirs** (5 cross-edges)
- **infrastructure/adapters +7 dirs** (5 cross-edges)
- **clients/kms +16 dirs** (4 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (3 cross-edges)
- **infrastructure/adapters +24 dirs** (2 cross-edges)
- **infrastructure/adapters +25 dirs** (2 cross-edges)
- **clients/resilience +2 dirs** (1 cross-edges)
- **rest/v1 +7 dirs** (1 cross-edges)
- **infrastructure/adapters +15 dirs** (1 cross-edges)
- **. +5 dirs · VerifyWebhookHMAC** (1 cross-edges)
- **features/platform-regime · PlatformRegimePolicyRecord** (1 cross-edges)
- **identity-integration/internal · IdentityService** (1 cross-edges)
- **infrastructure/adapters +16 dirs** (1 cross-edges)
- **infrastructure/adapters +3 dirs** (1 cross-edges)
- **identity-integration/internal · CompleteOIDCCallbackWithToken** (1 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-509")
explore(operation:"context", task:"understand clients/certificates +40 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go::TestValidateIncidentAndOnCallRules"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
