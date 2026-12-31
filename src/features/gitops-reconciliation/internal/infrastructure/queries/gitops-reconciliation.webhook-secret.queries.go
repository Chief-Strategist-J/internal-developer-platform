package queries

const (
	WebhookSecretFind = `SELECT tenant_id, secret_ref, version, updated_at FROM gitops_reconciliation.webhook_secrets WHERE tenant_id = $1`
	WebhookSecretList = `SELECT tenant_id, secret_ref FROM gitops_reconciliation.webhook_secrets WHERE secret_ref <> '' ORDER BY tenant_id`
	// A removed row is revived; a saved one is left alone, so a concurrent first save affects no row.
	WebhookSecretCreate = `INSERT INTO gitops_reconciliation.webhook_secrets AS s (tenant_id, secret_ref) VALUES ($1, $2)
	ON CONFLICT (tenant_id) DO UPDATE SET secret_ref = EXCLUDED.secret_ref, version = s.version + 1, updated_at = NOW() WHERE s.secret_ref = ''`
	WebhookSecretReplace = `UPDATE gitops_reconciliation.webhook_secrets SET secret_ref = $2, version = version + 1, updated_at = NOW() WHERE tenant_id = $1 AND version = $3 AND secret_ref <> ''`
)
