# Incident Management — Architecture Decisions (Phase 0)

Scope: Alertmanager webhook ingestion, fingerprint deduplication (P0-01), multi-tier PagerDuty/Opsgenie escalation.

## ADR-1: Inbox first, correlate in a worker
The webhook verifies the credential, validates bounds, stores the raw body and answers 202 (Integration I-50, I-52).
A leased lifecycle drains the inbox. A paging provider or a slow correlation never blocks Alertmanager.

## ADR-2: Bearer credential instead of a signature (deviation from I-51)
Alertmanager cannot sign a body or send a signed timestamp. Each tenant has a bearer token
(`INCIDENT_WEBHOOK_TOKENS`, two entries allow rotation), compared as SHA-256 digests in constant time.
The tenant is taken from the token, never from the payload. Replay of a captured request is limited by TLS and
by inbox dedup inside the window. Put mTLS or an IP allow-list in front for defence in depth.

## ADR-3: Fingerprint and grouping (P0-01)
Fingerprint = Hash(service, cluster, environment). The business logic tree in section 1 also lists `alertname`
and `tenant_id`; the invariant wins: `alertname` would split an alert storm, and tenancy is a separate key.
Without a `service` label the alert name stands in, so unrelated alerts do not collapse together.

An open incident absorbs an alert when it saw an alert within 300 s, or already holds that exact alert
(Alertmanager fingerprint plus `startsAt`). The second clause stops `repeat_interval` resends from opening new
incidents. A new alert after 300 s of quiet opens a new incident, as P0-01 states.
An identical body is reprocessed only after the window, so a still-firing alert resolved by hand pages again.

## ADR-4: Severity and paging policy
Severity comes from the `severity` label: critical=sev1, high/error=sev2, warning=sev3, info=sev4. Missing or
unknown pages as sev2. The "error rate > 5% on a Tier-0 service" criteria belong in Prometheus alert rules.
Sev1 tier 1 pages primary and secondary together (section 1); tier 2, after 5 minutes without acknowledgement,
pages secondary and engineering manager (edge case 01). Sev2 pages primary, then secondary after 15 minutes.
The voice call is the manager's notification rule inside PagerDuty/Opsgenie. Sev3/4 never page.

## ADR-5: Durable escalation by deadline column
`next_escalation_at` is claimed with a lease; providers are called outside the transaction; the dedup key is
Hash(tenant, incident, tier, target), so a crash re-pages without a duplicate alert at the provider.
No external workflow engine is used: the process lives inside one feature and has one kind of timer.

## ADR-6: P0-02 post-mortem tracking
Phase 0 records the obligation, not the Jira ticket. Resolving a sev1/sev2 incident writes
`postmortem_review_due_at` (+72 h) and `postmortem_actions_due_at` (+7 d) in the same transaction, and the
constraint `incidents_postmortem_ck` refuses a resolved sev1/sev2 row without them.
**P0-02 is therefore only partly enforced**: ticket creation, meeting scheduling, task assignment and overdue
reminders are not built. They belong to the post-mortem phase.

## Not decided here
Events/outbox to the audit trail, provider acknowledgement webhooks, inbox retention, Slack war rooms.

## Paging lease and tick bound (M-157, M-158, I-150)
Decision: the lease is the fencing token, and a tick never starts an incident it cannot finish inside the lease.
- Derived, not chosen: one incident costs at most `max targets per tier x pager_timeout` (default policy: 2 x 5 s = 10 s). `Config.Validate` refuses startup when `page_lease` is below that, and when the stop deadline (`server.shutdown_deadline_seconds`) is below it (the longest uninterruptible unit, M-157). Batch size no longer enters the inequality because the tick stops early instead.
- Each tick claims up to `worker_batch` incidents with `next_escalation_at = now + page_lease`, then starts an incident only while `now + item budget <= lease end`. Unstarted incidents keep their lease and become due again when it lapses (delay up to `page_lease`, not lost).
- Fencing: `recordStep` and `exhaust` re-read the row under lock and act only if `next_escalation_at` still equals the lease value this worker wrote. A reclaim writes a different value, so a worker that lost its lease records nothing. The lease value is compared as a timestamp, no schema change.
- A shutdown cancels the context; the loop stops between incidents and the one in flight ends within its item budget.
- Remaining double-page window: a worker pages, stalls past the lease, and another worker reclaims before the first records. Both pages carry the same dedup key, so PagerDuty and Opsgenie collapse them. Not eliminated, only bounded to this case.
- Needs owner input: the real worst-case provider latency (`pager_timeout` is provisional), and whether unstarted incidents should be released early instead of waiting for lease expiry.
