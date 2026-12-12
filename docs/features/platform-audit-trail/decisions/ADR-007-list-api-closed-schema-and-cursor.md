# ADR-007: `GET /api/v1/audit/events` Is a Closed, Fail-Closed Keyset List

- **Status:** Accepted (`2026-12-12`)
- **Register:** `AP-06`, `AP-21`, `AP-50`, `API-EC-25` to `API-EC-28`, `AG-02`
- **Reversibility:** Reversible (response contract is v1; tightening later is a breaking change)

- **Context:**
  The first list handler silently capped `limit`, ignored unknown parameters, answered 503 for any non-application error, returned an empty page for a cursor whose event was gone, and signed cursors with sort key `id` while SQL ordered by `(occurred_at, id)`.
- **Decision:**
  1. The query is a closed schema: only `limit` and `cursor`, each at most once. Anything else is `400 VALIDATION_FAILED` with `errors[].pointer` `/query/<name>` and rule `AP-06`.
  2. No silent cap. `limit` is validated by the pagination middleware against `api.page` (`default_limit`, `max_limit`); above max is `400` (`API-EC-28`). The handler constant `MaxListLimit` is deleted; the OpenAPI default and maximum are checked against `config/default.yaml` by a test.
  3. Cursors carry sort key `occurred_at,id` (`contracts.ListSortKey`), identical to the SQL `ORDER BY` and the memory adapter. A cursor with another sort key is `400 CURSOR_INVALID`.
  4. A cursor whose event does not exist for the tenant is `400 CURSOR_INVALID` in both adapters (`contracts.ErrCursorNotFound`, an invalid-kind port error). Postgres checks existence in the same tenant transaction before the keyset query. Audit rows are never deleted inside the hot retention window, so a missing row means a forged, foreign or expired cursor.
  5. Error mapping: an `ApplicationError` is returned as is; `ErrCursorNotFound` is `CURSOR_INVALID`; a request deadline is `504 DEADLINE_EXCEEDED`; a port error of kind unavailable (including the store kill switch and DB timeouts) is `503 DEPENDENCY_UNAVAILABLE` with `Retry-After`; everything else is `500 INTERNAL_ERROR` with a fixed message and no cause.
  6. The index `idx_audit_events_tenant_time (tenant_id, occurred_at, id)` already matches the filter and order of the keyset query, so no migration and no `schema.lock` change.
  7. Rate-limit and deadline classes are documented as `read` and marked provisional: no audit-specific class is configured, the platform-wide `api.rate_limit` and server timeouts apply.
- **Consequences:**
  - Clients that sent extra parameters or relied on capping now get 400.
  - Cursors issued before this change (sort key `id`) are rejected once; clients restart paging.
  - A row inserted with an `occurred_at` earlier than the cursor position after paging started is not returned in that walk (it did not exist when paging began); no row is returned twice.
