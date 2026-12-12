# Integration Contract v1.1 compliance review (READ-ONLY)

Repo: /home/btpl-lap-22/live/System-Architect/internal-developer-platform (branch feat/secrets-management-api-local-dev, HEAD c29cf28)
Contract: /home/btpl-lap-22/live/System-Architect/llm-obs-policies/rules/contracts/v1.0-integration-contract.md (read in full)
Rule list: /tmp/claude-1000/s/876443413593/scratchpad/rules-integration.md (143 rules: 142 numbered + XVI.7; 68 non-waivable)
Method: read/grep only; no go command run; no repo file edited. config.go/compose.go were being edited concurrently by someone else during the review (line numbers shifted between two reads of config.go), so line numbers may drift.

Severity key: S1 per contract examples (missing signature verification, cross-tenant path, leaked secret, unprotected stateful deletion) plus I-152 (failed compensation on access flows, named S1 in the contract). NW = non-waivable rule. Everything else merge-blocking is S2; S3 = tracked.

Paths below are relative to internal-developer-platform/.

======================================================================
## A. S1 VIOLATIONS (release blocked)
======================================================================

### S1-1  I-51 (NW)  incident-management webhook has no signature and no signed timestamp
- File: src/features/incident-management/internal/api/rest/v1/incident-management.rest.handler.go:126-134 ; service/incident-management.service.go:56-68 ; context.yml `deviations: - rule: I-51`
- Evidence: handler reads `Authorization: Bearer <token>`, `Authenticate()` compares SHA-256(token) to configured digests, then body is read (`io.ReadAll(http.MaxBytesReader(...))`). No HMAC over raw body, no timestamp, no replay window, no `webhook.timestamp_tolerance`. context.yml records: "Alertmanager cannot sign payloads or send a signed timestamp; a per-tenant bearer credential is verified instead".
- Why a violation: I-51 requires signature over raw bytes + signed timestamp tolerance, and is on the non-waivable list (Part 0.5 r3). A `deviations:` entry is not a waiver (no waiver id, no tracking issue, no two-owner approval, no expiry) and could not suspend I-51 anyway. Captured bearer token is replayable forever; combined with hash(body) dedup (see S2-3) a replay after the dedup window creates fresh deliveries.
- Required fix: terminate Alertmanager through a signing front (gateway/sidecar that adds HMAC + timestamp over raw bytes with 2 active secrets), or mTLS plus a signed-timestamp header added by the gateway; implement raw-body HMAC verify + `webhook.timestamp_tolerance` in the handler; remove the I-51 deviation entry; add tests (bad signature 401, stale timestamp rejected, duplicate -> single processing, storage failure -> 5xx).

### S1-2  I-152 (NW, S1 by contract text)  failed lease revocation ends in `orphaned` with only a log line
- File: src/features/secrets-management/internal/service/secrets-management.revoke.service.go:61-73 (outcome), :89-99 (finishRevocation)
- Evidence: after `MaxRevokeAttempts` the lease goes `orphaned`, `DueAt=nil`; the only operator signal is `instrument.Log(... "lease orphaned: ephemeral account needs operator removal")` and an audit outbox event that is never published (see S2-1). No manual-resolution item, no owner, no alert, no page.
- Why: I-152 / XV.7: a failed compensation creates a manual-resolution item with full context and owner; it is an S1 incident for access/provisioning flows. A live DB login role (with a SCRAM verifier) remains on a tenant database; it is bounded only by `VALID UNTIL` (best case = TTL).
- Required fix: manual-resolution queue/table (owner, context, tenant, target, username), alert on `lease_orphaned`, retry-with-backoff visible to ops, runbook entry; test "failing compensation creates a manual item".

### S1-3  I-84/I-56/I-66-adjacent cross-tenant/SSRF path  tenant-supplied DB DSN reaches arbitrary network address that merely string-matches an allow-list
- File: src/features/secrets-management/internal/domain/rules/secrets-management.rules.go:56-62 (CheckTargetHost) ; adapters/secrets-management.postgres.database.adapter.go:61-95,109-123 (parseDSN/with)
- Evidence: `CheckTargetHost` does `strings.EqualFold` against `allowed_database_hosts` on the hostname string only; no DNS resolution, no block of private/loopback/link-local/metadata ranges, no pinning of the resolved IP (lib/pq resolves again at connect: DNS-rebinding window). Loopback is explicitly permitted for sslmode=disable (parseDSN:74). Empty allow-list correctly refuses everything (good deny-by-default), which is the only mitigation.
- Why: Part VIII.5 / I-84 require SSRF protection (Part V.7: block private/loopback/link-local/metadata after DNS resolution, pin resolved address) for outbound requests to URLs that come from data (here tenant-supplied connection secret). I-56 is non-waivable. Rated S1 because the data path crosses tenants' network trust and carries the admin credential to wherever the name resolves; downgrade to S2 only if the operator-owned allow-list is documented as the sole control and hosts are literal IPs.
- Required fix: resolve at validation AND at dial time, reject non-public ranges unless the allow-list entry is an explicit literal opted-in internal CIDR, dial the pinned IP (custom `pq` dialer), keep sslmode>=verify-ca (see S2-9).

(Not S1 but borderline: S2-17 devKMS keyed on environment-name string.)

======================================================================
## B. S2 / NON-WAIVABLE (merge blocked)
======================================================================

### Cross-cutting / wiring

S2-1  I-85 (NW)  Audit records never reach a retained append-only sink; platform-audit-trail has no producer
- src/app/compose.go:145-148: `secretsmanagement.ModuleDeps{... KMS, RBAC, Idempotency, Config}` passes NO `Publisher`; secrets-management.module.go:56 only starts the outbox relay `if deps.Publisher != nil`, and no `EventPublisher` adapter exists (context.yml ports: `event-publisher adapters: []`). Result: secrets audit events (secret_accessed, lease_issued, lease_orphaned...) accumulate in `secrets_outbox`, are never relayed, and `PrunePublished` (only called by the relay) never runs -> unbounded growth.
- src/features/platform-audit-trail/context.yml: `events.consumes: []`; `Recorder()` (platform-audit-trail.module.go:82) has zero callers (grep over src: only compose.go imports the feature). WORM port has only a `memory` adapter (context.yml ports `worm-anchor adapters: [memory]`) and no caller. No feature records into the trail.
- incident-management: no audit emission at all (grep "audit" in the feature's Go files: no matches) although it pages vendors and changes incident state (ack/resolve).
- Fix: wire a publisher/recorder bridge (secrets outbox -> platform-audit-trail Recorder in one tx or via relay), add outbox + audit for incident-management pages/ack/resolve, durable WORM adapter or declared retention sink with compliance retention (hot_retention_days: 90 is the only retention).

S2-2  I-11 / I-130 / I-131 / 0.5-r2  Registry and code disagree; undeclared integrations in code
- centralized-observability: ZERO registry entries although the feature calls Loki and Tempo over HTTP (adapters/centralized-observability.loki.logstore.adapter.go:58-71, tempo adapter) and deploys an OTel agent/gateway/Loki/Tempo/Prometheus plane. context.yml has no `integrations:` key.
- secrets-management: context.yml:123 lists `secrets-management-postgres` and `secrets-management-gcp-kms`; integrations.yml has only `secrets-management-target-postgres` (:2371). No entry for its own Postgres store (peer features have one, e.g. platform-audit-trail-postgres :783) and none for KMS (the keywrap adapter, `src/infra/clients/kms/gcp_kms_client.go`). In compose.go:118-124 only `devKMS()` is wired, so in production KMS is nil and every seal/open fails closed: the `gcp-kms` integration is declared in context.yml but neither registered nor wired.
- incident-management: context.yml lists 3 integrations (alertmanager, pagerduty, opsgenie) - exist - but no entry for its Postgres store; status is `proposed` (integrations.yml:2315,2333,2353) while the module is built in compose.go:149 and its worker runs in production (Part 0.5 r7: no production traffic before launch checklist).
- platform-audit-trail: one entry (postgres); no entry for the WORM anchor port (memory only) fine for now.
- Fix: add entries (class runtime-infra/outbound-third-party as appropriate) for: centralized-observability-loki, -tempo, (-prometheus, otlp), secrets-management-postgres, secrets-management-gcp-kms, incident-management-postgres; reconcile context.yml `integrations:` lists with the registry; run the `check` command.

S2-3  I-50 / I-52 / I-42  incident-management inbox key and unknown-value handling
- migration 20261212130000...up.sql:34-44: `webhook_inbox` PK `(tenant_id, id)` where id = SHA-256(body) (service.go:76 `contracts.Hash(string(body))`); not `unique(tenant, vendor, vendor_event_id)`; redelivery after `dedup_window` is re-accepted (`SaveDelivery(ctx, delivery, now.Add(-DedupWindow))`).
- schema.go:36-38 `validAlert`: any `status` other than firing/resolved makes the whole delivery `ErrInvalid` (400) - contradicts I-52 ("unknown event types stored and acknowledged 2xx, counted, ignored") and I-42 (unknown -> declared `unknown` state, never dropped); a new Alertmanager status would make the vendor see failures.
- No DLQ and no owner alert after `max_inbox_attempts` (inbox row just stays pending; lifecycle worker.lifecycle.go only logs). I-50 step 9 requires DLQ + owner alert.
- Fix as stated; add inbox depth/age metric (I-54).

S2-4  I-143 (NW)  Duplicate incidents prevented by an application advisory lock, not a constraint
- migration :83-85 `idx_incidents_open_fingerprint` is a non-unique partial index; correlation.service.go header: "processed in fingerprint order under an advisory lock, so concurrent workers cannot open twins".
- Fix: partial UNIQUE index on `(tenant_id, fingerprint) WHERE state <> 'resolved'` and handle conflict by resolving to the existing row.

S2-5  I-150 (NW)  No fencing token on externally visible effects
- incident-management escalation.service.go:28 uses `ClaimDue(... now.Add(PageLease) ...)` (time lease) then calls PagerDuty/Opsgenie; secrets-management lease sweeper uses `db.NewExclusive` advisory lock then `DROP ROLE` on the target DB (revoke.service.go:79-86, provisioner). Neither passes/validates a monotonic epoch. Mitigated by idempotent keys/state machines, but I-150 says leases alone do not prevent split brain.
- Fix: lease epoch column checked in the same statement that records the effect, passed on every effect.

S2-6  I-83 (NW) / I-131  Secrets for incident-management not from the secret manager, no rotation interval
- src/infra/config/config.go (INCIDENT_WEBHOOK_TOKENS, INCIDENT_PAGER_TARGETS env bindings, ~line 631-632) and compose.go:151 pass comma-joined `tenant:token` / `tenant:name:provider:routingKey` strings straight from env. Registry entries (integrations.yml:2325,2344,2364) list `secrets: ["incident-management/webhook-tokens"]` etc. but no owner, no `secret.rotation_interval`, no rotation procedure; per-tenant vendor routing keys live in one global process config (also an I-156 smell: resolved from process config rather than a tenant-scoped secret store).
- Rotation: multiple webhook tokens are supported (good) but no procedure/interval.
- Fix: read from secrets-management (kernel `Secrets` capability) per tenant; declare rotation interval/overlap in registry+policy.

S2-7  I-158 (NW)  Idempotency key without tenant
- integrations.yml:2389 secrets-management-target-postgres `idempotency: "username:{lease}"`. (Lease row unique is `(tenant_id, issued_by, request_key)` in migration 20261212120000...:63, which does include tenant - code OK, registry template wrong.) incident-management pager key is a hash that includes tenant (OK). audit key `audit:{tenant}:{event_id}` OK.
- Fix: registry template `{tenant}:{lease}`; verify provisioner usernames unique globally (leases_username_uk is global - OK).

S2-8  I-141 / I-142 (NW)  platform-audit-trail event schema
- src/api/contracts/asyncapi/platform-audit-trail/v1/audit.recorded.json: `"occurred_at_ns": { "type": "integer" }` - epoch nanoseconds are ~1.7e18 > 2^53 (I-142: strings in JSON) and not RFC 3339 with offset (I-141).
- Also `http_code`/`latency_ms` ints are fine.
- Fix: `occurred_at` (date-time) plus string ns if needed; version bump v2 with dual publish (X-07) since v1 is published.

S2-9  I-84 / I-80  Target-DB TLS does not authenticate the server; admin identity unconstrained
- postgres.database.adapter.go:49-50,74: rejects only `disable|allow|prefer` (non-loopback); `require` (and the empty default, which lib/pq treats as `require`) encrypts without verifying the certificate -> active MITM captures the tenant admin DSN password and every issued lease password. `sslrootcert` is not an allowed DSN option (dsnOptions = sslmode, connect_timeout), so private-CA verify-full is impossible.
- Registry identity (integrations.yml:2383) "tenant-supplied admin role read from a connection secret": no exact scopes (I-82), no check that the admin role is limited to CREATEROLE (a superuser DSN is accepted; `DROP OWNED`/`REASSIGN OWNED` run with it).
- Fix: require verify-ca/verify-full, allow per-connection CA bundle reference, validate admin role privileges at CreateDatabaseRole, document minimal grants in registry.

S2-10  I-15 / I-172  Kill switches missing or not runtime
- incident-management: none (registry entries have no `kill_switch`; no flag in default.yaml/config.go).
- secrets-management-target-postgres: kill switch = "empty secrets_management.allowed_database_hosts" (:2391) - a config/env value read at startup (compose.go:126-142), needs restart/deploy; no local-fallback semantics.
- platform-audit-trail: `enable_platform_audit_trail_store` read at BuildModule time; default.yaml:534 itself says "restart to apply".
- centralized-observability: none.
- Fix: runtime-readable flag (local fallback file) checked per call.

S2-11  I-19a  Parameters without sources / provisional values / wrong sources
- context.yml tunables of incident-management ("others provisional, owner confirmation pending") and secrets-management ("others provisional, owner confirmation pending"), config/default.yaml:537 ("Values are provisional until the owner confirms them"), integrations.yml:2388 `source: "provisional: owner confirmation pending"` (timeout.request 10s). Per Part 0.6 a value without a source is missing; agents must stop and ask.
- Wrong/weak sources: platform-audit-trail-postgres (:800-802) cites "decision: integration-policy.yml" for `timeout.request 2s`, `slo.success 0.9999`, `slo.latency 50ms` but integration-policy.yml declares `timeout.request 15s` and `slo.success 0.999` (other values) - the cited document does not contain the claimed values; source must be an ADR link with owner and date.
- integration-policy.yml:9-12 `source` points to `llm-obs-policies/rules/folder-structure/integration-contract-v1.0.md#part-05` which does not exist (actual: rules/contracts/v1.0-integration-contract.md); header says contract v1.0 vs 1.1.0.
- Missing policy parameters referenced by the contract: vendor.sunset_alert_lead_time, deprecation.zero_usage_period, deprecation.min_support_window, data.destructive_change_buffer, certificate.expiry_alert_lead_times, clock.max_drift, review.permission_interval, registry.retired_retention, secret.rotation_interval/overlap (registry), cache.last_known_good_max_age, inbox.retention/dlq.retention, broker.max_message_bytes, k8s.max_object_bytes.
- Contract/policy mismatch: centralized-observability contracts/types.go:26 `MaxResponseBytes = 16 << 20` vs integration-policy.yml `transport.max_response_bytes: 4194304` (4 MiB, "I-147 ... telemetry response cap").
- Hardcoded defaults in code instead of declared params: incident `defaultPagerTimeout = 5 * time.Second`, `defaultPagerDutyEventsURL`, etc. in contracts/incident-management.types.go:82,174-175; observability `DefaultTimeout = 5s`, `DefaultMaxLookback = 7d` (types.go:22-23). There is no `incident_management:` or observability URL block in config/default.yaml.

S2-12  I-130  Registry entries incomplete / schema-invalid (every non-postgres entry)
- incident-management-alertmanager (integrations.yml:2313-2329): `class: webhook` (not in enum), `channel: notify` (enum ask|tell|share|reconcile), `data_classes_received` (schema key is data_classes_sent / inbound fields endpoint, signature_scheme, secret_versions, timestamp_tolerance, inbox_table, fetch_before_process all missing), no `parameters`, no `kill_switch`, no `exit_plan`, no `has_external_state`, no `vendor` block.
- incident-management-pagerduty/opsgenie (:2331-2369): `class: saas` (not in enum), `degradation: retry-then-escalate` (not in enum fail-closed|fail-open|serve-stale|queue|disable), no timeout/retry/limits/slo params, no `vendor` (api_version, sdk_version, sla, status_page, dpa_ref, maintenance_windows, sunset_dates), no `kill_switch`, no `exit_plan`, no `idempotency` conformance, no `data_region`, no `identity`/scopes, `has_external_state` missing (pages are external state). `user_effect` missing.
- secrets-management-target-postgres (:2371-2393): `parameters` has only timeout.request (no connect timeout, retry budget, limits, slo, rpo/rto), no `data_region`, no `exit_plan`, no `user_effect`; `egress_hosts: ["secrets_management.allowed_database_hosts"]` is a config key not exact hosts (I-130 "exact hosts"; 0.5 r2 deny-by-default).
- platform-audit-trail-postgres (:783-808): missing timeout.connect, retry.*, limits.*, rpo/rto, data_region, user_effect; `runbook` points at `docs/exit/platform-integrations.md#data` (an exit doc, not a runbook).
- Generated artifacts absent: deploy/egress/, deploy/secrets/, deploy/alerts/ do not exist (XIII.2a, I-84, I-120) - no egress allow-list, secret bindings, SLO alerts generated from the registry.

S2-13  I-123 / I-48  Runbooks and exit plans
- No docs/runbooks/{integration-id}.md for any of the 5 features' integrations (only deployment-orchestrator.deploy-workload.md, environment-management.md exist). Registry `runbook:` fields point to docs/features/*/failure-cases.md or overview.md; they do not cover kill switch, credential rotation, vendor contact, DLQ/inbox replay.
- docs/exit/platform-integrations.md has no section for incident-management, secrets-management target DB / KMS, centralized-observability (grep for those names returns only an unrelated telemetry bullet); incident-management and secrets-management entries have no `exit_plan` field.

S2-14  I-02 / I-124 / I-189  No CODEOWNERS
- `git ls-files | grep -i codeowners` returns nothing; registry owner_team "@platform-core" cannot be matched to CODEOWNERS; no automated owner-team existence check.

S2-15  I-111 / I-110  No maintained fake for incident pager port; observability has no fakes/conformance
- incident-management context.yml ports: `pager adapters: [http]`; tests use an inline `imtPager` (tests/incident_management_events_handler_test.go:40), not a maintained fake passing a conformance suite; port-conformance test exists only for the repository.
- centralized-observability: no fake LogStore/TraceStore, no port-conformance test (tests dir: rules, integration, dlp, architecture only).

S2-16  I-91 / I-110  Missing failure-injection tests for starred cases
- incident-management (pager timeout, 429, credential error, conn refused, duplicate delivery): none found; no webhook signature/stale/duplicate/storage-failure tests (the only fault-related match is in repository_conformance).
- secrets-management: no failure-injection test around the provisioner (timeout, conn refused, credential rejected, target slow); one grep hit in lease/integration tests only.
- centralized-observability: no 429/timeout/oversize tests.
- platform-audit-trail: has failure_injection_test.go (good).

S2-17  I-47 / I-173  Dev KMS selected by environment-name denylist
- compose.go:119-124: `devKMS` returns the in-process dev key client unless `Environment` equals "production" (EqualFold). Any other label ("prod", "live", "staging") with SECRETS_DEV_KMS_KEY set seals every tenant's DEKs under a locally held key. Contract: production creds only in production secret stores; deny by default. Also I-173: DEK cache lifetime / KMS-outage behaviour not declared in registry (no KMS entry at all).
- Fix: allow-list of non-prod environments instead of deny-list of "production"; refuse start otherwise.

S2-18  I-42 / I-44 / I-13  Vendor error mapping, limiter, throttling
- incident pager adapter (incident-management.http.pager.adapter.go:91-93): any status >= 300 -> `ErrPagerFailed`; no distinction of 429 (throttled/Retry-After), 401/403 (credential: page owner, no loop), 4xx invalid, 5xx unavailable; no client-side limiter, no per-tenant fair share (I-157 NW), no quota/cost metrics; retry cadence is constant `page_retry_delay: 30s` for `page_max_attempts: 3` without jitter or budget (I-14 NW requires backoff, jitter and budget; no `retry.budget_ratio` declared).
- centralized-observability Loki/Tempo adapter decodeResponse (loki adapter :73-79): 404 -> not_found; every other non-200 -> `unavailable` with the HTTP status in the message; 429 is not `throttled`, 4xx not `invalid`; one shared `http.Client` for both stores and no bulkhead/limiter/breaker (I-92); no response-size error (LimitReader truncation surfaces as a decode error).
- secrets target Postgres: single `ErrUpstream` with SQLSTATE; no throttled/credential kinds; no limiter on a tenant's own DB (acceptable) but no per-lease-issue concurrency cap.

S2-19  I-75 / I-154  Retention of personal data copies
- incident_management.webhook_inbox.body (`data_class: personal`, context.yml persistence `erasure: none`) has no purge/retention query (queries file: only insert/select/mark; no DELETE) and no `inbox.retention` parameter; audit-trail stores ingress IP/user agent (personal) append-only with `erasure: crypto-shredding` declared but no key/shredding implementation or legal-hold registry (XVI.7).

S2-20  I-45 / I-53 / I-54  incident-management inbound lifecycle gaps
- No polling/reconciliation fallback for lost Alertmanager webhooks (class 4 "webhook only" - Alertmanager re-fires, but no reconcile job declared); no inbox depth/age metric found; `async_completion` block absent from registry.

S2-21  Wiring defect: incident-management routes are not mounted
- src/app/compose.go RegisterAPIRoutes (lines ~246-267) calls RegisterRoutes for secrets, audit, rbac, ... but never `s.IncidentModule.RegisterRoutes(mux)`; `Registry.Routes()` (src/app/modules.go:32-36) is not used to mount. Result: `/webhooks/alertmanager/v1`, `/api/v1/incidents*` are unreachable although the worker lifecycle runs and `endpoints.yaml` declares them. Contract relevance: I-11/I-130 code<->registry consistency and A.2 "registry matches code"; also the webhook endpoint when mounted must be isolated from user API (I-51: own rate limits, own auth path) - router.go:66 uses the shared mux without any rate-limit wrapper visible.
- Likewise centralized-observability is not referenced anywhere outside its own package (grep): module never built or mounted; its config (LokiURL, TempoURL, Timeout, MaxLookback) has no field in config.go/default.yaml. context.yml says `status: in-development` (acceptable), but the registry/launch gates still apply before any traffic.

S2-22  I-185 / I-84 / I-183  Telemetry plane manifests (deploy/k8s/base/observability)
- No NetworkPolicy anywhere under deploy/k8s (grep): Loki/Tempo/Prometheus/OTel gateway have no ingress/egress policy; Loki (`loki/deployment.yaml`) and Tempo run unauthenticated, single-tenant, with tenant separation enforced only by the application adding `tenant_id` to the LogQL selector (queries.go:27-35) - control-plane tenant isolation required by I-66 is absent. The node agent exposes OTLP on `hostPort: 4317/4318` on every node (otel-agent.yaml:~63-66) with no auth, so any pod can write logs/traces under any `tenant_id` label (log forgery / cross-tenant poisoning). This agent also runs `runAsUser: 0` (documented), `tolerations: operator: Exists`.
- Images pinned by tag only (`grafana/loki:3.1.1`, `grafana/tempo:2.6.0`, `otel/opentelemetry-collector-contrib:0.108.0`) - I-183 requires version AND checksum; no digests.
- No ownership labels (`managed-by`, `owner-feature`, `tenant`: I-62) - only `app.kubernetes.io/name` and part-of.
- Loki/Tempo/collector use emptyDir (collector `emptyDir: {}`; no PVC), replicas 1, tempo `block_retention: 1h`: telemetry loss on restart; for stateful stores I-63 deletion protection/PVC absent (at least declare as non-durable in registry).
- Redaction (redaction.yaml) is in place for logs and traces (good for I-185); no export-failure test found for "export failure never blocks requests".

S2-23  I-05 / I-43 / I-150  secrets-management Create/Extend/Revoke unknown outcome
- `Create` timeout/connection loss: error returned, lease row stays `issuing`, sweeper drops after `issue_timeout` (revoke.service.go queueRevocation handles `issuing`) - this is acceptable resolution-by-lookup for role creation (no duplicate). OK (see compliant list). However `Extend` (renew) failure after partial effect: `extendUpstream` then `commitRenewal` - if commit fails after upstream success, DB role validity > lease.ExpiresAt, bounded by version check; no reconciliation of `valid until` vs lease (I-45/I-174 reconciliation of external state) - S3.

S2-24  I-174 / I-175  has_external_state: true but no reconciliation job
- secrets-management-target-postgres and platform-audit-trail-postgres declare `has_external_state: true`; no restore/failover reconciliation job or rpo/rto parameters (registry lacks `rpo`, `rto` for both). For secrets, a restored DB can forget leases whose target roles still exist (orphan roles with live logins). 

S2-25  I-178 / I-177 / I-179  Tenant lifecycle
- No tenant offboarding hook for secrets-management leases/target roles, incident-management pager targets/inbox, audit retention; unverifiable beyond absence (grep for offboard/suspend in the five features: none).

### source-control-integration docs (docs/features/source-control-integration/, design only)

SCI-1  I-51 (NW) (design)  overview.md section 6: webhook endpoint `POST /api/v1/webhooks/source-control/{provider}/{connectionId}` lives under the user API prefix and has no `/v{n}` webhook version segment; contract requires per-vendor versioned endpoint `/webhooks/{vendor}/v1` isolated from the user API (own rate limits, own auth path). Also "GitLab secret token X-Gitlab-Token" is a shared-secret header, not a signature over the raw body with a signed timestamp (GitLab provides neither signed timestamp nor body HMAC); the doc gives no compensating signing front -> same unresolved I-51 gap as S1-1 for the gitlab provider (and "Bitbucket/Gitea per catalogue" is unspecified). Required: gateway-signed scheme or reject providers that cannot meet I-51.
SCI-2  I-158 (NW)  overview.md section 4 / adr.md D5: idempotency key `(deployment id, step, content hash)` omits tenant id.
SCI-3  I-151 (NW)  section 4: protected branches "open PR/MR ... wait for merge via webhook" has no saga total/step deadline or escalation; waiting is unbounded.
SCI-4  I-45 / I-53  Merge/push completion arrives by webhook only; poll fallback is defined for CI runs (section 5) but not for PR merge state; no reconciliation job against the provider; no fetch-before-process for merge/push events that gate deployments (payload used as hint not stated).
SCI-5  I-56 (NW)  section 2 / F10: resolved-IP check and rebinding check present, but "pin the resolved address for the call" (V.7) is not stated; self-hosted tenant base URLs also conflict with deny-by-default egress (0.5 r2, I-84): no design for how tenant-registered hosts enter egress policy (registry cannot list them statically).
SCI-6  I-157 (NW)  F3: "client-side limiter prevents bursts" - no per-tenant fair share on shared provider quota (provider cloud accounts for `platform` imported connection are shared).
SCI-7  I-143 (NW)  Tables listed in adr.md Consequences lack an external-ID mapping table with unique `(integration, external_id)`/`(tenant, internal_id, integration)`; overview section 3 uniqueness is `(connection, owner/name)` which breaks on rename (F11); use immutable provider repo id.
SCI-8  I-43 / H-80  No operation ledger table in the planned tables (idempotency key stored with the operation before the call).
SCI-9  I-178 (NW)  F17 covers in-flight runs but not provider webhook deregistration, per-repo secret deletion in secrets-management, and proof per integration.
SCI-10 I-100 / I-16 / I-22 / I-103  adr.md D8 + Consequences: migrating environment-management's, gitops-reconciliation's and infrastructure-as-code's static git host clients onto the provider port, with "no silent fallback to static config once any connection exists" (behaviour tightening), is described as one change; no expand/migrate/contract phases, flag, shadow mode or rollback-safety statement. Also I-02: today integrations.yml has separate git clients (environment-management-git-host :1175, infrastructure-as-code-git-host :2217, automated-rollback-git-revert-bot :1705); the plan removes them but gives no ordering.
SCI-11 I-02 / I-61  overview section 7: "gitops binding" holds an Argo CD endpoint/token reference "defaulting to the cluster-local Argo CD service" - risks a second Argo CD client/owner (gitops-reconciliation-argocd :513 owns it); declare single owner or consume via port.
SCI-12 I-17  Deploy writes are synchronous ASK from deployment-orchestrator/environment-management/gitops (diagram "commit change ... S-->>D: sha+url"); no ASK justification and no kernel-capability/port+bridge named (Structure IV).
SCI-13 I-19a (design)  all values `provisional`, no sources: acceptable while Status PROPOSED; blocks merge of any code. I-06/I-90 degradation mode per integration, I-12 data classes/region/DPA (repository contents leave to vendor), I-47 sandbox accounts, I-114 game day, I-172 kill switch local fallback: not stated.
SCI-14 I-85 (dependency)  section 9 rule 6 relies on "transactional outbox into platform-audit-trail", which currently has no ingestion path (see S2-1).
Docs are otherwise aligned with: I-146 (no cross-host redirects), I-147 (size cap, F19), I-52 (inbox + 2xx), unknown events acked (section 6), I-50 rotation overlap (F8), I-43 unknown-outcome lookup (F2/D5), I-14 adapter-only retries (D6), I-83 reference-only credentials (D3), I-15 kill switch (F16), RLS tenant isolation.

======================================================================
## C. S3 / lower
======================================================================
S3-1  I-120 / I-121 / I-122  No dashboards, SLO burn alerts, standard `integration_*` metrics wiring verified for incident-management, secrets target DB, observability (registry has slo only on audit and slo-management entries); generated alert dir missing.
S3-2  I-12 / I-46  incident pager Summary contains alert title/service (`"[sev] service: title"`, escalation.service.go:62) - registry says data_classes_sent [internal]; context.yml classifies `body`/`detail` as personal. Confirm alert labels cannot carry personal data or redact.
S3-3  I-147  pager adapter does not drain/cap the response body (http.pager.adapter.go:86-94); harmless but not an explicit cap.
S3-4  I-149  `database.conn_max_lifetime: 5m` exists in policy, but `secret.rotation_overlap` is undeclared so the check cannot run.
S3-5  I-08  asyncapi lease_* / secret events: payload-only schemas (no envelope version/tenant/occurred_at fields in the JSON schema) - envelope assumed elsewhere; confirm against asyncapi v1.yaml. secrets events are `visibility: integration` with `retention: 7d`, no consumers registered anywhere (context.yml `consumes: []` in every feature) - an integration event with no registered consumer.
S3-6  I-124  `review_due` dates are set (2027-02-28/2027-03-12); no `review.permission_interval` parameter.
S3-7  I-104  flags: `enable_platform_audit_trail_store` has no owner/expiry (kill switches are exempt from expiry; fine) but no flag registry.
S3-8  XVI.7 legal hold registry for audit/incident copies not present.
S3-9  integrations.yml header comments say "Integration Contract 1.0"; contract is 1.1.0.

======================================================================
## D. RULES CHECKED AND FOUND COMPLIANT (with evidence)
======================================================================
(only for the features/areas I actually read; "n/a" = rule does not apply to that feature)

- I-146 (incident pager, observability Loki/Tempo, KMS client): `resilience.NewHTTPClient{BlockRedirects:true}` (http_client.go:36-45) used in pager adapter (:40), observability module (:36), gcp_kms_client (:76).
- I-04 (audit-trail postgres 2s: adapter.go:210 context.WithTimeout; secrets provisioner `context.WithTimeout(ctx, p.timeout)` :114; pager http.Client Timeout; Loki client Timeout) - timeouts present and bounded by caller ctx. Not verified: connect-timeout parameter declared.
- I-09 (no secrets in code): provisioner never stores password (lease.service.go header; password zeroized; scram verifier sent, adapter.go:154-186); no secret literal found in the reviewed files. Not a full secret scan.
- I-83 (secrets-management as secret manager): envelope encryption AAD binding tenant/path/version (kms.keywrap.adapter.go), no-store header on password response (lease.rest.handler.go:168,200); issue route deliberately not wrapped by response-caching idempotency middleware (router.go:63-64 region).
- I-05 / I-43 (secrets lease issue): unique `(tenant_id, issued_by, request_key)` (migration 20261212120000...:63) and generated username unique (leases_username_uk); lease row committed `issuing` before account creation; abandoned issue swept (revoke.service.go).
- I-151 (secrets issue saga): issue window `issue_timeout` + due_at (lease.service.go:119-125).
- I-05 (incident escalation): deterministic dedup key from tenant,incident,tier,target (escalation.service.go:60); pager providers called outside DB transactions (header + code).
- I-07 (incident webhook): size cap (`MaxBytesReader`), alert/label count and length bounds, NUL rejection (schema.go:21-50); unknown fields ignored (appropriate for inbound vendor payload, I-31/XV.1).
- I-51 partial: constant-time compare of digests (service.go:60), tenant derived from credential not body (handler/service), webhook path `/webhooks/alertmanager/v1` is per-vendor and versioned (constants EndpointAlertmanagerWebhook), credential checked before body parse. (Signature/timestamp still S1-1.)
- I-52 partial: 202 returned only after `SaveDelivery` commits (service.go:70-80); storage failure -> error path (5xx via problem()).
- I-156 (incident tenant derivation): tenant from verified credential, RLS policies per tenant on all three tables with FORCE ROW LEVEL SECURITY (migration :126-161); platform-audit-trail and secrets-management tables use tenant-scoped RLS (migrations present; not every policy read).
- I-85 partial (storage side): audit ledger append-only - UPDATE/DELETE/TRUNCATE triggers and INSERT-only grants (audit-trail migration 20261212100200...: lines 79-96), hash chain migration 100300, redaction rules present (feature rules); secrets audit rows written in the same transaction as state changes (lease.service.go: `s.audit` inside RunTenant). Delivery to sink fails (S2-1).
- I-100/I-103 mechanics: every migration reviewed has `.down.sql` marker and "BACKWARD_COMPATIBLE additive" header; no destructive change found in these five features' migrations (not every statement read).
- I-14 (placement): retries not found inside services; secrets-management KMS adapter header delegates retries to client (R-01). (Retry content in KMS client not read.)
- I-92 partial: per-call pools in provisioner are opened and closed per operation (adapter.go:116-120) so a slow tenant DB does not hold a shared pool; but no concurrency cap (S2-18).
- I-61/I-63 (platform-audit-trail, secrets, incident): no k8s writes in these features (n/a); observability manifests read-only config plane.
- I-33/I-08: OpenAPI contracts for the four features are versioned under /v1/ (openapi/{incident-management,secrets-management,platform-audit-trail,centralized-observability}/v1/openapi.yaml); `contracts/` at repo root is a symlink to src/api/contracts (diff -rq identical).
- I-141 (REST contracts): openapi timestamps are `format: date-time` (incident :456-566, secrets :1541,1652, audit :332,390, observability :19-20,87,108). (Audit async schema fails - S2-8.)
- I-142 (REST): no int64 formats found in the four openapi files by grep; ids are strings (`incidentId`, `publicId`). Not an exhaustive schema read.
- I-145 / I-144: n/a or not exercised for these adapters (pager ignores body; Loki JSON status mapped via status code only - Loki 200-with-error bodies not parsed: see Unverified).
- I-166 (no large payloads in k8s objects): secrets are in Postgres; observability ConfigMaps are config only.
- I-12 partial: pager egress body is an explicit allow-list map (adapter.go:54-71), not the entity.
- I-40 naming: incident `ports/incident-management.pager.port.go`, adapter `...http.pager.adapter.go` (vendor-agnostic http adapter selecting provider by target - contract wants `{f}.{vendor}.{capability}.adapter` per vendor: S3 deviation: PagerDuty and Opsgenie share one adapter file `HTTPPager`).
- I-34 / topology: no hard-coded hosts in incident/secrets/observability code; pager URLs have hard-coded vendor defaults (types.go:174-175) which match the registry egress hosts.
- I-10: spans present at handlers/services/adapters (`instrument.Span/HelperSpan/ClientSpan` usage) in all four features; continuity test not verified.
- I-15 partial: audit-trail kill switch exists (restart-bound).
- I-48 for platform-audit-trail-postgres: exit_plan field present.
- I-124: `owner_team`, `oncall`, `review_due` present on the three feature entries.

======================================================================
## E. RULES NOT VERIFIED (and why)
======================================================================
- I-20, I-22, I-23, I-100, I-102, I-103 (PR-level REVIEW rules): need PR text/template; none exists for uncommitted work.
- I-21, I-30, I-31, I-32, I-35, I-36: no kernel capability conformance or cross-package consumer contracts in these features (secrets exposes `Secrets` capability in context.yml; I did not open src/shared/kernel/capabilities/secrets conformance dir).
- I-62-I-66, I-162-I-167: infrastructure/IaC rules; the five features have no controllers/IaC; the observability k8s manifests were skimmed (grep for kind/replicas/labels/probes), not fully read; no admission webhooks/CRDs observed (I-163/I-164 n/a).
- I-93, I-94, I-95: no route deadline/budget declared anywhere for these features (counted as missing under I-94 in S2-12 by absence of `budget_on_path`); load-shedding code not searched in middleware.
- I-113, I-114 (game days), I-148 (cert expiry monitoring), I-159-I-161 (schedules/NTP), I-168, I-170, I-171 (probes/startup graph: health-checks module not read), I-176, I-180-I-182 (no broker in these features), I-186, I-187, I-188 (release evidence), I-186 load tests.
- I-144 (NFC/case rules for tenant/secret path identifiers): secrets `path` normalization rules not read (`normalize: trim` in context.yml only).
- I-145 for Loki/Tempo 200-with-error bodies: not checked.
- I-147 decompression limits: only size cap observed for Loki; Tempo adapter file not read in full.
- I-173 DEK cache lifetime and key-version retention: `src/infra/clients/kms/envelope_engine.go` not read.
- I-153 (poison parking) in secrets/audit relays: relay `RelayPending` bodies not read.
- I-157/I-158 for observability: tenant in cache keys - no caches seen.
- I-01 egress filters for secrets events, I-46 retention at vendors: n/a/unread.
- I-33 Deprecation/Sunset headers: no deprecated versions exist.
- I-54 metrics for inbox depth/age: searched feature code for inbox/depth metrics: none found (reported as gap S2-20/S3-1; I did not search src/infra/observability for generic gauges).
- RBAC enforcement details (I-81 user identity propagation): handlers take subject from `middleware.GetSubjectFromContext`; middleware chain (src/infra/middleware) not read, so I-81/I-80 only partially assessed.
- Tests: I inspected file names and a few greps, not test bodies, so "test exists" claims are by filename/keyword only.
- Whole-file reads NOT done: config/default.yaml (only the audit and secrets blocks via grep), src/infra/config/config.go (only struct sections ~445-534 and grep hits), src/app/compose.go lines 90-285 only, all *.go of platform-audit-trail service/adapters/rules, secrets read/write services, secrets postgres repository adapter, memory adapters, incident repository adapter, tempo adapter, openapi/asyncapi bodies beyond greps and the two JSON schemas shown, SQL migrations other than incident schema, audit append-only (partial) and the lease migration (grep only), deploy/k8s overlays, docs/features/*/{adr,overview,diagrams,failure-cases}.md for the four implemented features (docs for source-control-integration fully read).
