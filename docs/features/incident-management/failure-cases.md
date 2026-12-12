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
