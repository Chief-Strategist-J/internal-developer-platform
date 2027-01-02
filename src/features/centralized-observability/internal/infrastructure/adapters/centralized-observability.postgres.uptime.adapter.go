/*
ALGORITHM & ARCHITECTURE BLUEPRINT: UPTIME POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Overview settings and daily rollups; the rollup runs under the worker role.
 2. Invariants:
    - Database text never leaves the adapter. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
)

func (a *OperationsPostgresAdapter) Settings(ctx context.Context, tenantID string) (contracts.OverviewSettings, error) {
	var s contracts.OverviewSettings
	err := a.tenant(ctx, tenantID, "settings", func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.OverviewSettingsGet, tenantID).
			Scan(&s.HostAlertPercent, &s.HostTopN, &s.SlowRatioPercent, &s.RegionDegradedPercent)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return s, err
}

func (a *OperationsPostgresAdapter) SaveSettings(ctx context.Context, tenantID string, s contracts.OverviewSettings) error {
	return a.tenant(ctx, tenantID, "save_settings", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ConnectionEnsureTenant, tenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.OverviewSettingsPut, tenantID, s.HostAlertPercent, s.HostTopN, s.SlowRatioPercent, s.RegionDegradedPercent)
		return err
	})
}

func (a *OperationsPostgresAdapter) CheckedServices(ctx context.Context, since time.Time) ([]contracts.SLOThreshold, error) {
	out := []contracts.SLOThreshold{}
	err := a.run(ctx, "checked_services", db.FeatureTxScope{Role: operationsWorkerRole, Platform: true}, func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.UptimeCheckedServices, since)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var s contracts.SLOThreshold
			if err := rows.Scan(&s.TenantID, &s.Service); err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

func (a *OperationsPostgresAdapter) RollupUptime(ctx context.Context, since time.Time, slo []contracts.SLOThreshold) error {
	thresholds, err := json.Marshal(append([]contracts.SLOThreshold{}, slo...))
	if err != nil {
		return err
	}
	return a.run(ctx, "rollup_uptime", db.FeatureTxScope{Role: operationsWorkerRole, Platform: true}, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.UptimeRollup, since, string(thresholds))
		return err
	})
}

func (a *OperationsPostgresAdapter) Uptime(ctx context.Context, tenantID string, from time.Time) ([]contracts.UptimeRow, error) {
	out := []contracts.UptimeRow{}
	err := a.tenant(ctx, tenantID, "uptime", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.UptimeList, tenantID, from)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var r contracts.UptimeRow
			if err := rows.Scan(&r.Service, &r.Day, &r.TotalChecks, &r.FailedChecks, &r.SlowChecks, &r.DowntimeSeconds, &r.P95Ms); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}
