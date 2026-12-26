/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED POSTGRES IDEMPOTENCY QUERIES

1. Purpose:
  - Holds all SQL statements operating on platform.idempotency_record so middleware contains zero inline SQL.

2. Invariants:
  - Uses fenced conditional updates (WHERE fence = $N) per AP-41.
  - Zero inline comments inside function bodies (C-01).
*/
package queries

const (
	InsertFreshIdempotencyRecordSQL = `INSERT INTO platform.idempotency_record
		 (principal_id, route_template, idempotency_key, fingerprint, state, fence, lease_until, expires_at)
		 VALUES ($1, $2, $3, $4, 'in_progress', 1, NOW() + make_interval(secs => $5), NOW() + make_interval(secs => $6))
		 ON CONFLICT (principal_id, route_template, idempotency_key) DO NOTHING`

	SelectIdempotencyRecordSQL = `SELECT fingerprint, state, fence, response_status, response_headers::text,
		        response_body, operation_public_id, lease_until, expires_at
		 FROM platform.idempotency_record
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3`

	ReclaimExpiredIdempotencyRecordSQL = `UPDATE platform.idempotency_record
		 SET fingerprint = $4, state = 'in_progress', fence = fence + 1,
		     response_status = NULL, response_headers = '{}'::jsonb, response_body = NULL,
		     operation_public_id = '', lease_until = NOW() + make_interval(secs => $5),
		     expires_at = NOW() + make_interval(secs => $6)
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND expires_at <= NOW() AND state <> 'pending_confirmation'
		 RETURNING fence`

	TakeoverExpiredLeaseIdempotencySQL = `UPDATE platform.idempotency_record
		 SET fence = fence + 1, lease_until = NOW() + make_interval(secs => $4)
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3
		   AND state = 'in_progress' AND lease_until <= NOW()
		 RETURNING fence`

	CompleteIdempotencyRecordSQL = `UPDATE platform.idempotency_record
		 SET state = 'completed', response_status = $5, response_headers = $6::jsonb,
		     response_body = $7, operation_public_id = $8
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`

	MarkPendingIdempotencyRecordSQL = `UPDATE platform.idempotency_record
		 SET state = 'pending_confirmation', operation_public_id = $5
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`

	SelectOperationSQL = `SELECT state, COALESCE(response_status, 0) FROM platform.idempotency_record
		 WHERE principal_id = $1 AND operation_public_id = $2 LIMIT 1`

	ReleaseIdempotencyRecordSQL = `DELETE FROM platform.idempotency_record
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`
)
