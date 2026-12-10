---
name: gortex-infrastructure-adapters-26-dirs
description: "Work in the infrastructure/adapters +26 dirs area — 981 symbols across 52 files (71% cohesion)"
---

# infrastructure/adapters +26 dirs

981 symbols | 52 files | 71% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:k8s.io/apimachinery/pkg/labels`
- `external-call::dep:k8s.io/client-go/applyconfigurations/core/v1`
- `external-call::dep:k8s.io/client-go/applyconfigurations/meta/v1`
- `external-call::dep:k8s.io/client-go/applyconfigurations/networking/v1`
- `external-call::dep:k8s.io/client-go/informers`
- `external-call::dep:k8s.io/client-go/tools/cache`
- `src/cmd/idp/gcp_bootstrap.go`
- `src/cmd/idp/main.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.types.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/controlplane.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/fake_controlplane.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/feature_flag_http.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/forensic_fail_closed.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/forensic_k8s.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/forensic_store_gcs.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/forensic_store_s3.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/forensic_telemetry.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/gitlab_git_revert.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/http_probe.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/notify_pagerduty.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/adapters/peer_signals.adapter.go`
- `src/features/automated-rollback/internal/infrastructure/ports/automated-rollback.ports.go`
- `src/features/automated-rollback/internal/infrastructure/queries/automated-rollback.queries.go`
- `src/features/automated-rollback/internal/service/automated-rollback.service.go`
- `src/features/automated-rollback/tests/automated_rollback_controlplane_test.go`
- `src/features/automated-rollback/tests/automated_rollback_forensic_adapters_test.go`
- `src/features/automated-rollback/tests/automated_rollback_forensics_test.go`
- `src/features/automated-rollback/tests/automated_rollback_gaps_test.go`
- `src/features/automated-rollback/tests/automated_rollback_quarantine_reaper_test.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.runner-http.engine.adapter.go`
- `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.webhook.publisher.adapter.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go`
- `src/features/service-templates/internal/contracts/service-templates.schema.go`
- `src/features/service-templates/internal/contracts/service-templates.types.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.cel.admission.adapter.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.ci.http.adapter.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.merge3.adapter.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.scm.http.adapter.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.workload.http.adapter.go`
- `src/features/service-templates/internal/infrastructure/ports/service-templates.scaffolder.port.go`
- `src/features/service-templates/internal/service/service-templates.service.go`
- `src/features/service-templates/tests/service_templates_test_helpers_test.go`
- `src/infra/clients/kms/envelope_engine.go`
- `src/infra/db/db.error-mapper.go`
- `src/infra/observability/instrument/errors.go`
- `src/infra/observability/instrument/span.go`
- `src/shared/kernel/kernel.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | LimitReader, NewRequestWithContext, WriteFile, NewDecoder, byte, ... |
| `external-call::dep:k8s.io/apimachinery/pkg/labels` | k8s.io/apimachinery/pkg/labels |
| `external-call::dep:k8s.io/client-go/applyconfigurations/core/v1` | k8s.io/client-go/applyconfigurations/core/v1 |
| `external-call::dep:k8s.io/client-go/applyconfigurations/meta/v1` | k8s.io/client-go/applyconfigurations/meta/v1 |
| `external-call::dep:k8s.io/client-go/applyconfigurations/networking/v1` | k8s.io/client-go/applyconfigurations/networking/v1 |
| `external-call::dep:k8s.io/client-go/informers` | k8s.io/client-go/informers |
| `external-call::dep:k8s.io/client-go/tools/cache` | k8s.io/client-go/tools/cache |
| `src/cmd/idp/gcp_bootstrap.go` | invokeBootstrapEndpoint, DryRun, jwtTok, closure@146, ProjectID, ... |
| `src/cmd/idp/main.go` | bootstrapSecret, token, err, err, err, ... |
| `src/features/automated-rollback/internal/contracts/automated-rollback.types.go` | Name, CanaryPod, Service, PeerSample, RolloutID, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/controlplane.adapter.go` | argoApplicationStatus, errKind, ScaleDownCanary, rolloutID, token, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/fake_controlplane.adapter.go` | FakeControlPlaneAdapter |
| `src/features/automated-rollback/internal/infrastructure/adapters/feature_flag_http.adapter.go` | serviceName, Flags, TenantID, DisableFlags, start, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/forensic_fail_closed.adapter.go` | ctx, IsolateCanaryPod, CollectPodLogs, closure@84, ListCanaryPods, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/forensic_k8s.adapter.go` | err, closure@285, NewK8sForensicPodAdapter, pod, canaryPodsFrom, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/forensic_store_gcs.adapter.go` | key, ref, start, closure@48, ctx, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/forensic_store_s3.adapter.go` | body, resp, err, PutObject, closure@67, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/forensic_telemetry.adapter.go` | lookback, target, profileSeconds, start, artifact, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/gitlab_git_revert.adapter.go` | token, baseBranch, req, in, closure@77, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/http_probe.adapter.go` | RunProbes, ctx, probeOnce, res, start, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/notify_pagerduty.adapter.go` | tgt, url, start, target, notifyTarget, ... |
| `src/features/automated-rollback/internal/infrastructure/adapters/peer_signals.adapter.go` | body, parsed, row, samples, fetchPeerSamples, ... |
| `src/features/automated-rollback/internal/infrastructure/ports/automated-rollback.ports.go` | RolloutPort, ForensicPodPort, ProbePort, GitOpsPort, GitRevertPort, ... |
| `src/features/automated-rollback/internal/infrastructure/queries/automated-rollback.queries.go` | podName, BuildQuarantinePolicyName |
| `src/features/automated-rollback/internal/service/automated-rollback.service.go` | clean, ctx, disableFlags |
| `src/features/automated-rollback/tests/automated_rollback_controlplane_test.go` | TestGitRevertAdapterUsesConfiguredRepositoryAndReadsPullRequestURL, body, url, t, serveBody, ... |
| `src/features/automated-rollback/tests/automated_rollback_forensic_adapters_test.go` | dyn, hash, pods, canaryPod, err, ... |
| `src/features/automated-rollback/tests/automated_rollback_forensics_test.go` | ListCanaryPods |
| `src/features/automated-rollback/tests/automated_rollback_gaps_test.go` | TestGitLabGitRevertAdapterConformance, port, err, url, tc, ... |
| `src/features/automated-rollback/tests/automated_rollback_quarantine_reaper_test.go` | err, gErr, scheme, dyn, err, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go` | err, start, idempotent, cleanBase, spec, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | resp, token, buildJSONRequest, v, gcpHTTPCall, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | ListExpiredPreviews, ctx, closure@320, now, out, ... |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.runner-http.engine.adapter.go` | err, err, roundTrip, path, out, ... |
| `src/features/infrastructure-as-code/internal/infrastructure/adapters/infrastructure-as-code.webhook.publisher.adapter.go` | ctx, ev, resp, closure@40, send, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | Close, streamingSessionCloser, cancel |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go` | ctx, base, HealthCheck, err, err, ... |
| `src/features/service-templates/internal/contracts/service-templates.schema.go` | RenderedFileDTO, mapFilesFromDTO, out, in, Content, ... |
| `src/features/service-templates/internal/contracts/service-templates.types.go` | IsSymlink, RunbookURL, Content, Replicas, Image, ... |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.cel.admission.adapter.go` | res, closure@39, in, labels, in, ... |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.ci.http.adapter.go` | url, in, err, client, Files, ... |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.merge3.adapter.go` | trio, err, err, err, writeMergeInputs, ... |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.scm.http.adapter.go` | Title, CreateProtectedRepo, req, ctx, err, ... |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.workload.http.adapter.go` | ctx, spec, resp, spec, CPURequest, ... |
| `src/features/service-templates/internal/infrastructure/ports/service-templates.scaffolder.port.go` | Variant, CostCenter, ImageRef, Accepted, FailingRuleIDs, ... |
| `src/features/service-templates/internal/service/service-templates.service.go` | ctx, polRes, deps, err, ciErr, ... |
| `src/features/service-templates/tests/service_templates_test_helpers_test.go` | pass, SubmitWorkload, stubWorkloadPort, calls, VerifyBuildAndAttest, ... |
| `src/infra/clients/kms/envelope_engine.go` | dek, encryptedDEK, err, additionalData, nonce, ... |
| `src/infra/db/db.error-mapper.go` | pqErr, err, mapStorageCondition |
| `src/infra/observability/instrument/errors.go` | fn, line, ok, file, c, ... |
| `src/infra/observability/instrument/span.go` | val, span, ctx, extra, name, ... |
| `src/shared/kernel/kernel.go` | Message, Cause, Unwrap, Kind, Retryable, ... |

## Connected Communities

- **infra/middleware +32 dirs** (30 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (26 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (21 cross-edges)
- **infrastructure/adapters +41 dirs** (20 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (20 cross-edges)
- **infrastructure/adapters +59 dirs** (18 cross-edges)
- **infrastructure/adapters +23 dirs** (17 cross-edges)
- **environment-management/tests +28 dirs** (15 cross-edges)
- **infrastructure/adapters +16 dirs · NewHTTPClient** (14 cross-edges)
- **automated-rollback/tests +38 dirs** (10 cross-edges)
- **infrastructure/adapters +1 dirs · ClientSpan** (10 cross-edges)
- **internal/contracts +19 dirs** (9 cross-edges)
- **infrastructure/adapters +39 dirs** (8 cross-edges)
- **domain/rules +6 dirs** (6 cross-edges)
- **infra/observability +27 dirs** (6 cross-edges)
- **infrastructure/adapters +68 dirs** (5 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (4 cross-edges)
- **service-templates/tests +8 dirs** (4 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (3 cross-edges)
- **infrastructure/adapters +33 dirs** (3 cross-edges)
- **. +9 dirs** (3 cross-edges)
- **. +2 dirs · LoadCLISettings** (2 cross-edges)
- **. +1 dirs · extractPrometheusSamples** (2 cross-edges)
- **internal/infrastructure · SCMConfig** (2 cross-edges)
- **internal/contracts +23 dirs** (2 cross-edges)
- **clients/gitops** (2 cross-edges)
- **infrastructure/adapters +3 dirs · mapKubernetesError** (2 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **cmd/idp · executeDeployHTTP** (1 cross-edges)
- **infrastructure/adapters +6 dirs** (1 cross-edges)
- **infrastructure/lifecycle +9 dirs** (1 cross-edges)
- **internal/contracts +15 dirs** (1 cross-edges)
- **clients/admission +3 dirs** (1 cross-edges)
- **features/environment-management · callControlPlaneTypedJSON** (1 cross-edges)
- **cmd/idp +14 dirs** (1 cross-edges)
- **environment-management/internal · scanEnvClass** (1 cross-edges)
- **cmd/idp · executeBootstrapHTTP** (1 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (1 cross-edges)
- **cmd/idp +4 dirs** (1 cross-edges)
- **. +4 dirs** (1 cross-edges)
- **. +2 dirs · BuildPprofURL** (1 cross-edges)
- **infrastructure/adapters +7 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-706")
explore(operation:"context", task:"understand infrastructure/adapters +26 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
