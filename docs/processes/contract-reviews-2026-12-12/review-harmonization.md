# Harmonization Contract v1.0 compliance review (read-only)
Contract read in full (lines 1-2820). Rule list: /tmp/claude-1000/s/876443413593/scratchpad/rules-harmonization.md
Scope: internal-developer-platform features incident-management, secrets-management (incl. Phase 1 leases), platform-audit-trail, centralized-observability, plus docs/features/source-control-integration (docs only), plus package-level files (.package-meta.yaml, integrations.yml, integration-policy.yml, config/default.yaml, src/app/compose.go, database/roles.sql, kernel.go).
Severity scale (the contract has no severity field, this review's own): S1 = rule marked non-waivable by H-03 / its own heading / Integration 0.5 table (H-01,H-05,H-13,H-30,H-31,H-40,H-50,H-81,H-110,H-112,H-113) or a level 1-2 rule; S2 = other MUST; S3 = hygiene / doc.
Total rules in contract: 68 H-rules (H-00..H-08, H-10..H-13, H-20..H-24, H-30..H-33, H-40..H-42, H-50..H-54, H-60..H-63, H-70..H-73, H-74, H-74a, H-75, H-76, H-76a, H-77..H-79, H-80..H-86, H-100..H-105, H-110..H-114, H-120..H-123) + XC-01..XC-09 + INV-01..31 + HE-01..42 (the last two are informative/test guidance). Of the 68, 38 are applicable to the audited features; the rest are contract-set governance or process/step rules (feature has no steps/processes).

Counts of violations found: S1 = 5 rule-groups (H-81, H-40, H-30/H-31/H-32, H-112, plus H-30 for observability counted inside the H-30 group); S2 = 17; S3 = 5.

==========================================================================
## S1 / NON-WAIVABLE VIOLATIONS
==========================================================================

### V-01  H-81 (non-waivable): idempotency keys are not the H-81 template
- incident-management pager call key: `internal/service/incident-management.escalation.service.go:60` `DedupKey: contracts.Hash(inc.TenantID, inc.ID, strconv.Itoa(inc.Tier), name)`. H-81 vendor-call key must be `<parent key>:v:<integration-id>:<ordinal>` and be stored in operation_ledger before the call. Declared in `integrations.yml:2346` and `:2366` as `"{sha256(tenant,incident,tier,target)}"` (also `{}` placeholders vs `<name>`, H-07).
- incident webhook inbox key: `internal/service/incident-management.service.go:76` `ID: contracts.Hash(string(body))`; `integrations.yml:2326` `"{tenant_id}:{sha256(body)}"`. H-53/H-81 want `(tenant, vendor, vendor_event_id)`; body-hash cannot be a vendor event id and two different deliveries with identical body collapse (and a re-fired alert with the same body inside the window is silently dropped).
- secrets-management lease issue: key is the raw client `Idempotency-Key` header scoped `(tenant_id, issued_by, request_key)`: `internal/api/rest/v1/secrets-management.lease.rest.handler.go:117-123`, `database/migrations/20261212120000_create_database_roles_and_leases.up.sql:63` (`leases_request_uk`), `integrations.yml:2389` `"username:{lease}"`. Handler comment lines 8-9: "a repeated key is refused". H-81 requires `<tenant>:<feature>:<operation-id>`, a bound parameters digest, and a reused key with different parameters = `invalid` / 422 IDEMPOTENCY_KEY_REUSED (and an identical replay must not be a refusal). No digest exists in the lease row.
- platform-audit-trail: `integrations.yml:803` `"audit:{tenant}:{event_id}"` not the template.
- Fix: adopt H-81 templates (request-path `<tenant>:<feature>:<operation-id>`; vendor call `<parent>:v:<integration-id>:<call-ordinal>`), store a parameters digest next to the key, reject reuse-with-different-params as invalid, update integrations.yml `idempotency:` fields (use `<name>` placeholders).

### V-02  H-40 (non-waivable): retries exist in service layer, above the cap
- incident-management: paging failure is retried by the escalation service itself. `internal/domain/rules/incident-management.rules.go:99-103` (`AfterPage`: `!ok && inc.Attempts+1 < cfg.PageMaxAttempts` -> `Delay: cfg.PageRetryDelay`), driven by `internal/service/incident-management.escalation.service.go:47-49` and `recordStep` (77-98); defaults `types.go:79-80` (`defaultPageRetryDelay = 30s`, `defaultPageMaxAttempts = 3`); `context.yml:21-23`; pinned by test `TestI05_PagerFailureRetriesWithTheSameDedupKey`. H-40 table: Service/handler/routing rule "Never". The only allowed re-dispatch layers are the adapter (immediate) and the engine (durable, after `attemptsExhausted`). Also adapter never sets `attemptsExhausted` (no feature sets it: `AttemptsExhausted` is referenced only in kernel and deployment-orchestrator).
- secrets-management: service re-drives upstream revoke/drop up to 10 times with exponential back-off. `internal/service/secrets-management.revoke.service.go:65-72` (`lease.Attempts++`, `next := now.Add(... RevokeBackoffSeconds(lease.Attempts, cfg))`, `Attempts >= MaxRevokeAttempts` -> orphaned); `internal/contracts/secrets-management.types.go:80-82` (`defaultMaxRevokeAttempts = 10`, backoff 5s, max 300s); `config/default.yaml:` secrets_management `max_revoke_attempts: 10`. `integration-policy.yml` `retry.max_attempts_cap: 3` and `retry.amplification_cap: 9` -> 10 exceeds both. Same shape for `RenewLease`/issue paths calling `databases.*` (lease.service.go:207, 265) with no ledger-bounded retry rules.
- Fix: move durable re-dispatch to an engine Process (revocation of ephemeral accounts, paging escalation) or reduce to adapter-only immediate retries inside the cap; set `attemptsExhausted`; wire one retry budget (H-41) - none is wired for pager http client, Loki/Tempo client, or provisioner (`resilience.NewHTTPClient` at incident pager adapter:40 and centralized-observability module:36 builds a plain `http.Client`; the provisioner uses `sql.Open` per call).

### V-03  H-30 / H-31 / H-32 (non-waivable): vendor outcomes not mapped per the nine-kind table
- incident pager adapter `internal/infrastructure/adapters/incident-management.http.pager.adapter.go:86-93`: every transport error and every status >= 300 becomes `ErrPagerFailed` (kind `unavailable`). PagerDuty/Opsgenie 400 -> must be `invalid`; 401/403 -> `credential`; 429 -> `throttled` with `retryAfter`; timeout after send -> `unknown` (HE-35). The adapter's response error text also feeds retries (V-02), so a bad routing key is retried 3x.
- secrets provisioner `internal/infrastructure/adapters/secrets-management.postgres.database.adapter.go:97-107` (`sanitize`): every upstream failure (auth failure, SQLSTATE syntax/permission, timeout after CREATE ROLE sent) collapses to `ErrUpstream` (`kind: unavailable`, lease.types.go:153). `Create` with an unknown post-send outcome must be `unknown` + ledger `pending_confirmation` (H-31, HE-35); credential failures to the tenant DB must be `credential`. Lease handler additionally maps `rejected` kinds ErrLeaseNotActive/ErrLeaseAtMax to HTTP 409 (`secrets-management.lease.rest.handler.go:88-89`); H-31 table: `rejected` -> 422 (`conflict` is the 409 kind).
- centralized-observability: domain errors are plain `errors.New` with no PortError kind (`internal/contracts/centralized-observability.types.go:33-35`), violating H-30/H-32 ("each tagged with exactly one kind"). Loki/Tempo adapter `centralized-observability.loki.logstore.adapter.go:73-83`: any non-200 other than 404 -> `unavailable`; 400/401/403/429 are not distinguished (`decodeResponse` labels them "unknown" via string tag but returns `ErrUnavailable`).
- Fix: one ACL mapping function per adapter following F.2; tag all feature domain errors with kernel kinds; handler status via the H-31 table.

### V-04  H-112 (non-waivable per Part XII.2 table and the heading): relay role / outbox naming diverges from the role table
- H-112 table: roles `svc_<feature>`, `svc_platform`, `svc_outbox_relay` (reads and marks rows in every `<feature>.outbox`), `svc_orchestration`. New features create their own relay roles and non-`outbox` table names: `svc_secrets_management_relay` + `secrets_management.secrets_outbox` (migration 20261212110000, 20261212110400), `svc_platform_audit_trail_relay` + `platform_audit_trail.audit_outbox`, plus `svc_incident_management_worker`. Older features (role-based-access-control, service-catalog, platform-regime migrations) use `svc_outbox_relay` + `<feature>.outbox`. H-76a also names the table `outbox`.
- Also `database/roles.sql:15-32` lists svc_platform_audit_trail(_relay) and svc_incident_management(_worker) but NOT `svc_secrets_management` / `svc_secrets_management_relay` (created only by the migration), so the grants test (H-13f/H-112) cannot see them.
- Fix: either rename to `outbox` + `svc_outbox_relay` or amend H-112/H-76a in the same PR (H-01 stop-and-ask); add the secrets roles to roles.sql.
- Note: non-waivable, but this looks like a deliberate design choice, so it needs an owner decision, not a silent fix.

(S1 rules I found compliant or not applicable: H-13 a..d by import scan (V-C01), H-50 not applicable (no processes/engine in these features), H-110/H-113 not applicable (no process state), H-01/H-05 contract-level.)

==========================================================================
## S2 VIOLATIONS (MUST)
==========================================================================

### V-05  H-79 / XC-05: three of four context.yml files are not valid YAML
- Parsed with a YAML parser (read-only python3): `incident-management/context.yml` line 117 col 18, `secrets-management/context.yml` line 263, `platform-audit-trail/context.yml` line 317: "mapping values are not allowed here". Cause: `null: yes: "set only in that state"` (6 occurrences in incident `:117,:242,:266,:282,:298,:306`; 5 in secrets `:263,:376,:542,:806,:814`; 7 in audit-trail). The other 21 feature context.yml files and centralized-observability parse fine. Every H-03/H-52/XC-05 check that reads context.yml cannot run on these three features.
- Fix: write `null: "yes: set only in that state"` or `null: yes` + a `null_reason:` key.

### V-06  H-06: numbers without `{value, source}`; "provisional" is not a valid source; duplicated defaults
- `incident-management/context.yml:18-37` tunables are bare numbers; `source:` free text says "others provisional, owner confirmation pending". Same in `secrets-management/context.yml:60-79`, `platform-audit-trail/context.yml:25-31`, `config/default.yaml` secrets_management header comment "Values are provisional until the owner confirms them", `integrations.yml:2388` `source: "provisional: owner confirmation pending"`. Valid sources: vendor_doc | regulation | measured | decision.
- Code constants carrying the values with no parameter record: incident `types.go:75-96` (dedup 300s, worker 2s, batch 50, retry delay 30s, attempts 3, lease 60s, timeout 5s, ack deadlines 5m/15m, body 1 MiB, alerts 500, labels 64/1024, inbox 5, list 100, token 32, post-mortem 72h/168h, two vendor URLs), `types.go:67` `WebhookVersion "4"`, adapter `incident-management.http.pager.adapter.go:26` `opsgenieMaxTitle = 130`; secrets `types.go:66-85` incl. `issueWindowFactor = 3`, adapter `postgres.database.adapter.go:41-45` (`defaultPostgresPort 5432`, `scramIterations 4096`, `scramSaltBytes 16`); observability `types.go:21-27` (lookback 1h, max lookback 7d, timeout 5s, 256, 128, `MaxResponseBytes 16<<20`, 5) and `rules.go:MinAlertWindow = 2m`; audit-trail `types.go:34-38`.
- Conflict with the policy file: observability `MaxResponseBytes = 16 MiB` vs `integration-policy.yml` `transport.max_response_bytes: 4194304` (source "I-147 4 MiB telemetry cap"); code timeout 5s vs policy `timeout.request: 15s`. A narrower scope may only tighten (H-06).
- Defaults duplicated 3-4 times: audit-trail in `contracts/types.go:34-38`, `src/infra/config/config.go:951-956` (literals 5,100,65536,7,90,2), `module.go:56-68` (fallback functions), `config/default.yaml:527-534`; secrets in `contracts/types.go:66-85`, `config.go:470-492`, `default.yaml:536-`.
- Incident tunables cannot be configured at all: `config/default.yaml` has no `incident_management:` section and `src/infra/config/config.go:494-497` `IncidentManagementConfig` carries only `WebhookTokens` and `PagerTargets`; `src/app/compose.go:149-152` passes only those two. Centralized-observability has no config section (module unwired, see V-12).
- Silent clamping (HE-37 spirit, H-06): secrets `types.go:136` (`MaxLeaseTTLSeconds = min(...)`), `:149`, `:137`.
- Fix: move numbers to `{value, source}` records (policy for org values; `.package-meta.yaml thresholds:` / integrations.yml parameters for package values), single source of defaults, add sources.

### V-07  H-03: `deviations:` used for MUST rules; no waiver records
- `incident-management/context.yml:63-68` deviations for `I-51` (a MUST in Integration) and `DC-73`; `waivers: []`. H-02/H-03: deviations are for SHOULD only; a waived MUST needs a `waivers:` record (id, rule, reason, owner, approvers, granted, expires, renewals, tracking). I-51 absence of signature/timestamp is also a gap against H-61 steps 6-7 (V-09).
- `centralized-observability/context.yml:21-25` deviations are bare strings, no rule IDs; line 25 says rules register and criticality tier "need owner approval (CV-35, CV-53)" - those are Security-contract rules, outside this contract, so not assessed here.

### V-08  H-85 / H-10: the audit path is not connected end to end
- secrets-management outbox relay never runs in the composed app: `secrets-management.module.go:56` starts the relay only when `deps.Publisher != nil`; `src/app/compose.go:145-148` builds the module without `Publisher`. Events accumulate in `secrets_outbox`; invariant "only published rows can be pruned" (context.yml:554) means unbounded growth.
- platform-audit-trail `context.yml:22` `consumes: []` and nobody calls `AuditTrailModule.Recorder()` (only `compose.go:252` RegisterRoutes). H-85: state-changing boundary crossings are `<feature>.audit.<verb_past>.v<n>` integration events consumed by the audit sink - nothing consumes them. `.package-meta.yaml:13` `messaging: []`.
- incident-management emits no audit/outbox events for page, acknowledge, resolve (`context.yml:12-14` produces `[]`, migration 20261212130000 has no outbox table), though they are state-changing boundary crossings (H-85, I-85).
- Fix: wire a publisher or in-package consumer, declare `events.consumes` on the sink, add incident outbox.

### V-09  H-60 / H-61 / H-75 / H-53: incident webhook is not an M-03 chain, role 02w, or per-vendor inbox
- `context.yml` has no `ingress:` block; H-79 needs `ingress.webhooks: [incident-management-alertmanager]` (and `ingress.rest`).
- Handler lives in `internal/api/rest/v1/incident-management.rest.handler.go:125-151` (HandleWebhook), not `api/webhooks/v<n>/<feature>.<vendor>.webhooks.handler` (H-75 role 02w).
- Route mounted raw: `incident-management.router.go:62` `only(http.MethodPost, r.handler.HandleWebhook)`. Missing vs H-61: deadline step 3, per-vendor rate limit step 5, timestamp step 7 (replay protection), access audit step 10; tenant comes from the credential (good, step 8 equivalent).
- Inbox key `(tenant_id, id=Hash(body))` (migration line 41, service.go:76), no `vendor`/`vendor_event_id` columns (H-53).
- Auth is a bearer secret, not a signature (deviation V-07).

### V-10  H-80 / H-76a: no operation ledger for effectful vendor calls
- incident pager call (escalation.service.go:59) has no `operation_ledger` row before the call; migration 20261212130000 has no such table. The `incidents` row (tier/attempts) is the only record; a crash after the send but before `recordStep` re-pages (the dedup key softens this on PagerDuty, but H-80 wants a ledger row with state requested/pending_confirmation/confirmed/failed/reversed and an external reference).
- secrets-management: the `leases` table works as a ledger (row committed `issuing` before the account is created: lease.service.go:138-154, 202-207) but is not `operation_ledger`: no parameters digest, states differ (`issuing|active|revoking|revoked|orphaned`), no `pending_confirmation` handling for unknown outcomes, no per-call ordinal for H-81. `RenewLease` (`extendUpstream`, line 252-266) and `RevokeLease` call the vendor with no ledger row of their own.
- `external_id_map` (H-76a) not present where entities link to external IDs (incident -> PagerDuty dedup/alias; lease -> DB username). Only needed if links are kept; not verified.

### V-11  H-52 / H-51: event declarations incomplete
- `secrets-management/context.yml:15-55`: 13 events, none has `schema:` (H-52 requires `schema: contracts/asyncapi/<feature>/v1/<entity>.<verb_past>.json`). Files on disk in `src/api/contracts/asyncapi/secrets-management/v1/`: only database_role_created, lease_issued, lease_orphaned, lease_renewed, lease_revocation_requested, lease_revoked (6). Missing schema files: tenant_key_registered, secret_created, secret_version_added, secret_accessed, secret_access_denied, secret_bound, secret_revoked (7). platform-audit-trail declares and has its schema (compliant).
- Note the contract path is `contracts/asyncapi/...` vs repo `src/api/contracts/asyncapi` (repo `contracts` is a symlink to `src/api/contracts`, so acceptable).

### V-12  XC-05 / H-10: declarations disagree with disk and registry
- `secrets-management/context.yml:123` lists `secrets-management-postgres`, `secrets-management-gcp-kms`; `integrations.yml` has neither (only `secrets-management-target-postgres`, line 2371). The KMS integration (vendor SaaS, secret wrap/unwrap) therefore has no registered timeout, kill switch, idempotency or degradation.
- centralized-observability reads Loki and Tempo (vendor-class dependencies) but `context.yml` has no `integrations:` key and `integrations.yml` has no Loki/Tempo entry. The module `centralized-observability.module.go` is built nowhere under `src/app/` (no `centralizedobservability` import in compose.go or modules.go), while `context.yml:5-6` declares `ingress.rest`. Routes are not served and the `status: in-development` field is the only hint. `context.yml` shape also differs from the others (`events: []` list instead of `events.produces/consumes`; no owners/type/provides/exposes/asks).
- incident-management/secrets-management/platform-audit-trail have no `ingress.rest:` even though openapi files exist under `src/api/contracts/openapi/<feature>/v1/`.

### V-13  H-104 / I-06: kill switches and degradation modes
- `integrations.yml:2347,2367` `degradation: retry-then-escalate` is not one of the H-104 modes (fail-closed, fail-open, serve-stale, queue-for-later, disable-capability); no `kill_switch:` on incident-management-alertmanager/pagerduty/opsgenie (cf. secrets-target-postgres `kill_switch` at 2390, platform-audit-trail `enable_platform_audit_trail_store`). No `parameters:` block (timeout, retry, slo) on the three incident integrations.
- centralized-observability has no kill switch or degradation record (no integration entry at all).

### V-14  H-78: test tiers missing (names are per `tests/<feature>_<tier>_test.go` realisation)
- incident-management has: architecture, events_handler (consumes no events; contents are service-level paging/escalation tests), repository_conformance, rest, rules. Missing: `machine` (context.yml:61 `tiers: [rules, machine]`, `domain/machines/` exists), `schema` (role 03 `incident-management.schema.go` exists), `integration` (persistence used: postgres adapter), `failure-injection` (pager integration), `webhook` (webhook route), `tenant-isolation` (tenant-scoped).
- secrets-management: has architecture, integration, lease_integration, lease (machine + provisioner tests), port_conformance, rules. Missing: `schema`, `failure-injection` (KMS, target DB), `tenant-isolation`.
- platform-audit-trail: has architecture, failure_injection, integration, repository_conformance, rest, rest_contract, rules, schema. Missing: `tenant-isolation`.
- centralized-observability: has architecture, dlp, integration, rules. Missing: `schema` (role 03), `failure-injection` (two vendor reads), `tenant-isolation`.
- The in-feature architecture tests (G-02, G-11, lint, SQL-only-in-queries, F-04) do not cover H-13 dependency-closure, H-13e extraction, forbidden retry constructs (H-40), key-template lint (H-81), or bridge purity (H-82); `scripts/check/check-all-contracts.sh` was not run (not allowed).

### V-15  H-79 / H-120 / H-83 package declarations
- Kernel `Module` interface `src/shared/kernel/kernel.go` has `Name, Routes, EventHandlers, Lifecycles, Provides` only; H-79 adds `Steps()` and `Processes()`. No audited feature provides steps, so only the interface member is missing.
- `.package-meta.yaml:3` `structure_contract: 3.0.0` while `contract_set.structure: "4.0.0"` (mixed pins fail H-00/H-120); `violations.todo.yml:4` `contract_version: "3.0.0"`; no `thresholds:` with `{value, source}` and no `critical_for_readiness` declarations (H-06, H-83). `migration_phase: 5` while the harmonization phases 3-6 (H-121) are not claimed.

### V-16  H-86 / G-05: infra client usage
- secrets `adapters/secrets-management.kms.keywrap.adapter.go:21,35,38` imports `src/infra/clients/kms` and uses the concrete `NewEnvelopeEncryptionEngine` and `BuildAAD`; H-86 allows generated client types and client interface types only, instances by injection (module.go:50 injects `deps.KMS` but the adapter then builds the engine).
- incident `http.pager.adapter.go:40` `resilience.NewHTTPClient(...)` inside the adapter constructor; observability `module.go:36` builds the client in the module. Not injected as a unit (H-86 "instances always arrive by injection").

### V-17  H-41 / H-42: no shared retry budget, no deadline nesting evidence
- No feature references a retry budget (search of the four features for `RetryBudget|retry_budget`: no hits). Pager (`pagerTimeout 5s`), Loki/Tempo (`Timeout 5s`), and provisioner (`upstream_timeout 10s`) use a fixed timeout, not "min(remaining task deadline, timeout.request)". Not verifiable that the request deadline is threaded (context deadline is passed through `ctx`, but no remaining-deadline cap or p50 check exists).

### V-18  H-31 HTTP statuses and H-52 visibility choice
- audit-trail event `visibility: internal` (context.yml:17) is fine for in-package consumers but H-85 says the audit event is `visibility: integration`; the secrets feature does declare `integration` for its audit events, so the two features use different visibility for the same audit pattern. (Judgement call; flagged S2 because H-85 wording is explicit.)

### V-19  Authz resource
- `centralized-observability.router.go:24` `resourceObservability = authz.Resource("observability")` is defined locally and not in the kernel authz catalogue (`src/shared/kernel/capabilities/authz/authz.go:29-37` lists secrets, audit, incidents, audit-logs, ... but no observability). Other three features use catalogue constants. (Not strictly an H rule; shared capability contract H-13c "published contracts only".) S3.

==========================================================================
## S3 / hygiene
==========================================================================
- V-20 `docs/features/source-control-integration/business-logic.md` is a leftover stub (section "## 10. Portal frontend" only) while every other feature's business-logic.md was renamed to overview.md in the same change set; section numbering in overview.md ends at 9.
- V-21 integrations.yml uses `{name}` placeholders (H-07 wants `<name>`), e.g. lines 803, 2326, 2346, 2366, 2389.
- V-22 incident `context.yml:70` lists integrations all `status: proposed` in integrations.yml (2313-2368) while the code is wired in compose.go.
- V-23 `centralized-observability` router declares routes inline (`RouteLogs`, `RouteTrace`) while peers use `constants.Endpoint*`.
- V-24 audit-trail `hoursPerDay = 24` duplicated (`module.go:29`, secrets `types.go:63`).

==========================================================================
## source-control-integration docs vs harmonization design rules (docs/features/source-control-integration/)
==========================================================================
Docs reviewed: overview.md (115 lines), adr.md (33), failure-cases.md (24), diagrams.md (52), business-logic.md (10). Code and typescript-modules/.../context.yml for this feature were NOT audited.
- SC-01 H-06 (S2): overview.md:3 "Every numeric value is `provisional`", adr.md D9 [OWNER] pending; values live in `config/default.yaml` `source_control_integration:`. H-06 needs `{value, source}` and org/package values in integration-policy.yml / integrations.yml / .package-meta.yaml. "provisional" is not a source.
- SC-02 H-81 (S1 at design level): adr.md D5 and overview.md:65 key = `(deployment id, step, content hash)`. H-81: process step `<tenant>:<process>:<instance-id>:<step-id>`, vendor call `<parent key>:v:<integration-id>:<call-ordinal>`; content hash is not part of the template; docs omit the parameters digest/422 reuse rule and the ledger row.
- SC-03 H-10/H-11/H-20/H-21/H-103 (S2): "Deploy writes to Git" (overview §4, diagrams.md:5-24) is a cross-feature call from deployment-orchestrator / environment-management / gitops-reconciliation into the source-control service, and for protected branches it opens a PR and waits for merge via webhook. By the H-20 test this is a STEP (crosses features, waits for a callback, compensation of the commit/PR); the docs show a direct synchronous call (`D->>S: commit change`) and never declare the channel, a step contract (`contracts/steps/source-control-integration/v1/...`), `completion: asynchronous`, a lookup step, a gate timeout, or compensation/forward-only. Repository resolution per `(tenant, service, environment)` reads service-catalog data and credential resolution reads secrets-management on the request path (§2: "Does every credential reference resolve in secrets-management"): both are ASKs needing `asks` with reason, and a capability or bridge, not declared.
- SC-04 H-31 (S1 at design level): docs map vendor outcomes to ad-hoc codes/statuses: 401/403 -> `422 CREDENTIAL_REJECTED`; provider timeout/5xx -> `503`; repo missing -> `422 REPOSITORY_NOT_ACCESSIBLE`; 429 -> `THROTTLED`; stale base `STALE_BASE`. H-31: vendor 401/403 = `credential` (HTTP 503, pause + page integration owner), vendor 400/422 = `invalid`, vendor 404 = `not_found`, 429 = `throttled`, business decline = `rejected` (422). Define the mapping table per adapter and use the nine kinds.
- SC-05 H-40 (S1 at design level): "StaleBase: one rebase attempt then fail" (overview §4, failure-cases F4/F12) is a second dependency write decided by the service or adapter with a changed input; allowed only as an adapter-level immediate retry on the same idempotency key inside `retry.max_attempts_cap`; a rebase changes content hash and therefore the key, so it is a new operation. §2 `DEGRADED (verification failing, retried)` does not say who retries; a lifecycle that re-verifies against the vendor is a service-level retry. Adr D6 states the correct rule but the flows contradict it.
- SC-06 H-61 (S2): inbound webhook flow (overview §6) lists size, signature (per-repository secret, rotation overlap, constant-time), replay window/delivery id, unknown-event store, inbox persist. Missing vs M-03: recover, trace, deadline, per-vendor rate limit as a chain step (only F9 mentions it), explicit order, access audit; tenant is resolved from the URL `connectionId` before the signature is verified; H-61 step 8 wants the tenant from the verified vendor account mapping, never from caller-supplied data. Handler path and file role 02w `api/webhooks/v1/<feature>.<vendor>.webhooks.handler` not stated; inbox key should be `(tenant, vendor, vendor_event_id)`.
- SC-07 H-76a / H-80 / H-53 (S2): "Consequences" (adr.md:33) lists tables connections, repositories, ci_bindings, ci_runs, webhook_inbox, outbox. Missing: `operation_ledger` (every Git/CI write is an effectful vendor call), `external_id_map` (PR numbers, run ids, webhook ids link to external IDs), `step_results` (if it provides steps for the deploy process). Table named `outbox` (consistent with H-76a; contrast V-04).
- SC-08 H-104 (S2): F16 "Kill switch engaged: all outbound calls refused with a typed error" - H-104 requires fail-closed to return `unavailable` + `attemptsExhausted` reason `disabled` and the engine to pause; docs should name the degradation mode per integration, and F5 "fall back to PR path only if policy allows" is an `alternate`/disable-capability decision that needs to be declared in the step contract.
- SC-09 H-85 (compliant as designed): overview §9.6 "Every state change emits an audit event through the transactional outbox into platform-audit-trail" matches H-85; but see V-08 (the sink does not consume yet).
- SC-10 H-86 / H-13 (compliant as designed): provider port with one adapter per provider; credentials by secrets-management reference (adr D3); `integrations.yml` entries per provider promised (adr:33). Not verified in files.
- SC-11 H-112: no mention of DB role names or schema; "tenant isolation by RLS" only. Needs `svc_source_control_integration` and relay role decision consistent with V-04.
- SC-12 H-113/H-114 not applicable unless the feature owns a Process.
- SC-13 H-07: doc uses `{provider}`/`{connectionId}`/`{id}` route placeholders (fine for API paths).
- SC-14 H-105/H-20: wait-for-merge is a waiting human step; the docs do not say who owns the Process or how status is served to users (H-105).

==========================================================================
## RULES CHECKED AND COMPLIANT (with evidence)
==========================================================================
- H-13a, H-13c (import isolation, non-test and test code): import-path scan of every `.go` file in the four features showed imports only from the feature's own `internal/*`, `src/shared/*`, `src/infra/*` (no `src/features/<other>/`). Evidence: grep of `internal-developer-platform/src/` imports listed per feature (incident 20 distinct imports, secrets 20, audit 19, observability 15; none in other features).
- H-76a naming/shape (migrations): all migrations are `<yyyymmddhhmmss>_<desc>.up.sql` with a `.down.sql` (incident 1, secrets 7, audit 4 pairs); schema.lock lists 14 secrets and 8 audit entries (counts match `ls`).
- H-05 prefix OT-: not applicable to features.
- H-30 shape in kernel: `src/shared/kernel/kernel.go:19-31` defines exactly the nine kinds; retryable derived by `IsKindRetryable` (kernel.go:43-45). (The `Retryable` field is a public struct field; hand-setting elsewhere not searched.)
- H-30/H-32 tagging for incident, secrets, audit services: each domain error carries one kind (`incident types.go:367-376`, `secrets types.go:338-350`, `audit types.go:124-131`); `ToPortError` wraps them.
- H-50 in-transaction audit append (own-feature): secrets `service.go:66-78` `audit()` appends via `repo.AppendEvent` inside the caller's `RunTenant` unit of work; audit-trail `Record(ctx, tx, ev)` appends in the caller transaction (`service.go:96-111`). (Not the engine rule, but the dual-write protection holds.)
- H-53 `processed_events`: not required (none of the four consumes events).
- H-12/H-20/H-21/H-22/H-23: no cross-feature saga/workflow found in the four features; none declares processes. Recurring work is in-feature lifecycles (relay, sweeper, worker). OK.
- H-60 omissions: no package-wide `middleware_omissions` in `.package-meta.yaml`.
- H-61 partial: incident webhook credential checked before parse, constant-time compare (`service.go:56-68`), body size cap (`rest.handler.go:134-138`), tenant from credential, 2xx only after durable storage (`handler:142-145`).
- H-24, H-33, H-70..H-73, H-74a, H-77, H-82, H-84, H-100..H-105: not applicable to these four features (no steps/processes/bridges/kernel changes).
- Kill switch present and documented for audit-trail: `config/default.yaml:534`, `integrations.yml:807`.
- H-75 role placement for REST handler/router, service, rules, machines, contracts, adapters, ports, queries, lifecycle, module, index: file names match `<feature>.<role>.<ext>` layout under `internal/` (listing of each feature dir). No stray files found.
- H-79 `context.yml` entities, persistence data classes, ports, lifecycles are declared consistently with the code (as read).
- H-06 structure for the audit-trail kill switch and `request_timeout_seconds: 2` has a source comment (`default.yaml:533`).

==========================================================================
## RULES NOT VERIFIED (and why)
==========================================================================
- No `go` command, test, or `scripts/check/check-all-contracts.sh` was run (instruction). So XC-01..XC-09 automation, H-13e extraction test and H-13f grants test results are unknown; only static reading.
- H-63 / H-62 / H-61 startup self-test and chain order: the `src/infra/middleware/` chains were not read.
- H-83 probes: probe definitions / `critical_for_readiness` not found in `.package-meta.yaml`; probe code not read.
- H-42 deadline nesting at runtime; adapter p50 check: not verified beyond reading the adapters in the four features.
- H-41 shared budget: only grep of the four features; `src/infra/clients/resilience/retry_budget.go` not read.
- H-105 and H-100..H-104 in `src/infra/orchestration` and deployment-orchestrator: out of scope.
- HE/INV tests for these features: tests content mostly not read (only function names of architecture, lease and events-handler tests).
- Whether `outbox` rows in incident-management exist: confirmed none in migration; other tables only by listing.
- postgres repository adapters, SQL query packages, REST schema validators, secrets read/write service bodies after line 120, platform-audit-trail rules/hashchain/merkle/redaction files, memory adapters, lease sweeper lifecycle, router files for secrets and audit-trail, and all feature test bodies were not read (listed/sampled only).
- Other contracts' rules cited by the features (DC-*, DM-*, AP-*, OB-*, CV-*) are out of scope of this contract.
- typescript-modules/src/features/source-control-integration/* (code, context.yml) not audited; only its docs.
- docs/features/<the four>/*.md were not audited against H rules (only source-control-integration docs, as requested).
- `git diff` against HEAD returned nothing via the filtered shell; the review used the working-tree files as they stand (git status listing showed staged changes in all four features' context.yml/docs).
