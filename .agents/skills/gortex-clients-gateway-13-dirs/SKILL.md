---
name: gortex-clients-gateway-13-dirs
description: "Work in the clients/gateway +13 dirs area — 315 symbols across 21 files (75% cohesion)"
---

# clients/gateway +13 dirs

315 symbols | 21 files | 75% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/deployment-strategies/internal/domain/rules/deployment-strategies.rules.go`
- `src/features/deployment-strategies/tests/deployment_strategies_test.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/role-based-access-control/tests/role_based_access_control_architecture_test.go`
- `src/infra/clients/certificates/certificate_test.go`
- `src/infra/clients/certificates/generator.go`
- `src/infra/clients/certificates/types.go`
- `src/infra/clients/gateway/cloud_armor_generator.go`
- `src/infra/clients/gateway/gateway_test.go`
- `src/infra/clients/gateway/route_generator.go`
- `src/infra/clients/gateway/types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Contains |
| `src/features/deployment-strategies/internal/domain/rules/deployment-strategies.rules.go` | normalized, ValidateExpandContractMigration, migrationMetadata |
| `src/features/deployment-strategies/tests/deployment_strategies_test.go` | TestExpandContract_BreakingMigration, err, err, err, t |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | resolveErrorStatus, appErr, err, msg |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | IsRuntimeIgnoredField, resourceKind, fieldPath |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | ServerURL, TargetRevision, GitOpsAppConfig, Path, ProjectName, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | AllowPrivilegeEscalation, pdbRequired, minAvailable, LivenessPath, memReq, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | cmd, cmd, cmd, stepSynthesizeGateway, bundle, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | rg, bp, buildGatewayManifests, cmd, ag, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | cmd, TestGenerateManifestBundle_CertAndSecretManifests, ctx, ctx, err, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | cfg, mutations, t, cmd, mutations, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go` | mutations, err, bundle, ctx, cmd, ... |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | evaluateManifestViolation, ruleExpression, resourceJSON |
| `src/features/role-based-access-control/tests/role_based_access_control_architecture_test.go` | TestRBACServiceAndDomain_NoEnvOrTimersOrGoroutines, root, srcRoot, err, closure@209, ... |
| `src/infra/clients/certificates/certificate_test.go` | t, yaml, err, spec, t, ... |
| `src/infra/clients/certificates/generator.go` | spec, renewBefore, duration, dns, GenerateCertificateYAML, ... |
| `src/infra/clients/certificates/types.go` | DNSNames, KeySize, RenewBefore, Name, IssuerName, ... |
| `src/infra/clients/gateway/cloud_armor_generator.go` | err, cfg, bytes, err, NewCloudArmorGenerator, ... |
| `src/infra/clients/gateway/gateway_test.go` | yamlStr, cfg, err, t, tc, ... |
| `src/infra/clients/gateway/route_generator.go` | err, cfg, SectionName, httpRouteManifest, Type, ... |
| `src/infra/clients/gateway/types.go` | Namespace, Name, ParentRefs, Hostnames, ServicePort, ... |

## Connected Communities

- **clients/cloudresource +24 dirs** (18 cross-edges)
- **clients/certificates +40 dirs** (9 cross-edges)
- **role-based-access-control/tests +48 dirs** (9 cross-edges)
- **environment-management/tests +10 dirs** (8 cross-edges)
- **infrastructure/adapters +41 dirs** (6 cross-edges)
- **infrastructure/adapters +25 dirs** (5 cross-edges)
- **rest/v1 +7 dirs** (4 cross-edges)
- **clients/gateway · GenerateComputeSecurityPolicyYA…** (3 cross-edges)
- **infra/config +7 dirs** (3 cross-edges)
- **domain/rules +26 dirs** (3 cross-edges)
- **clients/rollouts +7 dirs** (2 cross-edges)
- **infrastructure/adapters +24 dirs** (2 cross-edges)
- **. +2 dirs · repoRelative** (1 cross-edges)
- **infrastructure/adapters +15 dirs** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)
- **clients/gateway · buildBackendDefault** (1 cross-edges)
- **app/bridges +42 dirs** (1 cross-edges)
- **. +1 dirs · TestAutoscalingArchitecture_NoE…** (1 cross-edges)
- **features/kubernetes-workload-provisioning · buildDAGSteps** (1 cross-edges)
- **infrastructure/adapters +9 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-505")
explore(operation:"context", task:"understand clients/gateway +13 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
