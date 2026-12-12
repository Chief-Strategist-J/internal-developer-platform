# Incident Management — Failure Cases (Phase 0)

| Case | Behaviour | Operator action |
| --- | --- | --- |
| Bad or missing webhook token | 401, nothing stored | Check `INCIDENT_WEBHOOK_TOKENS` and the Alertmanager `authorization` block. Entries with tokens under 32 characters are ignored |
| Database down on ingest | 500, Alertmanager retries | Restore the database |
| Delivery fails to process | Attempts counted; after 5 the row stays unprocessed and is skipped | Inspect `webhook_inbox` rows with `attempts >= 5`. No alert or dead-letter tooling exists yet |
| Provider down or 4xx/5xx | 3 attempts, 30 s apart, then the next tier | Watch `page_failed` timeline entries and `incident worker tick failed` logs |
| No pager target configured | Same as provider failure; the incident stays `declared` | Set `INCIDENT_PAGER_TARGETS` |
| All tiers exhausted | `escalation_exhausted` entry; no further pages | Page by hand. Nothing alerts on this entry yet |
| Worker crashes mid-page | Lease expires after 60 s, same dedup key is resent | None |
| Acknowledge races escalation | The step is recorded only if state, tier and severity are unchanged; a page already in flight may still arrive | None |
| Acknowledged in PagerDuty/Opsgenie only | This service still escalates | Acknowledge through `POST /api/v1/incidents:acknowledge` |
| Stale `If-Match` | 412 | List again and retry |
| Alert resolved by Alertmanager | Recorded on the timeline; the incident stays open until a commander resolves it | Resolve after confirming recovery |

## Runbook: provider unavailable
1. Confirm on the provider status page. 2. Page the on-call by phone. 3. Once it recovers, unacknowledged
incidents that still have a tier left are paged automatically.

## Lease, overrun and shutdown cases
| Case | Behaviour | Action |
|---|---|---|
| Startup with `page_lease` below targets x `pager_timeout`, or shutdown deadline below the same product | Module build fails with a named error; the process does not start | Raise the lease or shutdown deadline, or lower `pager_timeout` |
| Tick overrun (slow provider, many incidents) | The loop stops starting incidents once `now + targets x pager_timeout` passes the lease end. Unstarted incidents are paged on a later tick after their lease lapses | None. Watch `incident worker tick failed` and page latency |
| Stale worker after lease loss | Another worker reclaimed the incident; the first worker's `recordStep` sees a different lease value and writes nothing. The provider receives the same dedup key twice and collapses it | None |
| Shutdown mid-tick | Context cancels; no new incident starts; the in-flight one finishes within one item budget, which startup validation keeps below the stop deadline | None |
| Lease lapses with no other worker | The row is still fenced by value, so the original worker may still record its step | None |
