---
name: gortex-kubernetes-workload-provisioning-tests-18-dirs
description: "Work in the kubernetes-workload-provisioning/tests +18 dirs area — 774 symbols across 28 files (76% cohesion)"
---

# kubernetes-workload-provisioning/tests +18 dirs

774 symbols | 28 files | 76% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/deployment-strategies/internal/domain/rules/deployment-strategies.rules.go`
- `src/features/deployment-strategies/tests/deployment_strategies_test.go`
- `src/features/environment-management/tests/environment_management_port_conformance_test.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/machines/kubernetes-workload-provisioning.machine.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_machine_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/service-templates/tests/service_templates_architecture_test.go`
- `src/infra/clients/certificates/certificate_test.go`
- `src/infra/clients/certificates/generator.go`
- `src/infra/clients/certificates/types.go`
- `src/infra/clients/cloudresource/cloud_resource_test.go`
- `src/infra/clients/gateway/cloud_armor_generator.go`
- `src/infra/clients/gateway/gateway_test.go`
- `src/infra/clients/gateway/route_generator.go`
- `src/infra/clients/gateway/types.go`
- `src/infra/middleware/http_chain.middleware.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Contains |
| `src/features/deployment-strategies/internal/domain/rules/deployment-strategies.rules.go` | ValidateExpandContractMigration, migrationMetadata, normalized |
| `src/features/deployment-strategies/tests/deployment_strategies_test.go` | err, err, err, TestExpandContract_BreakingMigration, t |
| `src/features/environment-management/tests/environment_management_port_conformance_test.go` | postureAndAuditMockMux, r, w |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | err, msg, appErr, resolveErrorStatus |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | IsRuntimeIgnoredField, resourceKind, fieldPath |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go` | cmd, cmd |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | WorkloadIdentityYAML, ApprovedSpecHash, SecretMounts, ExternalID, SecretYAML, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/machines/kubernetes-workload-provisioning.machine.go` | next, event, WorkloadEvent, current, TransitionWorkloadState, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | LimitsMemory, cmd, pb, cmd, cmd, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | armorGen, ctx, cmd, ExecuteProvisionDAG, err, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | buildDeploymentYAML, workloadName, cmd, mutations, lr, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | ctx, err, admissionReport, closure@170, record, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | client, err, client, mutations, TestGenerateManifestBundle_PeerAuthenticationAndServiceEntry, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_machine_test.go` | err, s5, s4, current, s6, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | cmd, pa, t, sinkYAML, t, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go` | err, TestExecuteProvisionDAG_InvalidSpecRejection, cmd, TestExecuteProvisionDAG_SynthesizesCanaryAndCloudBundle, mutations, ... |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | evaluatePodSecurityViolation, ruleExpression, resourceJSON, resourceJSON, ruleExpression, ... |
| `src/features/service-templates/tests/service_templates_architecture_test.go` | imp, isForbiddenDomainImport |
| `src/infra/clients/certificates/certificate_test.go` | t, yaml, spec, err, TestGenerateCertificateYAMLDefaultValues, ... |
| `src/infra/clients/certificates/generator.go` | keyAlgo, keyAlgo, duration, formatDNSNames, dnsList, ... |
| `src/infra/clients/certificates/types.go` | RenewBefore, CertificateSpec, Duration, KeySize, KeyAlgorithm, ... |
| `src/infra/clients/cloudresource/cloud_resource_test.go` | workloadID, err, ctx, result, spec1, ... |
| `src/infra/clients/gateway/cloud_armor_generator.go` | buildBackendDefault, gcpBackendPolicyDefault, DrainingTimeoutSec, CloudArmorGenerator, timeoutSec, ... |
| `src/infra/clients/gateway/gateway_test.go` | cfg, err, weight, TestCloudArmorGenerator_GCPBackendPolicySuccess, cfg, ... |
| `src/infra/clients/gateway/route_generator.go` | Hostnames, GenerateHTTPRouteYAML, bytes, Kind, buildParentRefs, ... |
| `src/infra/clients/gateway/types.go` | Description, ParentRefs, LoggingEnabled, Name, ComputeSecurityPolicyConfig, ... |
| `src/infra/middleware/http_chain.middleware.go` | acceptsJSON, trimmed, accept |

## Connected Communities

- **infrastructure/adapters +23 dirs** (30 cross-edges)
- **environment-management/tests +28 dirs** (17 cross-edges)
- **infrastructure/adapters +59 dirs** (9 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (8 cross-edges)
- **infrastructure/adapters +39 dirs** (8 cross-edges)
- **rest/v1 +14 dirs** (7 cross-edges)
- **infrastructure/adapters +68 dirs** (7 cross-edges)
- **infrastructure/adapters +41 dirs** (6 cross-edges)
- **infrastructure/adapters +11 dirs · TestSelfService_INV09_INV10_EC0…** (5 cross-edges)
- **infrastructure/adapters +33 dirs** (4 cross-edges)
- **internal/contracts +15 dirs** (4 cross-edges)
- **cmd/idp +14 dirs** (3 cross-edges)
- **infrastructure/adapters +3 dirs · mapKubernetesError** (3 cross-edges)
- **clients/rollouts +5 dirs** (3 cross-edges)
- **automated-rollback/tests +38 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (2 cross-edges)
- **infrastructure/adapters +9 dirs** (2 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (2 cross-edges)
- **app/bridges +46 dirs** (2 cross-edges)
- **kubernetes-workload-provisioning/internal · ProvisionStep** (1 cross-edges)
- **internal/service · buildInitialRecord** (1 cross-edges)
- **pkg/api +2 dirs** (1 cross-edges)
- **infra/db +7 dirs** (1 cross-edges)
- **internal/contracts +23 dirs** (1 cross-edges)
- **clients/rollouts +6 dirs** (1 cross-edges)
- **clients/backup** (1 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **internal/contracts +19 dirs** (1 cross-edges)
- **clients/gateway · CloudArmorRule** (1 cross-edges)
- **domain/rules · formatAnalysisMetricYAML** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-756")
explore(operation:"context", task:"understand kubernetes-workload-provisioning/tests +18 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
