---
name: gortex-clients-gateway-16-dirs
description: "Work in the clients/gateway +16 dirs area — 607 symbols across 25 files (77% cohesion)"
---

# clients/gateway +16 dirs

607 symbols | 25 files | 77% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/deployment-strategies/internal/domain/rules/deployment-strategies.rules.go`
- `src/features/deployment-strategies/tests/deployment_strategies_test.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/role-based-access-control/tests/role_based_access_control_architecture_test.go`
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
| `src/features/deployment-strategies/internal/domain/rules/deployment-strategies.rules.go` | migrationMetadata, normalized, ValidateExpandContractMigration |
| `src/features/deployment-strategies/tests/deployment_strategies_test.go` | err, t, err, TestExpandContract_BreakingMigration, err |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | appErr, err, resolveErrorStatus, msg |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | IsRuntimeIgnoredField, resourceKind, fieldPath |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.schema.go` | cmd, cmd |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | RolloutConfig, GitOpsAppConfig, AnalysisMetrics, ExternalID, ServerURL, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | cmd, RunAsNonRoot, pb, out, ImagePullPolicy, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | err, ctx, synthesizeGatewayManifests, bundle, backendYAML, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | cmd, b, buildDeploymentObject, namespace, mutations, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | cmd, bundle, existing, applied, checkIdempotencyReplay, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | client, err, cmd, bundle, err, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | cmd, cmd, bucketYAML, cfg, cmd, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go` | mutations, bundle, TestExecuteProvisionDAG_InvalidSpecRejection, t, TestExecuteProvisionDAG_SynthesizesCanaryAndCloudBundle, ... |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | resourceJSON, ruleExpression, evaluateManifestViolation, ruleExpression, evaluatePlatformGovernanceViolation, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_architecture_test.go` | err, TestRBACServiceAndDomain_NoEnvOrTimersOrGoroutines, closure@209, t, srcRoot, ... |
| `src/infra/clients/certificates/certificate_test.go` | TestGenerateCertificateYAMLCustomRSA, yaml, spec, TestGenerateCertificateYAMLDefaultValues, err, ... |
| `src/infra/clients/certificates/generator.go` | spec, GenerateCertificateYAML, err, params |
| `src/infra/clients/certificates/types.go` | KeySize, SecretName, Namespace, IssuerName, Name, ... |
| `src/infra/clients/cloudresource/cloud_resource_test.go` | ctx, err, t, client, result, ... |
| `src/infra/clients/gateway/cloud_armor_generator.go` | Kind, drainingSec, bytes, gcpBackendPolicySpec, computeSecurityPolicySpec, ... |
| `src/infra/clients/gateway/gateway_test.go` | TestHTTPRouteGenerator_CustomRulesAndParentRef, closure@161, err, TestCloudArmorGenerator_GCPBackendPolicyValidation, gen, ... |
| `src/infra/clients/gateway/route_generator.go` | Rules, Port, pathMatchDTO, err, Value, ... |
| `src/infra/clients/gateway/types.go` | ProjectID, Namespace, ServicePort, Rules, TimeoutSec, ... |
| `src/infra/middleware/http_chain.middleware.go` | acceptsJSON, accept, trimmed |

## Entry Points

- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go::TestGenerateManifestBundleCompliant`

## Connected Communities

- **clients/cloudresource +14 dirs** (22 cross-edges)
- **cmd/idp +16 dirs** (12 cross-edges)
- **infrastructure/adapters +27 dirs** (11 cross-edges)
- **infrastructure/adapters +37 dirs** (9 cross-edges)
- **infrastructure/adapters +44 dirs** (8 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (8 cross-edges)
- **infrastructure/adapters +28 dirs · make** (7 cross-edges)
- **internal/contracts +44 dirs** (7 cross-edges)
- **infrastructure/adapters +19 dirs** (4 cross-edges)
- **clients/rollouts +5 dirs** (3 cross-edges)
- **domain/rules +24 dirs** (3 cross-edges)
- **app/bridges +19 dirs** (2 cross-edges)
- **pkg/api +1 dirs** (2 cross-edges)
- **infrastructure/adapters +10 dirs** (2 cross-edges)
- **clients/gateway · CloudArmorRule** (1 cross-edges)
- **clients/resilience +17 dirs** (1 cross-edges)
- **infrastructure/adapters +21 dirs** (1 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **. +1 dirs · TestAutoscalingArchitecture_NoE…** (1 cross-edges)
- **clients/rollouts +3 dirs** (1 cross-edges)
- **infrastructure/adapters +6 dirs** (1 cross-edges)
- **infra/db +6 dirs** (1 cross-edges)
- **infrastructure/adapters +28 dirs · int** (1 cross-edges)
- **clients/backup** (1 cross-edges)
- **domain/rules · formatAnalysisMetricYAML** (1 cross-edges)
- **clients/certificates · resolveCertificateParams** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-581")
explore(operation:"context", task:"understand clients/gateway +16 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go::TestGenerateManifestBundleCompliant"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
