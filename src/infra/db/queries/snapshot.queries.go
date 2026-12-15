package queries

const (
	LoadSnapshotSQL = `SELECT payload, scanned_at FROM platform.inventory_snapshots WHERE tenant_id = $1 AND snapshot_key = $2`
	SaveSnapshotSQL = `INSERT INTO platform.inventory_snapshots (tenant_id, snapshot_key, payload, scanned_at)
VALUES ($1, $2, $3::jsonb, now())
ON CONFLICT (tenant_id, snapshot_key) DO UPDATE SET payload = EXCLUDED.payload, scanned_at = EXCLUDED.scanned_at`
	ExpireSnapshotSQL = `UPDATE platform.inventory_snapshots SET scanned_at = 'epoch' WHERE tenant_id = $1 AND snapshot_key = $2`
)
