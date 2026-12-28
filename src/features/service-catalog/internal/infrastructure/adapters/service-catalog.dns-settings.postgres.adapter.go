package adapters

import (
	"context"
	"database/sql"
	"errors"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func actorID(ctx context.Context) string {
	if subject := middleware.GetSubjectFromContext(ctx); subject != nil {
		return subject.ID
	}
	return ""
}

func (a *PostgresServiceCatalogAdapter) GetDNSSettings(ctx context.Context, tenantID string) (contracts.DNSSettings, error) {
	return instrument.ClientSpanResult(ctx, "db.select dns_settings", func(ctx context.Context) (contracts.DNSSettings, error) {
		var out contracts.DNSSettings
		err := a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			err := tx.QueryRowContext(ctx, queries.SelectDNSSettings, tenantID).Scan(
				&out.RequestsPerSecond, &out.Route53SigningRegion, &out.ReconcileAfterSeconds, &out.ReconcileBatchSize, &out.Version)
			if errors.Is(err, sql.ErrNoRows) {
				return instrument.FromExternal(sharedErrors.NewNotFoundError("DNS settings are not set"))
			}
			return mapDomainSQLError(err)
		})
		return out, err
	})
}

func (a *PostgresServiceCatalogAdapter) SaveDNSSettings(ctx context.Context, tenantID string, in contracts.DNSSettings) (contracts.DNSSettings, error) {
	return instrument.ClientSpanResult(ctx, "db.upsert dns_settings", func(ctx context.Context) (contracts.DNSSettings, error) {
		err := a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			query, args := queries.InsertDNSSettings, []any{tenantID, in.RequestsPerSecond, in.Route53SigningRegion, in.ReconcileAfterSeconds, in.ReconcileBatchSize}
			if in.Version > 0 {
				query, args = queries.UpdateDNSSettings, append(args, in.Version)
			}
			err := tx.QueryRowContext(ctx, query, args...).Scan(&in.Version)
			if errors.Is(err, sql.ErrNoRows) {
				return instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match does not match the current version"))
			}
			return mapDomainSQLError(err)
		})
		return in, err
	})
}

func (a *PostgresServiceCatalogAdapter) ListUnsettledRecords(ctx context.Context) ([]ports.UnsettledRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select unsettled_dns_records", func(ctx context.Context) ([]ports.UnsettledRecord, error) {
		tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, mapDomainSQLError(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.RelayReadScope); err != nil {
			return nil, mapDomainSQLError(err)
		}
		return scanUnsettled(tx.QueryContext(ctx, queries.ListUnsettledDNSRecords))
	})
}

func scanUnsettled(rows *sql.Rows, err error) ([]ports.UnsettledRecord, error) {
	if err != nil {
		return nil, mapDomainSQLError(err)
	}
	defer func() { _ = rows.Close() }()
	items := []ports.UnsettledRecord{}
	for rows.Next() {
		var item ports.UnsettledRecord
		if err := rows.Scan(&item.Key.TenantID, &item.Key.DomainID, &item.RecordID); err != nil {
			return nil, mapDomainSQLError(err)
		}
		items = append(items, item)
	}
	return items, mapDomainSQLError(rows.Err())
}
