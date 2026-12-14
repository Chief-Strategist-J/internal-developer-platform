# ADR 0003: GitHub Source Control Integration (Phase 1–4)

- **Date:** 2026-12-14
- **Status:** ACCEPTED
- **Owner:** `@platform-core`
- **Deciders:** `@platform-core`, `@platform-security`, `@platform-data`
- **Governs:** `source-control-integration`, `src/infra/clients/github`, `contracts/openapi/source-control-integration/v1/openapi.yaml`, `integrations.yml`

---

## 1. Architectural Decisions (`A-01..A-17`)

| ID | Decision | Rationale & Enforcement |
|---|---|---|
| **A-01** | **Dedicated Hexagonal Feature (`source-control-integration`)** | Isolates VCS connections, repositories, CI bindings/runs, operation ledger, webhook inbox, and transactional outbox behind `index.go` and `src/app/bridges/`. Cross-feature internal imports are forbidden (`G-02`). |
| **A-02** | **Single `GitProvider` Port + Shared `src/infra/clients/github` Client** | Every provider adapter implements `ports.GitProvider` (plus Phase 1–2 explorer operations). HTTP transport uses `resilience.NewHTTPClient` (`I-146`), client-side token-bucket rate limiting (`I-157`), and bounded response reads (`I-147`). |
| **A-03** | **Credentials Held Exclusively as `secrets-management` References (`I-83`)** | Connections store `credential_refs` (and optional `ca_bundle_ref`) as `secrets-management` public IDs. Resolved via `src/app/bridges/source_control__secrets.bridge.go`; raw tokens/private keys are never persisted, logged, or echoed. |
| **A-04** | **GitHub Auth Schemes (`app`, `oauth`, `token`)** | Supports GitHub App (`RS256` JWT minted at the external GitHub boundary -> short-lived installation token, per `adr-pqc-zero-rsa-migration.md` scoped external exception), OAuth user-token exchange (persisted immediately into `secrets-management`), and PAT (`token`). |
| **A-05** | **Protected Branches Are PR-Only; Zero Force Push** | `ChooseMode` enforces `pull-request` mode for any protected or default branch. Stale base conflicts fail with `SCI_STALE_BASE`; force push does not exist as an operation. |
| **A-06** | **Idempotent Operation Ledger (`H-80`)** | Every mutating vendor write reserves a row in `source_control_integration.operation_ledger` keyed by `(tenant_id, op_key)` with `<parent>:v:<integration>:<ordinal>` and SHA-256 `params_digest` before calling GitHub. Unknown outcomes resolve by lookup before retry. |
| **A-07** | **Adapter-Only Bounded Retries (`H-40`)** | Services never retry. The HTTP adapter retries only `429` (honouring bounded `Retry-After`) and idempotent `GET`/`PUT`/`DELETE`/`HEAD` `5xx` or transport failures within a 3-attempt budget (`10%` retry budget ratio). |
| **A-08** | **Vendor 401/403 Mapping (`H-31`) & Connection Degradation** | Vendor `401`/`403` NEVER masquerades as caller `401`/`403`; REST ingress maps `ErrCredentialRejected` to `503 DEPENDENCY_UNAVAILABLE` (`H-31`). On active connections, vendor `401`/`403` also degrades the connection (`ACTIVE -> DEGRADED`) once. |
| **A-09** | **Tenant-Isolated PostgreSQL Persistence (`DC-17`, `DC-18`, `DC-72`)** | Dedicated schema `source_control_integration` with `tenant_ref`, composite `PRIMARY KEY (tenant_id, id)` (`UUIDv7`), opaque prefixed `public_id` (`scn_`, `scr_`, `scb_`, `scx_`), `ON DELETE RESTRICT` FKs, partial unique indexes `WHERE deleted_at IS NULL`, `BIGINT` versions, `SET search_path = pg_catalog, pg_temp` immutability/state-machine triggers, and `ENABLE` + `FORCE ROW LEVEL SECURITY` (`NULLIF(current_setting('app.current_tenant_id', false), '')`). |
| **A-10** | **Isolated Webhook Chain (`M-03`)** | Dedicated `/webhooks/github/v1` route bypasses user RBAC and executes: `Recover -> Trace -> Deadline -> Limits -> Bounded RateLimit -> Constant-time HMAC-SHA256 over raw bytes (dual-secret overlap) BEFORE JSON parse -> Fail-closed signed Timestamp tolerance check -> Tenant lookup via external_id_map -> Insert webhook_inbox -> Access audit -> 202/200`. CI state updates and change notifications run asynchronously in `WebhookInboxLifecycle` with fetch-before-process (`I-53`). |
| **A-11** | **Transactional Outbox & Exclusive Lifecycles (`OB-50`, `G-11`)** | Every state mutation writes to `source_control_outbox` in the same DB transaction. Three lifecycles (`outbox-relay`, `webhook-inbox`, `reconciliation`) launch exclusively via `instrument.Launch` under `db.NewExclusive` advisory locks. |
| **A-12** | **Closed OpenAPI 3.1 & Problem Details Catalog Parity** | Routes require `RBACMiddleware` (`ResourceSourceControl`), `IdempotencyMiddleware` on unsafe `POST`/`PATCH`, `If-Match` (`428`/`412`) on versioned writes, signed cursor pagination, `DecodeStrictJSON`, and bare `application/problem+json` errors matching `contracts/problems/problem-types.yaml`. |
| **A-13** | **Phase 1–2 GitHub Explorer & Sync Operations** | Exposes GitHub App/OAuth onboarding, org/installation discovery, remote repository listing & metadata sync, branch listing/details, commit listing, base...head comparison, and branch protection inspection without breaking existing `GitProvider` consumers. |
| **A-14** | **Phase 3–4 Commit & CI/CD Explorer + Actions (`5.D`, `5.E`, `5.F`)** | Read-through Commit Explorer (`commits/{sha}`, `files`, `diff`, `workflows`, `pull-requests`) and CI/CD Explorer (`workflows`, `workflow-runs`, `jobs`, `logs`, `artifacts`) plus `action: execute` CI/CD actions (`dispatch`, `rerun`, `rerun-failed`, `cancel`) with 64-bit IDs serialized as JSON `string` (`I-142`, `AP-05`). |
| **A-15** | **Redirect Credential Stripping & Zip-Bomb Guards (`I-146`, `I-147`)** | Log downloads capture GitHub `302 Location` via `http.ErrUseLastResponse`, validate the target against explicit CDN/blob allowlists and `dialControl` SSRF rules, fetch without `Authorization`/`Cookie`/API-key headers, enforce zip entry/ratio/uncompressed byte bounds, and scrub secret patterns before response. |
| **A-16** | **Typed `workflow_dispatch` YAML Validation (`AP-06`, `DC-100`)** | Dispatch validates workflow `active` state, `on.workflow_dispatch` trigger presence, unknown/required inputs, and `choice`/`boolean`/`number` syntax via typed `yaml.Node` decoding (`gopkg.in/yaml.v3`) before invoking GitHub. |
| **A-17** | **Action Ledger & Unknown-Outcome Confirmation (`H-80`, `AP-43`)** | Every `5.F` `POST` reserves `operation_ledger` before the GitHub call, maps pre-effect errors to `failed`, escalates `ErrOutcomeUnknown` to `pending_confirmation` (`202`), correlates `ci_runs` via `external_id_map`, and appends audit events in `source_control_outbox`. |

---

## 2. Parameter Decisions (`H-06`, `I-19a`) — Non-Provisional Sources

All `source_control_integration` tunables in `config/default.yaml` and `integrations.yml` are resolved by this ADR (zero `provisional` values):

| Parameter Key | Value | Formula | Rationale |
|---|---|---|---|
| `verify_timeout_seconds` | `10` | `M-42` | Covers TLS + GitHub `/user` or `/app` token exchange + bounded retries. |
| `commit_timeout_seconds` | `15` | `M-42` | Matches platform `timeout.request` ceiling (`15s`) for multi-step ref/content/PR writes. |
| `ci_timeout_seconds` | `15` | `M-42` | Matches platform `timeout.request` ceiling for workflow dispatch and status polling. |
| `timeout.connect` | `200ms` | `M-42` | Public/enterprise GitHub TLS TCP connect ceiling (`integration-policy.yml`). |
| `max_connections_per_tenant` | `25` | `M-76` | Prevents credential/connection sprawl per tenant while supporting multi-org setups. |
| `max_repositories_per_connection` | `500` | `M-76` | Bounds single-connection sync and webhook fan-out within pagination budgets. |
| `max_ci_bindings_per_repository` | `20` | `M-76` | Caps per-repo workflow bindings to bound reconciliation queries. |
| `max_list_limit` | `100` | `M-76` | Matches platform API `api.page.max_limit` (`100`). |
| `webhook_max_body_bytes` | `1048576` | `M-76` | 1 MiB webhook payload limit (matches GitHub event payload ceiling for Phase 1–2). |
| `webhook_replay_window_seconds` | `300` | `M-112` | 5-minute replay tolerance window (`I-51`). |
| `webhook_secret_overlap_seconds` | `3600` | `M-112` | 1-hour dual-secret rotation grace window (`I-51`). |
| `webhook_rate_per_minute` | `600` | `M-76` | 10 req/s sustained per connection before `429` backpressure. |
| `webhook_deadline_seconds` | `5` | `M-112` | Ensures webhook ack completes well within GitHub's 10s delivery timeout. |
| `inbox_retention_days` | `14` | `M-107` | Retains processed webhook deliveries for 14 days for replay/audit investigation. |
| `relay_interval_seconds` | `5` | `M-110` | Matches platform outbox relay cadence (`secrets-management` / `platform-audit-trail`). |
| `relay_batch_size` | `100` | `M-110` | Bounds relay transaction size per tick. |
| `outbox_retention_days` | `7` | `M-107` | Matches platform 7-day published outbox retention. |
| `ci_poll_interval_seconds` | `30` | `M-110` | Fallback reconciliation interval when CI webhooks are delayed or missed. |
| `ci_poll_batch_size` | `50` | `M-110` | Bounds open CI runs polled per reconciliation tick. |
| `retry_max_attempts` | `3` | `M-55` | Harmonized platform ceiling (`R-01`: max 3 attempts). |
| `retry_base_backoff_millis` | `200` | `M-56` | Exponential base backoff (`200ms`, `400ms`, `800ms`) within request deadline. |
| `retry_max_backoff_seconds` | `5` | `M-56` | Caps single retry sleep inside 15s request budgets. |
| `max_retry_after_seconds` | `15` | `M-56` | Caps honoured `Retry-After` sleep so worker/handler slots are never pinned indefinitely. |
| `retry.budget_ratio` | `0.10` | `M-58` | 10% retry budget ratio across outbound GitHub calls. |
| `max_response_bytes` | `4194304` | `M-76` | 4 MiB response cap (`I-147`) preventing memory exhaustion on large diffs/lists. |
| `max_diff_bytes` | `1048576` | `M-76` | 1 MiB commit diff ceiling (`I-147`) bounding raw patch payload reads. |
| `max_log_bytes` | `2097152` | `M-76` | 2 MiB single-job or single-entry log ceiling (`I-147`) before secret scrubbing. |
| `max_log_archive_bytes` | `8388608` | `M-76` | 8 MiB compressed workflow-run log zip download cap (`I-147`). |
| `max_log_archive_entries` | `256` | `M-76` | Caps zip entries extracted from workflow log archives (`I-147` zip-bomb guard). |
| `max_log_uncompressed_bytes` | `16777216` | `M-76` | 16 MiB total uncompressed log extraction ceiling across zip entries (`I-147`). |
| `log_download_allowed_hosts` | `pipelines.actions.githubusercontent.com,objects.githubusercontent.com,.actions.githubusercontent.com,.blob.core.windows.net` | `M-76` | Explicit CDN/Azure Blob host allowlist for unauthenticated `302` workflow log downloads (`I-146`). |
| `requests_per_second` | `20` | `M-76` | Protects GitHub secondary rate limits (`5000 req/hr` installation ceiling). |
| `slo.success` | `0.999` | `M-10` | Outbound GitHub and webhook ingestion availability target. |
| `slo.latency` | `1500ms` | `M-29` | p95 GitHub explorer / connection verification target latency. |
| `protected_branches` | `main,master` | `M-10` | Baseline protected branch names enforced even before repo-level overrides. |
| `change_branch_prefix` | `idp/change-` | `M-10` | Deterministic non-protected branch prefix for PR-only deploys. |
| `local_workspace_root` | `/tmp/idp-git-workspaces` | `M-76` | Ephemeral workspace base path on the dedicated `local-git-worker` pod (`emptyDir`). |
| `max_workspace_bytes` | `536870912` | `M-76` | 512 MiB per-workspace disk quota enforced by `gitexec` before/after clone and pull. |
| `local_job_timeout_seconds` | `120` | `M-42` | Hard execution deadline per asynchronous `execution_jobs` worker invocation. |
| `local_log_max_bytes` | `1048576` | `M-76` | 1 MiB ceiling across scrubbed `execution_logs` chunks per local Git job. |
| `local_git_poll_interval_seconds` | `5` | `M-110` | Polling cadence for claiming queued local Git jobs and reaping stale `RUNNING` jobs. |
| `local_git_poll_batch_size` | `10` | `M-110` | Maximum queued or stale `execution_jobs` claimed per worker tick. |

---

## 3. Webhook Signature & Timestamp Tolerance Strategy (`I-51`)

1. **Raw-Body Verification Before Parsing:** `POST /webhooks/github/v1` reads bounded raw bytes (`<= webhook_max_body_bytes`) and validates `X-Hub-Signature-256` (`sha256=<hex>`) with `hmac.Equal` BEFORE `json.Unmarshal`.
2. **Dual-Secret Overlap:** Secret verification checks the active `webhook_secret_ref` and, if `now < secret_rotated_at + webhook_secret_overlap_seconds`, also checks `prev_secret_ref`. Failure returns `401 SCI_WEBHOOK_UNAUTHORIZED` without revealing which check failed.
3. **Fail-Closed Timestamp Tolerance & Replay Deduplication:**
   - Because GitHub `X-Hub-Signature-256` does not natively sign a timestamp, ingress requires a gateway/signed timestamp header (`X-GitHub-Hook-Timestamp`, `X-Webhook-Timestamp`, or `X-Signature-Timestamp`). Unsigned HTTP `Date` headers are NEVER trusted; missing, invalid, or skewed (> `webhook_replay_window_seconds` = `300s`) timestamps fail closed with `401 SCI_WEBHOOK_UNAUTHORIZED`.
   - `X-GitHub-Delivery` is enforced unique per `(tenant_id, connection_id, delivery_id)` in `source_control_integration.webhook_inbox`; duplicate deliveries return `200` idempotently, and async processing runs in `WebhookInboxLifecycle`.

---

## 4. Self-Hosted Egress Policy (`I-56`, `I-84`)

1. **Scheme & Host Allow-List:** Only `https://` URLs with no userinfo, query string, or fragment are accepted (`allow_insecure_loopback: true` is permitted solely in local dev/test). Allowed hosts = catalogue `cloud_hosts` (`api.github.com`) unioned with per-tenant `tenant_allowed_hosts` (GitHub Enterprise Server hosts).
2. **DNS Resolution + Dial-Time IP Pinning:** `NetworkGuard` resolves DNS before registration and `SafeClient` enforces a custom `net.Dialer.Control` callback at TCP connect time so DNS rebinding into RFC1918 (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`), loopback (`127.0.0.0/8`, `::1`), link-local (`169.254.0.0/16`, `fe80::/10`), CGNAT (`100.64.0.0/10`), multicast, or unspecified addresses is refused at the socket layer.
3. **No Cross-Host Redirects (`I-146`) & Private CA Pinning:** Outbound clients set `BlockRedirects: true` and `Proxy: nil`. Self-hosted GitHub Enterprise Server instances using private CAs supply `ca_bundle_ref` (stored in `secrets-management`); `InsecureSkipVerify` is never used.

---

## 5. Offboarding (`I-178`) & Step Ownership (`H-20`)

- **Offboarding (`I-178`):**
  1. Revoking a connection (`POST .../revoke` or `DELETE .../connections/{id}`) transitions `connections.state` to terminal `REVOKED`, cancels all non-terminal `ci_runs` for that connection, and emits `connection_state_changed` via `source_control_outbox`.
  2. Deleting a repository (`DELETE .../repositories/{id}`) transitions `repositories.state` to terminal `REMOVED`, sets `deleted_at = NOW()`, deletes the upstream GitHub webhook best-effort (ignoring already-gone `404`), and emits `repository_state_changed` via `source_control_outbox`.
  3. Secrets remain managed and revocable in `secrets-management`; no plaintext credential ever lives in `source_control_integration`.
- **Step Ownership (`H-20`):**
  - `source-control-integration` owns VCS connections, repositories, CI bindings/runs, operation ledger, webhook inbox, and `source_control_outbox`.
  - Orchestration workflows (`deployment-orchestrator`, `environment-management`, `gitops-reconciliation`) own their process state and call `source-control-integration` exclusively through `index.go` / `src/app/bridges/`.
