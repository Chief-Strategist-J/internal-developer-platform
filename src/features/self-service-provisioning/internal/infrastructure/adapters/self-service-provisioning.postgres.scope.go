/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING TX SCOPE HELPER (DC-72, DC-170)

 1. Role:
    - Starts every self_service_provisioning query/mutation inside db.BeginFeatureTx using svc_self_service_provisioning.
 2. Invariants:
    - Resolves tenant from explicit argument or verified request/platform scope; fails closed when absent.
    - Zero inline comments below this header (C-01).
*/
package adapters

import (
	"context"
	"database/sql"
	"strings"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	sspDBSchema = "self_service_provisioning"
	sspDBRole   = "svc_self_service_provisioning"
)

func beginSSPFeatureTx(ctx context.Context, conn *sql.DB, tenantID string) (*sql.Tx, error) {
	trimmed := strings.TrimSpace(tenantID)
	if trimmed != "" {
		tx, err := db.BeginFeatureTx(ctx, conn, db.FeatureTxScope{Schema: sspDBSchema, Role: sspDBRole, TenantID: trimmed})
		return tx, contracts.WithCause(err, instrument.FromExternal(err))
	}
	sc, err := db.ScopeFromContext(ctx)
	if err != nil {
		return nil, contracts.WithCause(err, instrument.FromExternal(err))
	}
	tx, err := db.BeginFeatureTx(ctx, conn, db.FeatureTxScope{Schema: sspDBSchema, Role: sspDBRole, TenantID: sc.TenantID, Platform: sc.Platform})
	return tx, contracts.WithCause(err, instrument.FromExternal(err))
}
