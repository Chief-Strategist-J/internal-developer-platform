# Measurement Contract v1.0 compliance review (READ-ONLY)
Repo: /home/btpl-lap-22/live/System-Architect/internal-developer-platform  (branch feat/secrets-management-api-local-dev)
Contract read fully (1467 lines). Rule list: scratchpad/rules-measurement.md (149 rules: 6 M-R, 8 M-V, 3 M-S, ~132 formulas M-01..M-158 incl. 16a/119a/129a).
IMPORTANT: the contract defines NO severity (S1/S2) and NO waivers. Mapping used here: S1 = contract's MUST-labelled rules (M-R*, M-V*, M-S*) and "DECLARED" inputs it says are mandatory (M-101 T_outbox,max); S2 = formula inequality/validity violation I recomputed; S3 = hygiene.
Scope note: no `measurements/` dir exists anywhere (find confirmed), source-control config not yet in config/default.yaml (grep found no source_control section).

## S1 VIOLATIONS
### V1 M-S1 / M-S2 (no measurement records; CI cannot recompute)  [every feature]
Evidence: `find . -name 'measurements*'` -> nothing; `ls measurements` -> No such file. M-S2: "referenced parameter without a record ==> FAIL".
Affected: all params in integration-policy.yml (55), integrations.yml params of platform-audit-trail-postgres (:800-802), secrets-management-target-postgres (:2388), all config/default.yaml blocks platform_audit_trail:527-534, secrets_management:536-550, context.yml tunables of incident-management (:20-41), secrets-management (:60-79), platform-audit-trail (:25-31).
Fix: create measurements/{integration-id}/{param}.yml per XIV.1 schema for each, or remove the value until measured.

### V2 M-R1 / M-R2 (value is not f(inputs); input kinds absent) [integration-policy.yml:9-158]
Evidence: each entry is only `value` + `source: "decision: src/infra/clients/resilience/types.go (DefaultResilienceConfig...)"` or "decision: docs/desison/adr-temporal-orchestration.md". No `formula` key at all in this file (M-R1), no ADR link/owner/date (M-R2 DECLARED needs all three). Values copied from code constants (types.go) = "chosen by intuition / copied" which the contract header forbids. Example: retry.max_attempts 3, retry.budget_ratio 0.10, circuit_breaker.failure_threshold 5, bulkhead 50, timeout.request 15s, timeout.connect 100ms (policy :18-47) are exactly the fixed values Part XV.1 says are superseded (R-01: "at most 3", "10%").
Fix: for each: formula (M-55/M-58/M-61/M-65/M-42), inputs with kind, record per V1.

### V3 M-R2 false provenance on platform-audit-trail-postgres [integrations.yml:800-802]
Evidence: `timeout.request {2s, M-42, source "decision: integration-policy.yml"}`, `slo.success {0.9999, M-10, ... integration-policy.yml}`, `slo.latency {50ms, M-29, ... integration-policy.yml}`. integration-policy.yml actually holds timeout.request 15s (:24), slo.success 0.999 (:153), slo.latency 15s (:156). Cited source does not contain the cited values (2s, 0.9999, 50ms) -> source is wrong/circular. Also config/default.yaml:533 says request_timeout_seconds 2 "# integrations.yml ... timeout.request" (circular: config -> integrations -> policy -> nothing).
Fix: real DECLARED (ADR/owner/date) or MEASURED inputs.

### V4 M-R2 "provisional" is not an input kind [secrets-management]
Evidence: integrations.yml:2388 `timeout.request: {10s, M-42, source: "provisional: owner confirmation pending"}`; config/default.yaml:537 "Values are provisional until the owner confirms"; secrets context.yml:79 "others provisional, owner confirmation pending"; docs/features/source-control-integration/adr.md:30 "All limits and timeouts are provisional ... [OWNER] to confirm". Contract allows only MEASURED/DOCUMENTED/DECLARED(with ADR,owner,date); a value chosen then awaiting confirmation is undeclared. Applies to ~16 secrets tunables (lease TTLs, issue_timeout, upstream_timeout, sweep_*, revoke_*), all incident-management tunables except 4 (context.yml:41 "others provisional"), all audit-trail tunables (context.yml:31 "provisional defaults, owner confirmation pending").
Fix: owner ADR per DECLARED input or measurement.

### V5 incident-management integrations have NO parameters [integrations.yml:2313-2369]
Evidence: three entries (alertmanager webhook, pagerduty, opsgenie) with no `parameters:` block. Pagers are outbound `ask` calls with a 5s timeout (context.yml pager_timeout), retries (page_max_attempts 3), batching. A.1 requires timeout.request, retry.*, budget, breaker, bulkhead, slo for them; webhook needs webhook.timestamp_tolerance (M-112; deviation I-51 says no signed timestamp -> must declare exposure per M-112 last line) and inbox retention (M-107; dedup_window 300s unsourced). check-all-contracts.sh does not catch it: it only validates params that exist (M-R1 check at script :140-146 runs per present param).
Fix: add parameters with formulas M-42/M-55/M-56/M-58/M-61.. M-107/M-112; extend the check to require presence.

### V6 centralized-observability: external dependencies with no measured/declared parameters
Evidence: no integrations.yml entry (grep of integrations.yml found none); context.yml (83 lines) has no tunables/integrations; no config/default.yaml section. Hard-coded in code: DefaultTimeout 5s, DefaultMaxLookback 7d, MaxResponseBytes 16<<20 (src/features/centralized-observability/internal/contracts/centralized-observability.types.go:19-26), MinAlertWindow 2 min (domain/rules/centralized-observability.rules.go:27). Loki (`loki.logstore.adapter.go:80`) and Tempo calls have timeout (M-42), breaker, bulkhead, slo missing. Also M-151 label cardinality budget N_series and M-150 sampling budget V not declared anywhere (adr.md mentions burn rate only in prose; no b_alert/f_alert/w_L/k/tiers per M-26/M-27).
Fix: add integrations entries loki/tempo with full parameter sets; move constants to config.

### V7 M-101 T_outbox,max not declared (audit events: "compliance limit") [platform-audit-trail, secrets-management relay]
Evidence: platform-audit-trail context.yml:25-31 and config/default.yaml:527-534 declare relay_interval 5s, batch 100, outbox_retention_days 7 but no T_outbox,max, no lag alert threshold, no M-102 relay stability evidence (lambda_events,peak not stated). Same for secrets relay_interval 5s/batch 100 (config :541-542). grep for outbox lag/T_outbox in docs+src returned nothing.
Fix: declare T_outbox,max (ADR, owner, date), export lag as age (M-100/M-101).

### V8 M-V1..M-V8 not demonstrable
No query, window, sample size, stationarity check, open-loop load test is recorded for any value (see V1). Treated as violated (cannot evidence) for every MEASURED-type parameter: timeouts (M-42), pager/upstream timeouts, relay throughput (M-102), lease/sweeper sizing.

## S2 RECOMPUTED INEQUALITY VIOLATIONS
### R1 incident-management page_lease vs worst-case tick (M-45/M-65/M-158 analogue)
Inputs: context.yml:20-27 page_lease 60s, pager_timeout 5s, worker_batch 50, worker_interval 2s; DefaultPolicy (types.go:135-146): sev1 tiers have 2 targets, sev2 1 target. Code: escalation.service.go:28 `ClaimDue(now, now.Add(PageLease), WorkerBatch)` then sequential `for _, inc := range due { escalateOne }` (:35-37), each target `pager.Page` with http.Client Timeout=pager_timeout (http.pager.adapter.go:40) and no overall batch deadline.
Worst-case claim->last page: sev1 50 x 2 targets x 5s = 500s; sev2 50 x 1 x 5s = 250s (+ProcessInbox first, lifecycle.go:81). Lease 60s < 250..500s. Max batch that fits the lease: floor(60 / (2*5)) = 6 (sev1) or 12 (sev2).
Effect: leases of late batch items expire mid-tick; after crash/other replica (db.Exclusive blocks concurrent ticks only while the advisory lock is held) they are re-paged; dedup key prevents duplicate pages only by provider-side dedup. Required fix: lease >= batch x max_targets x pager_timeout (>= 500s) or batch <= 6, plus a per-tick context deadline; record via M-158 style derivation.

### R2 M-157 stop deadline: both workers exceed shutdown_deadline
config/default.yaml:8 shutdown_deadline_seconds 30. Incident tick worst 250-500s (R1); secrets sweeper tick worst 50 x (10s upstream + KMS/DB) >= 500s (R4). Q(T_inflight)+Q(T_commit) <= T_stop fails by 8-16x at the batch bound; no batch-size derivation. (k8s grace: only local-polyglot db.yaml terminationGracePeriodSeconds 60 found; app grace not verified.)

### R3 secrets sweeper cadence vs lease TTL (M-115/M-158 analogue)
Inputs: sweep_interval 30s (config:549), sweep_batch 50, upstream_timeout 10s (config:547), min_lease_ttl 60s (:546). Sweeper runs tick, then waits ticker (lease-sweeper.lifecycle.go:run loop), sweep sequentially (revoke.service.go:SweepLeases).
Overshoot after expiry >= up to 30s interval = 50% of min TTL (60s). Worst-case tick = 50 x 10s = 500s (+KMS/DB) = 8.3 x min_lease_ttl; ticker drops ticks, so effective period = max(30s, tick) -> credential stays valid up to ~530s past expiry for a 60s lease. Required: batch x upstream_timeout + interval <= acceptable overshoot (declared), e.g. batch <= floor((overshoot - 30)/10).

### R4 secrets revoke backoff (M-54/M-56/M-62)
rules.RevokeBackoffSeconds: delay = 5,10,20,40,80,160,300,300,300 after failures 1..9 (cap 300), orphaned at attempt 10 (revoke.service.go outcome()). Sum of waits = 5+10+20+40+80+160+300x3 = 1215s (20.25 min); no jitter (M-54 requires U(0,cap)); no Q_qr(T_r) input (M-56) so 1215s is unjustified. Because sweep_interval is 30s, backoffs 5s, 10s, 20s are all effectively 30s (quantised by tick): real schedule = 30,30,30,40->60,90,180,300... ; actual time to orphan >= ~1485s + 10x10s timeouts. Also retries are sweeper-driven (not in-call), so M-58 budget/M-50 amplification (max_revoke_attempts 10 x any caller retry) not bounded: RevokeLease REST path does an immediate finishRevocation then sweeper retries -> up to 10 attempts per lease vs policy retry.max_attempts 3 / amplification cap 9 (integration-policy.yml:27,66). 10 > 9.

### R5 incident page retry (M-54/M-56)
page_retry_delay fixed 30s (rules.go:102 `Delay: cfg.PageRetryDelay`) = no exponential, no jitter; page_max_attempts 3 -> total wait 2x30 = 60s, no Q(T_r) input; ack deadline 5m (sev1) never reconciled with M-28-style detection time.

### R6 policy retry vs latency SLO (M-55/M-41) integration-policy.yml
Worst case per M-55 with policy values: a x t_attempt + sum waits = 3 x 15s + min(500ms,20ms)+min(500ms,40ms) = 45.06s. slo.latency 15s (:156-158). 45.06s > 15s, and timeout.request (15s, :24) equals the latency SLO target so every timed-out call is already a latency-SLO miss (M-29/M-42 u_t not derivable). M-41 requires sum b_j <= D. Fix: derive t_attempt = Q_{1-u_t}(L) and a* <= floor from b_vendor.

### R7 policy amplification vs process attempts (M-50)
retry.max_attempts 3 x retry.max_attempts_cap 3 = 9 = retry.amplification_cap (:66) consistent, but process.max_attempts_total 25 (:84) > 9 and compensation.retry.max_attempts 3 adds a third multiplier: 3x3x3 = 27 > 9. Inconsistent with M-50.

### R8 observability response cap mismatch (A.1 "read from configuration")
integration-policy.yml:48 transport.max_response_bytes 4194304 (4 MiB, cites I-147 "bounded JSON telemetry response cap"); code MaxResponseBytes = 16<<20 = 16777216 (centralized-observability.types.go:26) -> 4x policy, applied in loki.logstore.adapter.go:80.

### R9 audit relay capacity (M-102/M-103)
Relay does ONE batch per tick: capacity mu_relay = batch/interval = 100/5s = 20 events/s max (lifecycle.go run loop; RelayPending(limit) once; prune in same tick). lambda_events,peak not measured/declared so mu_relay > lambda cannot be shown. Illustration: lambda=10/s, outage 1h -> B=36000, T_drain = B/(20-10) = 3600s, T_lag,max = 7200s; lambda>=20/s never drains. Failed rows retried after rows with fewer attempts (service.go header) but no backoff/limit stated. Fix: declare lambda_peak, T_outbox,max; loop until empty or size from M-102.
Same for secrets outbox relay (config:541-542).

### R10 audit-store timeout (M-42)
timeout.request 2s with slo.latency 50ms (integrations.yml:800-802): t = min(Q_{1-u_t}(L), D_rem) requires measured p(1-u_t) <= 2s; 40x the SLO target; u_t not declared. Also relay tick runs prune+relay with no deadline (relay.lifecycle tick) though request_timeout_seconds 2 exists. Unverifiable -> treat as violation until measured.

### R11 M-16 / M-16a feasibility not demonstrable
audit-trail slo.success 0.9999 and its Postgres dependency also 0.9999 (config/integration slo for primary DB) -> assumption-free floor 1-(1e-4+1e-4)=0.9998 < 0.9999 if the audit write route is serial on Postgres plus own availability (M-16). No u_i allocation exists for any audited feature; no route SLO declared for incident-management/secrets/observability.

### R12 M-22 not checkable: no N_P forecast for any slo.success value (0.9999 => budget < 1 bad request per 10,000).

### R13 incident-management lock/statement timeouts (M-46)
migration SQL: lock_timeout 3s, statement_timeout 10s (incident ... .up.sql:13-14). M-46 needs statement_timeout < b_service - Q(t_nondb); no b_service declared (no route deadline) -> unverifiable; additionally in-service tick can exceed 10s only via pager calls (not DB). Reported inconclusive.

## S3
- M-R5 unit mixing: integration-policy.yml mixes "100ms" "50ms" "15s" "5m" strings; config/default.yaml uses *_seconds ints, *_ms (sidecar_pdp_timeout_ms:123) and minutes (conn_max_lifetime_minutes:13) -> formulas need one unit boundary.
- Formula ID misuse: integrations.yml M-170 (:1657) does not exist in contract (max M-158); M-103 used for cfg.rb.max_per_window (backlog formula); M-78 for process.retention (replica split formula); M-42 for step.heartbeat_interval/process.stuck_threshold; M-01 for lat_ratio; M-142 for rollbackWindow (revisions, :1731). Formula IDs are decorative.
- check-all-contracts.sh coverage: only M-R1 token test ("formula starts with M-") and I-19a non-empty source (script :130-185). NOT checked: value present/non-null (19 `value: null` remain), formula correctness, M-S1 records/M-S2 recompute, M-R2 input kinds, integration-policy.yml params, context.yml tunables, config/default.yaml, entries lacking `parameters:` (incident-management, centralized-observability), M-101 declared limits, any inequality (M-45/M-46/M-55/M-158). Rules M-R3..R6, M-V*, M-S1..S3 have zero automated coverage.

## source-control-integration (docs only)
docs/features/source-control-integration/{adr.md:30, overview.md:104-106, failure-cases.md F3,F15}: all limits "provisional", no values yet; design lists verify timeout, commit/PR deadline, per-tenant limits, replay window, CI poll interval, retry attempts/backoff, secret rotation interval, webhook max body but none has formula/input kind (M-R1/R2): need M-42 (verify timeout), M-40/41 (commit/PR deadline), M-77/M-78/M-79 (rate limits & per-tenant limits), M-112 (replay window, with signed timestamp), M-110 (CI poll interval vs staleness and quota), M-54..M-58 (retry), M-115 (secret rotation overlap, with secrets-management), M-109 (idempotency key (deployment,step,content hash) lifetime vs retry horizon), M-57 (Retry-After honoured: matches). Design OK on: M-57 (Retry-After + stop), M-43-ish fail-fast, M-14 fallback via poll (F15 needs M-110/M-111 interval), single-layer retry in adapter (M-50/I-14 N_max=a). Missing: M-17 independence between webhook and poll, M-47 hedging n/a, M-146 retired registry retention, M-158 n/a.

## RULES CHECKED AND COMPLIANT (with evidence)
- M-50 single-layer retry principle in design: source-control adr.md D6 "Retries only in the adapter; services never retry" (design only; no values).
- M-57 (design): failure-cases F3 "Honour Retry-After, bounded attempts".
- M-126-type: not applicable here (not read).
- Secrets issue window: IssueTimeoutSeconds = max(60, 3x10=30) = 60s >= 3 x upstream (types.go:137, factor 3) -> satisfies the declared nesting intent of M-45 (outer 60s > inner 10s + overhead) at config level.
- M-46 ordering lock_timeout(3s) < statement_timeout(10s) in incident migration (ordering only).
- M-R4 (partial): policy MaxRevokeBackoff cap and min() clamp in code; contract-wise direction (DOWN for limits) not evidenced.
Everything else: NOT marked compliant.

## NOT VERIFIED / NOT READ
- Did not read: integrations.yml lines 1-782, 810-2299 (other features), except grep of formula IDs/nulls; centralized-observability Tempo adapter/rest handler; platform-audit-trail rules/service bodies beyond headers; secrets issue/renew service bodies (lease.service.go lines 140-end), kms keywrap adapter; deploy/ k8s manifests (grace periods, Prometheus alert rules for burn rates -- only grep -l for "burn rate" found centralized-observability/adr.md and a configmap, not read); docs/desison/* ADRs; docs/features/*/overview.md of the four features; typescript-modules source-control code.
- Could not verify any MEASURED input (no data exist). M-02..M-09, M-17, M-27, M-28, M-47, M-60..M-68, M-70..M-81, M-90..M-97, M-105..M-119, M-121..M-125, M-130..M-138, M-140..M-146, M-150..M-155: no declared inputs/params for audited features -> cannot evaluate (not "compliant").
- M-V1..V8 and M-S3 not evidenced.
- No go commands run; nothing edited.
