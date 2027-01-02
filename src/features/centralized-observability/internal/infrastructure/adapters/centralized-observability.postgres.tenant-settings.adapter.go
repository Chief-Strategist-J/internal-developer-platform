/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT SETTINGS ADAPTER

  - Reads and writes run inside the tenant row-level security scope; the listing runs as the worker role.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (a *OperationsPostgresAdapter) TelemetryAddresses(ctx context.Context, tenantID string) (contracts.TelemetryAddresses, error) {
	var out contracts.TelemetryAddresses
	err := a.tenant(ctx, tenantID, "telemetry_addresses", func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.TelemetryAddressesGet, tenantID).Scan(&out.LokiURL, &out.TempoURL, &out.PrometheusURL, &out.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return out, err
}

type versionedWrite struct{ tenantID, op, query string }

func (a *OperationsPostgresAdapter) saveVersioned(ctx context.Context, w versionedWrite, e contracts.AuditEntry, args ...any) (int64, error) {
	var version int64
	err := a.tenant(ctx, w.tenantID, w.op, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ConnectionEnsureTenant, w.tenantID); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, w.query, args...).Scan(&version)
		if errors.Is(err, sql.ErrNoRows) {
			return sharedErrors.NewPreconditionFailedError(contracts.MsgResourceStale)
		}
		if err != nil {
			return err
		}
		return recordAudit(ctx, tx, w.tenantID, e)
	})
	return version, err
}

func (a *OperationsPostgresAdapter) SaveTelemetryAddresses(ctx context.Context, tenantID string, in contracts.TelemetryAddressesInput, version int64, e contracts.AuditEntry) (int64, error) {
	return a.saveVersioned(ctx, versionedWrite{tenantID, "save_telemetry_addresses", queries.TelemetryAddressesPut}, e, tenantID, in.LokiURL, in.TempoURL, in.PrometheusURL, version)
}

func (a *OperationsPostgresAdapter) SaveCheckDefaults(ctx context.Context, tenantID string, in contracts.CheckDefaultsInput, version int64, e contracts.AuditEntry) (int64, error) {
	return a.saveVersioned(ctx, versionedWrite{tenantID, "save_check_defaults", queries.CheckDefaultsPut}, e, tenantID,
		in.PeriodSeconds, in.TimeoutSeconds, in.FailureThreshold, in.SuccessThreshold, in.TCPPort, version)
}

func scanCheckDefaults(row interface{ Scan(...any) error }) (d contracts.CheckDefaults, err error) {
	err = row.Scan(&d.TenantID, &d.PeriodSeconds, &d.TimeoutSeconds, &d.FailureThreshold, &d.SuccessThreshold, &d.TCPPort, &d.Version)
	return d, err
}

func (a *OperationsPostgresAdapter) CheckDefaults(ctx context.Context, tenantID string) (contracts.CheckDefaults, error) {
	var out contracts.CheckDefaults
	err := a.tenant(ctx, tenantID, "check_defaults", func(ctx context.Context, tx *sql.Tx) error {
		found, err := scanCheckDefaults(tx.QueryRowContext(ctx, queries.CheckDefaultsGet, tenantID))
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		out = found
		return err
	})
	return out, err
}

func (a *OperationsPostgresAdapter) AllCheckDefaults(ctx context.Context, afterTenant string, limit int) ([]contracts.CheckDefaults, error) {
	out := []contracts.CheckDefaults{}
	err := a.run(ctx, "all_check_defaults", db.FeatureTxScope{Role: platformWorkerRole, Platform: true}, func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.CheckDefaultsAll, afterTenant, limit)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			d, err := scanCheckDefaults(rows)
			if err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}
