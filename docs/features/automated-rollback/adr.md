# Architecture Decision Records (ADRs) — `automated-rollback`

> **Revision Scope (`2026-12-09`):** Records the three decisions that were open in `business-logic.md` (`D-RB-QUARANTINE`, `D-RB-EXTERNAL`, `D-RB-FLAGS`), taken by the core developer, and the behaviour that now implements them. Other open items (`D-RB-MIGRATE`, `D-RB-AUTO`, `D-RB-SIGNALS`, `D-RB-REVERT`, `D-RB-POSTPROMO`, `D-RB-FREEZE`, `B-2`) keep their provisional defaults and are not decided here.

| ADR | Title | Decision register | Status | Reversibility |
|---|---|---|---|---|
| **ADR-001** | Forensic capture into tenant-scoped open-source object storage, then delete the pod; heap dumps only with per-incident approval | `D-RB-QUARANTINE` (RB-10, RB-11) | Accepted | Costly |
| **ADR-002** | Peer-service comparison as the second signal that separates a shared dependency outage from a release regression | `D-RB-EXTERNAL` (EC-R02) | Accepted | Reversible |
| **ADR-003** | Feature-flag provider port, fail-closed until a provider is chosen; a flag flip never completes a rollback | `D-RB-FLAGS` | Accepted | Reversible |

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
