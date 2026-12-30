/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD SETTINGS POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Reads and saves the per-tenant build settings in Postgres under the tenant row level security context.
 2. Invariants:
    - Save is compare-and-swap on the stored version: version 0 inserts, a higher version updates only the row the caller saw.
    - Zero inline SQL; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (r *PostgresOrchestratorRepository) GetBuildSettings(ctx context.Context, tenantID string) (contracts.TenantBuildSettings, bool, error) {
	out := contracts.TenantBuildSettings{TenantID: tenantID}
	found := false
	err := instrument.ClientSpan(ctx, "db.select build_settings", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.build_settings", tenantID)
		return mapOrchestratorDBError(r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			scanErr := tx.QueryRowContext(ctx, queries.GetBuildSettings, tenantID).Scan(&out.ImageRepositoryPrefix, &out.KeepImages, &out.Version)
			if errors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			found = scanErr == nil
			return scanErr
		}))
	})
	if err != nil {
		return contracts.TenantBuildSettings{TenantID: tenantID}, false, err
	}
	return out, found, nil
}

func (r *PostgresOrchestratorRepository) SaveBuildSettings(ctx context.Context, s contracts.TenantBuildSettings) error {
	return instrument.ClientSpan(ctx, "db.upsert build_settings", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "UPSERT", "deployment_orchestrator.build_settings", s.TenantID)
		return r.saveBuildSettings(ctx, s)
	})
}

func (r *PostgresOrchestratorRepository) saveBuildSettings(ctx context.Context, s contracts.TenantBuildSettings) error {
	return r.withTenantTx(ctx, s.TenantID, func(tx *sql.Tx) error {
		var res sql.Result
		var err error
		if s.Version == 0 {
			res, err = tx.ExecContext(ctx, queries.InsertBuildSettings, s.TenantID, s.ImageRepositoryPrefix, s.KeepImages)
		} else {
			res, err = tx.ExecContext(ctx, queries.UpdateBuildSettings, s.TenantID, s.ImageRepositoryPrefix, s.Version, s.KeepImages)
		}
		if err != nil {
			return mapOrchestratorDBError(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sharedErrors.NewConflictError(contracts.MsgSettingsStale)
		}
		return nil
	})
}
