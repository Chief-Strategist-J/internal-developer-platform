# Architecture Decision Records (ADRs) — `automated-rollback`

> **Revision Scope (`2026-12-09`):** Records the three decisions that were open in `overview.md` (`D-RB-QUARANTINE`, `D-RB-EXTERNAL`, `D-RB-FLAGS`), taken by the core developer, and the behaviour that now implements them. Other open items (`D-RB-MIGRATE`, `D-RB-AUTO`, `D-RB-SIGNALS`, `D-RB-REVERT`, `D-RB-POSTPROMO`, `D-RB-FREEZE`, `B-2`) keep their provisional defaults and are not decided here.

| ADR | Title | Decision register | Status | Reversibility |
|---|---|---|---|---|
| **ADR-001** | Forensic capture into tenant-scoped open-source object storage, then delete the pod; heap dumps only with per-incident approval | `D-RB-QUARANTINE` (RB-10, RB-11) | Accepted | Costly |
| **ADR-002** | Peer-service comparison as the second signal that separates a shared dependency outage from a release regression | `D-RB-EXTERNAL` (EC-R02) | Accepted | Reversible |
| **ADR-003** | Feature-flag provider port, fail-closed until a provider is chosen; a flag flip never completes a rollback | `D-RB-FLAGS` | Accepted | Reversible |
| **ADR-004** | Pure-core tiered decision engine (rules, machine, workflow) behind an instrumented service | `D-RB-AUTO`, `D-RB-SIGNALS` | Accepted | Costly |
| **ADR-005** | Persist first, then run the traffic-first abort pipeline asynchronously (`202`) | `RB-01`, `RB-03`, `RB-11` | Accepted (known gap: no durable resume) | Costly |
| **ADR-006** | Git is the source of truth: signed revert PR plus explicit reconcile before `ROLLED_BACK` | `D-RB-REVERT`, `RB-04` | Accepted (known gaps: branch/commit not created, empty PR URL) | Reversible |
| **ADR-007** | Per-service SHA freeze and repeat-rollback breaker with human reset | `D-RB-FREEZE`, `RB-05`, `RB-06` | Accepted (known gap: approver from body) | Reversible |
| **ADR-008** | One port per external system, one adapter per vendor, fail-closed composition root | `X-03`, `G-11` | Accepted | Reversible |
| **ADR-009** | PostgreSQL ledger with version CAS, immutable-column triggers and forced tenant RLS | `DC-21`, `DC-71`, `DC-72` | Accepted | Costly |
| **ADR-010** | Transactional outbox written with every ledger change | `DM-14` | Accepted (write side and relay lifecycle wired; no in-process consumer) | Reversible |
| **ADR-011** | Centralised configuration: `rollback:` policy block, fail-closed validation, API-configurable critical sections | `cfg.rb.*` | Accepted for the file/env model; ConfigMap block partly complete, API configuration **Proposed** | Reversible |
| **ADR-012** | Error contract for rollback routes: typed domain errors map to their own status, nothing else leaks | `v2.0-api-contract` | **Proposed** (current behaviour is a known gap) | Reversible |

---

## ADR-001: Forensic Capture into Tenant-Scoped Object Storage, Then Isolate One Pod

- **Status:** Accepted (`2026-12-09`), amended the same day by the owner: after capture one canary pod is isolated for `cfg.rb.quarantine` instead of being deleted at once.
- **Context:**
  RB-10 requires forensic data to follow its data class, and RB-11 requires that a failing pod never keeps acting. The business doc's provisional default kept one isolated pod alive under a deny-all NetworkPolicy for `cfg.rb.quarantine` (24h). A live pod holding citizen data is itself an exposure (`EC-R15`), and the workflow step that was meant to isolate it was never implemented: it returned a made-up pod name. The ledger record also carried a `forensics://{tenant}/{id}` reference that pointed at nothing.
- **Alternatives Considered:**
  1. Keep one isolated pod for `cfg.rb.quarantine` after capture — **Accepted (amended):** the pod is stripped of every routing label and put under a deny-all NetworkPolicy, so it cannot receive or send traffic while engineers inspect it; the exposure window is bounded by the TTL.
  2. Capture logs and profiles, then delete at once — **Rejected (amended):** engineers lose the live pod they need for inspection.
  3. Always take heap dumps — **Rejected:** heap dumps contain citizen data (RB-10).
- **Decision:**
  1. During an abort, `capture_forensics` collects **logs** (pod log tail), **OTel traces** (Tempo search for the service over a lookback window) and a **pprof CPU profile** from one canary pod, and writes each as a separate object to object storage under `tenants/{tenant}/rollbacks/{rollbackPublicId}/{logs.txt|traces.json|cpu.pprof}` (`contracts.ForensicObjectKey`; the tenant and id are validated, so no path traversal).
  2. The stored location is returned as `ForensicBundleRef` (the common prefix) and persisted on the rollback record. It is empty when nothing was captured; the ledger no longer pre-fills a reference.
  3. `isolated_quarantined_pod` (RB-11) runs after capture and quarantines the canary pod whether or not capture was complete, because isolation destroys no evidence. It creates the deny-all NetworkPolicy first, then strips the Rollout selector labels and `rollouts-pod-template-hash`, sets `idp.io/quarantine=<rolloutId>` and writes the expiry annotation `idp.io/quarantine-expires-at` (now plus `cfg.rb.quarantine`). A Rollout with no selector labels is refused and nothing is created.
  4. A **heap dump** (`heap.pprof`) is planned only when the trigger request carries `heapDumpApprovedBy` (a per-incident approval, recorded on the span as `heap_approved_by`); the request is rejected if it names an approver without asking for a forensic pod. No approval means no heap dump.
  5. Storage is behind `ForensicStorePort` with two adapters, chosen by `rollback.forensics.backend`: `s3` (any S3-compatible store such as MinIO, AWS Signature V4 on the standard library, no SDK) and `gcs` (JSON upload API, token from `gcp.oauth_access_token`). Both outbound clients use the resilient HTTP client with redirects blocked.
  6. Capture and isolation are **best-effort steps**: a failure is logged, recorded as a `workflow.step.degraded` span event, and the abort continues. Traffic is already at zero and stable capacity is verified before these steps (RB-01), so forensics must not block users' safety.
- **Consequences:**
  - Releasing the routing labels makes the ReplicaSet start a replacement pod, so capacity is restored while the quarantined pod lives on. Quarantine writes follow Integration I-60 to I-62: every Kubernetes write is a **server-side apply** by the registered field manager `idp-automated-rollback` (the routing labels are force-applied to the value `quarantined`, a declared takeover recorded in `integrations.yml`), managed objects carry `app.kubernetes.io/managed-by`, `idp.io/owner-feature` and `idp.io/tenant`, and the NetworkPolicy is owned by the pod so Kubernetes garbage-collects it when the pod is deleted.
  - Every Kubernetes call is bounded by `rollback.kubernetes_timeout_seconds` (registry `timeout.request`, I-04). The expiry reaper (EC-R15) reads quarantined pods from an informer cache, not by polling `list` (I-64), and starts only when `rollback.quarantine_reap_interval_seconds` is set; with it unset, expired pods must be removed by hand. It reports a quarantined pod with no readable expiry as an error each tick and never deletes it.
  - Not yet implemented, tracked in the live-verification issue: the runtime kill switch `enable_automated_rollback_abort` (I-15), a durable audit event for isolation and reaping (I-60), and explicit cluster targeting instead of the default kubeconfig (I-66).
  - Every backend value (endpoint, bucket, region, keys, timeouts, Tempo URL, pprof port, profile seconds, log tail lines, trace lookback) is configuration with **no defaults**. Until set, the store, telemetry and pod ports fail closed: aborts still complete, but no evidence is stored and the pod is not deleted.
  - Credentials come from the environment (`ROLLBACK_FORENSICS_ACCESS_KEY`, `ROLLBACK_FORENSICS_SECRET_KEY`) and never reach logs or spans.
  - The cluster role `platform-api-orchestrator` does not grant `pods/log` or `argoproj.io/rollouts`; both are required before live capture can work in-cluster. Retention of stored bundles (`B-1`) is not enforced by this feature.

---

## ADR-002: Peer-Service Comparison as the Second Signal for Shared Dependency Outages

- **Status:** Accepted (`2026-12-09`)
- **Context:**
  The canary-vs-stable comparison (RB-07) already cancels a dependency outage that hits both tracks. It cannot tell a release regression from a dependency that degrades only the canary's calls. `EC-R02` names a peer check as the second signal.
- **Alternatives Considered:**
  1. Canary-vs-stable only — **Insufficient:** blames the release when the dependency is the cause.
  2. Peer comparison — **Accepted** as the second signal, as the business doc's provisional default describes.
- **Decision:**
  1. When the canary verdict is an abort for error delta or latency (RB-07), and the signal request names a `dependency`, the service asks `PeerSignalsPort` for the error ratios of the other services that call the same dependency.
  2. If at least `peer_min_degraded` peers have an error ratio at or above `peer_err_threshold`, the decision becomes a **pause for a human** (rule `EC-R02`) instead of an abort. Otherwise the abort stands.
  3. A crashing canary pod (RB-01) is never attributed to a dependency, so that verdict is never changed by the peer check.
  4. If the peer data cannot be read, the abort stands and the failure is logged. Missing data never overrides a safe abort.
  5. The Prometheus adapter builds the query from `rollback.peer_error_query`, a PromQL template with `{tenant}`, `{dependency}` and `{service}` placeholders. All three values are validated identifiers before substitution. An empty or malformed result is an error, never "no peer is degraded".
- **Consequences:**
  - `peer_err_threshold`, `peer_min_degraded` and `peer_error_query` have **no defaults and no recorded source**. A signal request that names a dependency while they are unset returns a 503 naming the missing parameters.
  - The metric name inside the query template is deliberately left to configuration, because the platform's metrics for client calls per dependency are not defined in this repo.

---

## ADR-003: Feature-Flag Provider Port, Fail-Closed Until a Provider Is Chosen

- **Status:** Accepted (`2026-12-09`)
- **Context:**
  A feature flag can undo a behaviour change faster than an abort. The business doc's default was "none until a flag system is chosen", and rollback completion must not depend on a system nobody has chosen.
- **Alternatives Considered:**
  1. Platform flag service or per-team flags now — **Deferred:** no provider has been chosen.
  2. A port with no provider, plus a non-blocking step — **Accepted.**
  3. Counting a flag flip as `REVERTED` — **Rejected:** Git is the source of truth (RB-04); a flip leaves the bad SHA in Git.
- **Decision:**
  1. `FeatureFlagPort.DisableFlags(tenant, service, flags)` is the seam for a future provider. Today it is bound to the fail-closed adapter.
  2. The trigger request may list `featureFlags` (validated identifiers, de-duplicated). The `disable_feature_flags` step runs before canary scale-down, only when flags are listed, and is best-effort.
  3. A flag step failure, including "no provider wired", is logged and the abort continues. A successful flip is recorded on the span only; the rollback still moves through `ABORTED` to `REVERT_PR_OPENED`, and **the signed revert PR is still required**. A flag flip never sets `REVERTED`.
- **Consequences:**
  - Choosing a provider later means adding one adapter and binding it in the module; the rules and workflow do not change.
  - Until then, requests that list flags get no flag action and the degraded step is visible in logs and traces.

---

## Open items recorded with these decisions

- Values and recorded sources are still needed for the forensic and peer parameters listed above before go-live (Integration contract Part 0.6).
- The heap-dump approval is the identity supplied on the request and is gated by the route's RBAC. There is no separate approval workflow or approver-identity verification yet.
- The registry kill-switch keys named in `integrations.yml` for this feature are not wired to any code. The three new registry entries omit `kill_switch` rather than name one that does nothing.

---

## Revision Scope (`2026-12-09`, code-verified addendum)

ADR-004 to ADR-012 record decisions that exist in `src/features/automated-rollback` today. Each statement was read from code at the time of writing. Anything the code does not do is marked **Planned** or **Known gap**. Existing ADR-001 to ADR-003 are unchanged; where their text no longer matches the code, a correction is stated at the end of this file.

---

## ADR-004: Pure-Core Tiered Decision Engine Behind an Instrumented Service

- **Status:** Accepted (`2026-12-09`)
- **Context:** Rollback decisions must be explainable and testable without a cluster, while every call still needs spans and a ledger trail. The business doc splits the work into tiers (pre-flight, signal supervision, abort, Git reconcile, post-promotion, freeze).
- **Alternatives Considered:**
  1. Put decisions inside adapters or handlers — **Rejected:** untestable without infrastructure.
  2. Pure `rules`, `machine` and `workflow` packages, with the service as the only caller that wraps them in spans — **Accepted.**
- **Decision:**
  1. `rules` holds the decision table (`reasonTable`, one row per message and rule id): `EvaluatePreflight`, `EvaluateFreezeGate`, `EvaluateSignals` (error delta, latency ratio, pod health, sample size, saturation, segment SLO burn, soak), `EvaluateSharedDependency`, `EvaluateInconclusiveTimeout`, `EvaluateGitSync`, `CanRollbackPostPromotion`, `ApplyRollbackToFreeze`, `PlanForensicArtifacts`, `QuarantineExpired`.
  2. `machines.Transition` allows only these edges: `DETECTED` to `ABORTING | PAUSED_INCONCLUSIVE | FAILED`; `PAUSED_INCONCLUSIVE` to `ABORTING | DETECTED | FAILED`; `ABORTING` to `ABORTED | FAILED`; `ABORTED` to `REVERT_PR_OPENED | FAILED`; `REVERT_PR_OPENED` to `ROLLED_BACK | FAILED`. A self-transition is allowed. Anything else is a `409` conflict.
  3. `workflows.BuildExecutionSteps` returns the ordered abort steps. `CANARY_ABORT`: `set_canary_weight_zero`, `verify_canary_rps_zero`, `verify_stable_capacity`, `capture_forensics`, optional `isolate_quarantine_pod`, `disable_feature_flags`, `scale_down_canary`, `open_signed_revert_pr`, `freeze_service_sha`. `POST_PROMOTION`: `open_signed_revert_pr`, `freeze_service_sha`, `verify_argocd_converge`.
  4. A missing or errored signal never yields `SUCCESSFUL` (`RB-03`): an errored signal gives verdict `ERROR`, abort only after `consecutive_err_max` consecutive errors, otherwise pause for a human.
  5. Post-promotion rollback is refused with a rule violation (`RB-02`) unless the caller states that new writes are readable by the old version; `rollback_window` revisions behind makes it a fast-track.
- **Consequences:**
  - Rule and machine tests need no infrastructure. The service is the only place that adds spans, events and snapshots (OB v4.0).
  - `PAUSED_INCONCLUSIVE` is reachable in the machine but no service path persists it yet: `EvaluateInconclusivePause` only returns a decision (**Known gap**: an inconclusive canary is not recorded in the ledger).
  - The rules `EvaluateFirstDeploy`, `EvaluateCorrelation` and `ProbesHealthy` are now called by the service: the first-deploy gate in pre-flight (when `firstDeploy` is true; it needs `first_deploy.*` or returns `503`), synthetic probes in `signals:evaluate` (only when a probe port is built and the sample is below `min_sample`), and the correlation check after a trigger (several services rolling back inside `correlation.window_seconds` records an `automated_rollback.platform_incident` outbox event and notifies). These calls were added while this document was written; re-check the service if behaviour differs.
  - In the post-promotion workflow the steps `open_signed_revert_pr`, `freeze_service_sha` and `verify_argocd_converge` have no entry in the service step-handler map; the revert PR is opened after the step loop and the freeze is written at trigger time. `verify_argocd_converge` has no handler (**Known gap**).

---

## ADR-005: Persist First, Then Run the Traffic-First Abort Pipeline Asynchronously

- **Status:** Accepted (`2026-12-09`); durable resume is a known gap.
- **Context:** `RB-01` and `RB-03` require traffic to reach zero on the canary and stable capacity to be verified before any pod is removed. An abort can take longer than an HTTP request.
- **Alternatives Considered:**
  1. Run the whole abort inside the request — **Rejected:** ties safety to client timeouts.
  2. Persist the rollback and freeze in one transaction, return `202`, run the pipeline in a detached goroutine — **Accepted.**
  3. Durable job queue with resume — **Proposed** (see consequences).
- **Decision:**
  1. `TriggerRollback` validates input, applies the post-promotion rule, builds a record with status `ABORTING`, and `SaveRollbackAndFreeze` writes the rollback, the freeze and an `automated_rollback.initiated` outbox row in one transaction.
  2. The pipeline is launched with `Spawn(context.WithoutCancel(ctx), ...)` so a client disconnect does not cancel it.
  3. Steps run in order. `set_canary_weight_zero`, `verify_canary_rps_zero` (waits `drain_seconds`, then queries Prometheus; a non-zero rate returns a conflict), `verify_stable_capacity` and `scale_down_canary` are **fail-closed**: an error stops the pipeline. `capture_forensics`, `isolate_quarantine_pod` and `disable_feature_flags` are **best-effort**: an error is logged and recorded as `workflow.step.degraded`, and the pipeline continues.
  4. On success the record moves `ABORTING` to `ABORTED`, then the signed revert PR is requested and the record moves to `REVERT_PR_OPENED`. On a fail-closed error the record moves to `FAILED` (`automated_rollback.failed`).
- **Consequences:**
  - The caller sees `202` before the pipeline finishes and must poll `GET /rollbacks/{publicId}`.
  - **Known gap:** nothing resumes a pipeline after a process crash. A rollback stays `ABORTING` (or `ABORTED` if the crash came after the first transition) until an operator acts; `ReconcileGit` cannot move it because `ABORTING` to `ROLLED_BACK` is an illegal transition.
  - If `markRollbackFailed` itself cannot write, the failure is only logged.
  - The freeze and breaker counters are updated at trigger time, before the abort succeeds, so a failed abort still counts toward the breaker.

---

## ADR-006: Git Is the Source of Truth, Reconcile Before `ROLLED_BACK`

- **Status:** Accepted (`2026-12-09`); revert-PR creation is a known gap.
- **Context:** An abort that is not mirrored in Git is undone by the next Argo CD sync (`RB-04`).
- **Decision:**
  1. `GitRevertPort.OpenSignedRevertPR` is called after `ABORTED`. Adapters: GitHub (`POST /repos/{repo}/pulls`), GitLab (`POST /api/v4/projects/{repo}/merge_requests`), selected by `git_revert.provider`. Both block redirects, bound the response size and reject a response without an `http(s)` URL.
  2. `ReconcileGit` asks `GitOpsPort.VerifyRevisionSynced` (Argo CD application status for the given SHA). The status becomes `ROLLED_BACK` only when `rolloutHealthy`, the sync check passes and `mergedSha` equals `argocdSyncedSha`; otherwise it stays `REVERT_PR_OPENED`, and once `git_sync_seconds` has elapsed a `git_sync_page` ledger event with page outcome `PAGE_ON_CALL` is recorded.
  3. A flag flip or an abort alone never sets `ROLLED_BACK` (see ADR-003).
- **Consequences:**
  - **Known gap:** neither adapter creates the branch or the signed commit. Both adapters name a source branch `revert-<sha>` (GitHub `head`, GitLab `source_branch`) without a prior create-branch or commit call, so the provider rejects the request unless the branch already exists. Signing (`RB-12`) is not performed by this feature.
  - **Known gap:** neither adapter sends an idempotency key, so a retry after a timeout can open a second PR.
  - **Known gap:** `completeAbort` treats an empty PR URL with no error as success and leaves the record in `ABORTED` without a revert PR. The real adapters never return an empty URL without an error; the fake adapter can.
  - `reconcile-git` takes `mergedSha`, `argocdSyncedSha`, `rolloutHealthy` and `revertPrUrl` from the request body; they are not read from the Git host.

---

## ADR-007: Per-Service SHA Freeze and Repeat-Rollback Breaker

- **Status:** Accepted (`2026-12-09`); resolves the provisional default of `D-RB-FREEZE`.
- **Context:** A rolled-back SHA must not be redeployed, and a flapping service must stop retrying (`RB-05`, `RB-06`).
- **Decision:**
  1. `ApplyRollbackToFreeze` records the aborted SHA in `rolled_back_shas`, sets `frozen_until_new_sha`, and counts rollbacks in a rolling window of `breaker_window_seconds`. Exceeding `max_per_window` sets the breaker to `OPEN`.
  2. `EvaluatePreflight` and `CheckFreezeGate` block when the breaker is `OPEN` or the target SHA was already rolled back. The orchestrator reads the gate through `RollbackBridgeProvider.CheckReleaseAllowed`.
  3. `breaker:reset` closes the breaker, clears the freeze flag and the counter, and records `approvedBy` and `rootCause`.
- **Consequences:**
  - **Known gap:** `approvedBy` comes from the request body and is not compared with the authenticated principal, so any caller with `infrastructure:write` can name any approver. The same holds for `heapDumpApprovedBy` (ADR-001).
  - The freeze is per service and tenant (unique `(tenant_id, service_name)`); there is no platform-wide freeze. `EvaluateCorrelation` (several services rolling back in a window) is Planned.

---

## ADR-008: One Port per External System, One Adapter per Vendor, Fail-Closed Composition

- **Status:** Accepted (`2026-12-09`)
- **Context:** Argo Rollouts, Argo CD, GitHub/GitLab, Prometheus, Tempo, S3/GCS, a flag provider and notifiers all change independently.
- **Decision:**
  1. Ports (`ports/automated-rollback.ports.go`): `RolloutPort`, `GitOpsPort`, `GitRevertPort`, `SignalsPort`, `PeerSignalsPort`, `FeatureFlagPort`, `ForensicPodPort`, `ForensicTelemetryPort`, `ForensicStorePort`, `ProbePort`, `NotifierPort`, `RepositoryPort`.
  2. Adapters: Argo Rollouts (dynamic client), Argo CD HTTP, GitHub and GitLab revert, Prometheus HTTP (also the `PeerSignalsPort`), Kubernetes forensic pod adapter, Tempo/pprof telemetry, S3 and GCS stores, HTTP feature-flag adapter, HTTP probe adapter, PagerDuty and webhook notifiers, fake, and the fail-closed adapter that returns an unavailable error for every call.
  3. The composition root (`resolveControlPlanePorts`) chooses: live adapters when `feature_flags.enable_canary_rollouts` is true and the Kubernetes client builds; otherwise the fake adapter outside production and the fail-closed adapter in production. Each live port falls back to a fail-closed adapter when its own configuration is incomplete. Nothing is started inside `BuildModule`; the only lifecycle is the quarantine reaper, and it starts only when `quarantine_reap_interval_seconds` and `kubernetes_timeout_seconds` are set.
- **Consequences:**
  - A misconfigured port degrades only the steps that use it; the error text names the missing setting.
  - `ProbePort` and `NotifierPort` are built by the module only when configured (`probe.url`, count, interval, timeout and threshold; `notify.url`, `notify.routing_key`, `notify.timeout_seconds`, provider `pagerduty` or `webhook`). When unset they are `nil`, not fail-closed: probes are skipped and **no page is sent** (a stalled revert or a correlated rollback then only writes a ledger/outbox row and a log line). The shipped default has an empty `probe.url` and `routing_key`, so both are off until set.
  - **Known gap:** the registry kill switches named in `integrations.yml` for these integrations are not read by any adapter (see ADR-001 open items).
  - `context.yml` lists only `rollout`, `gitops`, `git-revert`, `signals`, `repository` ports and declares no produced events or lifecycles; it is stale against the code (contract drift, not edited here).

---

## ADR-009: PostgreSQL Ledger with Version CAS, Immutable Columns and Forced Tenant RLS

- **Status:** Accepted (`2026-12-09`)
- **Decision:**
  1. Schema `automated_rollback` holds `tenant_ref`, `rollback_events`, `service_freezes`, `outbox`, `processed_events` (migrations `20261208120000`, `20261208130000`). `rollback_events` and `service_freezes` use composite keys `(tenant_id, id)` and a foreign key to `tenant_ref`.
  2. Updates carry `WHERE tenant_id = ? AND id = ? AND version = ?`; a zero-row update returns a conflict (`concurrent rollback status conflict` or `concurrent service freeze modification detected`).
  3. A trigger forbids changing `id`, `tenant_id` and `correlation_id`.
  4. All five tables have `ENABLE` and `FORCE ROW LEVEL SECURITY` with a policy comparing `tenant_id` to `current_setting('app.current_tenant_id', true)` or the platform scope `app.statement_scope = 'platform'`. The repository sets the GUC inside each transaction (`set_config(..., true)`). Verified against the live database: the five policies exist.
  5. Rollback tenant ids can never be empty (`CHECK (tenant_id <> '')`), so an unset GUC matches no row. This differs from five Environment Management tables (see that feature's ADR-012).
- **Consequences:** Cross-tenant reads return not found rather than data. `ON DELETE RESTRICT` on the tenant foreign key blocks deleting a tenant that has rollbacks. The in-memory repository is used only when no database pool is given.

---

## ADR-010: Transactional Outbox Written with Every Ledger Change

- **Status:** Accepted (write side and `OutboxRelayLifecycle` implemented; no in-process consumer)
- **Decision:** `SaveRollbackAndFreeze`, `UpdateRollbackStatus` and `ResetServiceBreaker` insert an `automated_rollback.outbox` row in the same transaction. Event types: `automated_rollback.initiated`, `.aborted`, `.revert_pr_opened`, `.failed`, `.git_reconciled`, `.git_sync_page`, `.breaker_reset`, and `.platform_incident` (appended directly when the correlation rule fires). Payloads carry a `traceparent` for trace continuity. Migration `20261209151000` adds `attempts`, `parked_at` and `last_error` bookkeeping; `OutboxRelayLifecycle` (`automated-rollback-outbox-relay`, `automated-rollback.module.go:388-395`) calls `AutomatedRollbackService.RelayOutbox` under `db.NewExclusive` using the `rollbackEvents(mw.broker)` publisher (`src/app/compose.go:347`, `src/app/compose_messaging.go:77-82`).
- **Consequences:** Relay runs only when `rollback.outbox.relay_interval_seconds > 0`, `batch_size > 0`, and `messaging.url` is configured (with no publisher wired, nothing is relayed or marked). **Remaining gap:** `context.yml` declares `events.produces: []`, the AsyncAPI document has no entry for these events, and `EventHandlers()` still returns `nil` (no consumer inside this module).

---

## ADR-011: Centralised Configuration with Fail-Closed Validation

- **Status:** File/env model Accepted; ConfigMap block partially complete; API-configurable sections **Proposed**
- **Context:** Every threshold is a recorded decision (`integrations.yml` entries `automated-rollback-*`) and the code must not carry defaults for them.
- **Decision (in code today):**
  1. `RollbackConfig` (`src/infra/config/config.go`) is read from the `rollback:` block of `config/default.yaml`; secrets and some URLs come from environment variables (`ROLLBACK_FORENSICS_ACCESS_KEY`, `ROLLBACK_FORENSICS_SECRET_KEY`, `ROLLBACK_FEATURE_FLAGS_URL/TOKEN`, `ROLLBACK_NOTIFY_URL/ROUTING_KEY`, `ROLLBACK_PROBE_URL`, `GIT_REVERT_*`, `ARGOCD_*`).
  2. `RollbackPolicyConfig.Validate` rejects the policy when any core value is unset or `abort_scale_down_delay_seconds` is below `drain_seconds`; `EvaluateSignals`, `TriggerRollback` and `ReconcileGit` then return a `503` naming the missing keys. `ValidatePeerCheck`, `ValidateInconclusive`, `ValidateSLO`, `ValidateFirstDeploy` and `ValidateCorrelation` guard the optional checks the same way. `EvaluatePreflight` does not check the policy.
  3. `inconclusive_max_seconds` is intentionally absent from the default file (no recorded source): the inconclusive-timeout rule fails closed.
- **Proposed (not in code):**
  1. Complete the `rollback:` block. The ConfigMap (`deploy/k8s/base/config/configmap.yaml`, `default.yaml` key) now carries the core policy, `slo`, `probe`, `first_deploy`, `notify` and `correlation` values (it did not when this ADR was first written). **Known gap:** neither the ConfigMap nor `config/default.yaml` sets `forensics.*`, `feature_flags.*`, `peer_*`, `saturation_max`, `inconclusive_max_seconds` or `quarantine_reap_interval_seconds`; those features stay unconfigured.
  2. Expose the critical sections (thresholds, breaker, quarantine TTL) through an authenticated, audited configuration API with optimistic versions and a "gold standard" default profile as the starting point. No such route or code exists.
- **Consequences:** Operators changing thresholds today edit the ConfigMap or environment and restart; there is no hot reload. `policyFromConfig` maps the core policy, peer check, saturation, scale-down delay, SLO, soak, probe threshold, first-deploy and correlation values into `RollbackPolicyConfig`.

---

## ADR-012: Error Contract for Rollback Routes

- **Status:** **Proposed** (current behaviour is a known gap)
- **Context:** Handlers call `WriteDomainError(w, r, err, fallbackStatus)` with a fixed fallback: `422` for preflight, signals and trigger; `404` for get and reset; `409` for reconcile; `500` for list.
- **Current behaviour:** Errors that are application errors (validation, conflict, not found, rule violation, downstream unavailable) are written with their own status. Any other error is written with the route's fallback status and the raw `err.Error()` text (for `5xx` fallbacks the text is replaced by `internal server error`). So a database failure on `GET /rollbacks/{id}` returns `404` with the driver message, and a failure in `reconcile-git` returns `409`.
- **Proposed decision:** Map every error through a typed mapping (`NotFound`, `Conflict`, `Validation`, `RuleViolation`, `Unavailable`, `Internal`), never expose `err.Error()` for untyped errors, and register the rollback problem types in `problem-types.yaml` (none exist today).
- **Consequences:** Until then clients cannot distinguish "not found" from "store down" on read routes, and internal messages can leak.

---

## Corrections to earlier text in this file and in `failure-cases.md` / `diagrams.md`

- `failure-cases.md` row `RB-11 / D-RB-QUARANTINE` says isolation is an unimplemented stub. Current code: pod isolation runs through `ForensicPodPort.IsolateCanaryPod` (ADR-001 amended). Only `RolloutPort.IsolateQuarantinedPod` on the Argo Rollouts adapter is still a stub, and no workflow step calls it.
- `diagrams.md` uses the statuses `TRIGGERED`, `ABORTED_AWAITING_GIT`, `RECONCILE_TIMED_OUT` and `QUARANTINE_FAILED`. These do not exist in code; the persisted statuses are `DETECTED`, `PAUSED_INCONCLUSIVE`, `ABORTING`, `ABORTED`, `REVERT_PR_OPENED`, `ROLLED_BACK`, `FAILED`. Corrected diagrams are in `diagrams.md` section 4 onward.
- ADR-001 says the best-effort capture and isolation steps run "before" scale-down. In the workflow they run after `verify_stable_capacity` and before `scale_down_canary`; flag disabling sits between isolation and scale-down.
