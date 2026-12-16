# Server-side and CI build design (deployment-orchestrator)

Status: implemented as edits, NOT built or run. Needs owner approval before `build.server_enabled` is turned on anywhere.

## Modes
`build_mode` = `local` (CLI builds, 201, unchanged) | `server` (platform builds) | `ci` (GitHub Actions builds, premium). `server` and `ci` answer 202 with a `Location` header; the run stays PENDING while build stages are recorded.

## Ports, adapters, wiring (no feature imports another feature)
- Ports (feature-owned, `internal/infrastructure/ports/deployment-orchestrator.build.ports.go`): `BuildEntitlementPort`, `ImageBuilderPort`, `CIBuildPort`, `ImageGatePort`, `BuildQueuePort`, `BuildReleasePort`.
- Public bridge interfaces: `index.build.go`; `ModuleDeps` fields `ImageBuilder`, `CIBuild`, `BuildEntitlement`, `ImageGate`.
- Adapters live in `src/app/bridges`: host docker builder, isolated Job builder, CI builder (via `source-control-integration` `SourceBuild`), plus `src/infra/clients/imagebuild` (extract, argv build, Job builder) and `src/infra/clients/github/archive.go`.
- `src/app/compose.go` + `compose_build.go` select the adapter from config. Entitlement default is the config adapter (`build.ci_enabled`), the single future payment hook.

## Flow
1. `POST /api/v1/deployments` validates (rules, flag, entitlement), saves the PENDING run with a request snapshot, returns 202.
2. `BuildWorkerLifecycle` ticks every `build.worker_interval_seconds`; `ProcessPendingBuilds` lists runs with `image_digest=''` and a stale or empty claim, claims by conditional UPDATE (lease), advances stages, persists after each stage.
3. server stages: `source_fetch`, `build`, `image_import`, `image_gate`. ci stages: `ci_dispatch`, `ci_build`, `ci_artifact`, `image_gate`. A ci run that is still running is released with a claim time so it is re-polled after `build.ci_poll_interval_seconds` (no blocking).
4. Success: run + `deployment.build.completed` outbox row in one transaction, then the existing deploy flow (process engine or direct pipeline) runs with the produced digest.
5. Failure/timeout (`build.total_deadline_seconds` from creation): run FAILED with bounded reason, same transaction writes the event with outcome `failed`; temp dir always removed, failed image dropped.
6. Crash recovery: claim lease expiry re-queues; passed stages are not repeated for ci (dispatch looks up an existing workflow run named `idp-<run id>` before dispatching); server builds restart from `source_fetch` (idempotent: fresh temp dir, tag overwritten). The outcome reaper excludes runs still in the build queue; the build deadline is their reaper.
7. Concurrency: one pass processes up to `build.batch_size` runs sequentially per replica. A cross-replica global cap is NOT enforced (decision needed).

## Executors (server mode) - risk
- `host` (`build.server_executor: host`): docker CLI on the API host. RISK: executes repository Dockerfiles on the API host with docker access; conflicts with SV-17/33/35/36/80 unless an exception is recorded. Local development only: refuses to start unless the current `environment` is in `build.host_allowed_environments`. Needs owner approval. Not claimed safe.
- `isolated` (`build.server_executor: isolated`): one Kubernetes Job per run in a builder namespace, rootless daemonless BuildKit (chosen over kaniko because kaniko needs root in the container; BuildKit rootless runs as uid 1000 but needs relaxed seccomp/AppArmor, an exception the owner must accept), no service-account token, no platform secrets, non-root, read-only root FS, dropped capabilities, resource limits, `activeDeadlineSeconds`, `ttlSecondsAfterFinished`, NetworkPolicy egress allow-list (`deploy/k8s/base/builder`, not yet in the base kustomization), run and tenant-hash labels, `ReapOrphans`. Digest is read from the termination message (BuildKit metadata, `containerimage.digest`, validated as sha256).
- Gap: the isolated Job needs a short-lived source URL; no such delivery endpoint exists yet, so `FetchSource` fails closed until a `SourceURLProvider` is wired.

## Security notes
Tarball: host allow-list (`codeload.github.com` added to `log_download_allowed_hosts`), credentials stripped on redirect, size cap. Extraction: root-confined `os.Root`, no links/devices/setuid, entry/depth/path/byte caps. Docker: argv only, empty environment, no build args, `--pull=false`, timeout, bounded redacted log tail. CI artifact `idp-image.json` is untrusted: closed schema, sha256 digest, registry allow-list. Workflow proposal: PR only, never default branch, idempotency key required.

## Data
Migrations `20261215110000` (columns, NOT VALID checks, partial index) and `20261215110100` (VALIDATE). `image_digest` may be empty only while a build is pending.

## Terminal statuses and problem codes
Run statuses are `READY`, `BLOCKED`, `FAILED` (non-terminal: `PENDING`, `CHECKING_GATES`, `PROVISIONING`, `DEPLOYING`). Stage statuses: `PASSED`, `BLOCKED`, `FAILED`, `QUEUED`, `RUNNING`. Problem codes added: `BUILD_WORKFLOW_MISSING` (declared; not yet emitted by the dispatch path). Rule ids: `DO-BUILD-SERVER-DISABLED`, `DO-BUILD-MODE-PREMIUM`, `DO-BUILD-SOURCE`, `DO-BUILD-NAME`, `DO-BUILD-FAILED`, `DO-BUILD-ARTIFACT`, `DO-BUILD-TIMEOUT`, `DO-BUILD-IMAGE-GATE`.

## Owner decisions
Registry host / image prefix, builder and fetch images, builder namespace, resource limits, deadline/TTL, source delivery for isolated builds, image-security gating of built images (existing `assess-image` step still runs on the digest when the security bridge is wired; `image_gate` records `scan_skipped_by_policy` otherwise), retention of `triggered_by` and metering rows, global concurrency cap.

## Hardening addendum (isolated and host executors)
Extraction: symlink and hardlink entries are skipped and counted (`ExtractResult.SkippedLinks`, names bounded by `ExtractLimits.MaxSkipNames`), never created; they still count toward the file cap. Regular files get 0755 when any exec bit is set, else 0644; setuid/setgid/sticky are never applied; directories use `build.extract_dir_mode` (0755) inside the 0700 per-build root.

Isolated Job fetch: the init container no longer pipes `wget` into `tar`. It writes the download through `head -c` (cap `build.max_archive_bytes`), checks the uncompressed size (`build.max_extract_bytes`) and entry count (`build.max_extract_files`) with `gzip -dc | head -c` and `tar -t`, then extracts. The fetch image must provide `sh`, `wget`, `head`, `wc`, `gzip`, `tar` and `rm` (all BusyBox applets; `head -c` needs BusyBox built with fancy head). The extracted tree can still contain symlinks, which BuildKit resolves inside the context sandbox. Pod and containers use seccomp `RuntimeDefault`; the workspace emptyDir has `build.isolated_workspace_size_limit`; both containers have ephemeral-storage requests and limits (`build.isolated_ephemeral_request`, `build.isolated_ephemeral_limit`). Job name, run label and cleanup all derive from `imagebuild.RunKey` (lowercase, `_` becomes `-`).

Seccomp exception (owner decision, not applied): rootless BuildKit normally needs `Unconfined` or a `Localhost` profile for the builder container, or `--oci-worker-no-process-sandbox` under `RuntimeDefault`. The `idp-builds` namespace enforces Pod Security `baseline`, which rejects `Unconfined`; the builder therefore keeps `RuntimeDefault` until the owner picks a `Localhost` profile or relaxes the namespace label.

NetworkPolicy: `deploy/k8s/base/builder` is default-deny with DNS only. `deploy/k8s/overlays/builder` (opt-in, not referenced by `base/kustomization.yaml`) patches in registry and source-endpoint egress; its CIDRs and ports are TEST-NET placeholders that must be replaced. At boot the isolated executor refuses to start unless the policy named by `build.isolated_network_policy` exists in `build.isolated_namespace` (`ErrNetworkPolicyMissing`). No `SourceURLProvider` is wired: `FetchSource` still fails closed.

Host executor: after a successful import into the cluster node, the built image is removed from the host unless `build.keep_images` is true; without `build.cluster_node_container` the image is kept because the host is then its only copy. Residual risk: with BuildKit, a Dockerfile `# syntax=` line makes the docker daemon pull the named frontend image even with `--pull=false`, and the docker CLI has no switch to forbid it. Mitigation is limited to the local-development-only gate (`build.host_allowed_environments`); the isolated executor does not use the docker daemon.
