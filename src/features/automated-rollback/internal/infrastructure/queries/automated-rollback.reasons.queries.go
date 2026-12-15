/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLBACK REASONS SQL (V.3 role 12, D-01)

1. Purpose: union of the global standard reasons and the caller's tenant reasons; idempotent tenant insert.
2. Invariants: tenant statements run under FORCE RLS; zero inline comments below this header.
*/
package queries

const (
	QueryListRollbackReasons = `
SELECT code, display_name, default_mode FROM (
    SELECT code, display_name, default_mode, 0 AS src, sort_order FROM automated_rollback.rollback_reasons WHERE active
    UNION ALL
    SELECT code, display_name, default_mode, 1 AS src, 0 AS sort_order FROM automated_rollback.rollback_tenant_reasons WHERE tenant_id = $1
) r
ORDER BY src, sort_order, code;`

	QueryInsertTenantReason = `
INSERT INTO automated_rollback.rollback_tenant_reasons (tenant_id, code, display_name, default_mode, created_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, code) DO NOTHING;`
)
