/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ALERT ACKNOWLEDGEMENT QUERIES (V.3 role 12)

  - The first acknowledgement of one firing of an alert wins; repeating it changes nothing.
  - Zero inline comments below this header.
*/
package queries

const (
	AlertAckList = `SELECT alert_id, starts_at, actor_id, comment, created_at
FROM centralized_observability.alert_acknowledgements WHERE tenant_id = $1`
	AlertAckInsert = `INSERT INTO centralized_observability.alert_acknowledgements (tenant_id, alert_id, starts_at, actor_id, comment)
VALUES ($1, $2, $3, $4, $5) ON CONFLICT (tenant_id, alert_id, starts_at) DO NOTHING`
)
