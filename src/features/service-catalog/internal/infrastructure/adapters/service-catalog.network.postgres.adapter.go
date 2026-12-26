package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	queries "internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func staleVersion() error {
	return instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match does not match the current version"))
}

func domainNotFound() error {
	return instrument.FromExternal(sharedErrors.NewNotFoundError("domain not found"))
}

func expectOneRow(res sql.Result, err error) error {
	if err != nil {
		return mapDomainSQLError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return mapDomainSQLError(err)
	}
	if affected != 1 {
		return staleVersion()
	}
	return nil
}

func scanNetworkDomain(row domainRowScanner) (contracts.NetworkDomain, error) {
	var d contracts.NetworkDomain
	var raw []byte
	err := row.Scan(&d.ID, &d.AppID, &d.Hostname, &d.Environment, &d.TargetPort, &d.Status, &d.DNSProvider, &d.DNSZoneRef,
		&d.CloudConnectionID, &d.GatewayID, &d.Primary, &d.RedirectToHTTPS, &d.Version, &d.CreatedAt, &d.UpdatedAt, &raw)
	if err != nil {
		return d, err
	}
	return d, instrument.FromExternal(json.Unmarshal(raw, &d.Verification))
}

func clearPrimary(ctx context.Context, tx *sql.Tx, tenantID string, d contracts.NetworkDomain) error {
	if !d.Primary || d.AppID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, queries.ClearPrimaryDomainForAppEnv, tenantID, d.AppID, d.Environment)
	return mapDomainSQLError(err)
}

func (a *PostgresServiceCatalogAdapter) CreateNetworkDomain(ctx context.Context, tenantID string, d contracts.NetworkDomain) error {
	return instrument.ClientSpan(ctx, "db.insert network_domain", func(ctx context.Context) error {
		return a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			if err := clearPrimary(ctx, tx, tenantID, d); err != nil {
				return err
			}
			if err := insertNetworkDomain(ctx, tx, tenantID, d); err != nil {
				return err
			}
			return insertDomainOutboxInTx(ctx, tx, tenantID, ports.DomainOutboxEvent{
				AggregateType: "app_domain", AggregateID: d.ID, EventType: "service_catalog.domain.created",
				Payload: map[string]any{"domainId": d.ID},
			})
		})
	})
}

func insertNetworkDomain(ctx context.Context, tx *sql.Tx, tenantID string, d contracts.NetworkDomain) error {
	_, err := tx.ExecContext(ctx, queries.InsertNetworkDomain,
		tenantID, d.ID, d.AppID, d.Hostname, d.Environment, d.TargetPort, d.Status, jsonStringOrNull(d.Verification, "{}"),
		d.Primary, d.RedirectToHTTPS, d.DNSProvider, d.DNSZoneRef, d.CloudConnectionID, d.Version, d.CreatedAt)
	return mapDomainSQLError(err)
}

func (a *PostgresServiceCatalogAdapter) GetNetworkDomain(ctx context.Context, key ports.DomainKey) (contracts.NetworkDomain, error) {
	return instrument.ClientSpanResult(ctx, "db.select network_domain", func(ctx context.Context) (contracts.NetworkDomain, error) {
		var out contracts.NetworkDomain
		err := a.withDomainTx(ctx, key.TenantID, func(tx *sql.Tx) error {
			rec, err := scanNetworkDomain(tx.QueryRowContext(ctx, queries.SelectNetworkDomain, key.TenantID, key.DomainID))
			if errors.Is(err, sql.ErrNoRows) {
				return domainNotFound()
			}
			out = rec
			return mapDomainSQLError(err)
		})
		return out, err
	})
}

func (a *PostgresServiceCatalogAdapter) ListNetworkDomains(ctx context.Context, tenantID string, page ports.PageQuery) ([]contracts.NetworkDomain, error) {
	return instrument.ClientSpanResult(ctx, "db.select network_domains", func(ctx context.Context) ([]contracts.NetworkDomain, error) {
		items := []contracts.NetworkDomain{}
		err := a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListNetworkDomains, tenantID, page.LastID, page.Limit+1)
			if err != nil {
				return mapDomainSQLError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				rec, err := scanNetworkDomain(rows)
				if err != nil {
					return mapDomainSQLError(err)
				}
				items = append(items, rec)
			}
			return mapDomainSQLError(rows.Err())
		})
		return items, err
	})
}

func (a *PostgresServiceCatalogAdapter) UpdateNetworkDomain(ctx context.Context, tenantID string, d contracts.NetworkDomain, event ports.DomainOutboxEvent) (contracts.NetworkDomain, error) {
	return instrument.ClientSpanResult(ctx, "db.update network_domain", func(ctx context.Context) (contracts.NetworkDomain, error) {
		err := a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			if err := clearPrimaryForUpdate(ctx, tx, tenantID, d); err != nil {
				return err
			}
			err := tx.QueryRowContext(ctx, queries.UpdateNetworkDomain, tenantID, d.ID, d.TargetPort, d.Status,
				jsonStringOrNull(d.Verification, "{}"), d.Primary, d.RedirectToHTTPS, d.DNSProvider, d.DNSZoneRef,
				d.CloudConnectionID, d.GatewayID, d.Version).Scan(&d.Version, &d.UpdatedAt)
			if errors.Is(err, sql.ErrNoRows) {
				return staleVersion()
			}
			if err != nil {
				return mapDomainSQLError(err)
			}
			return insertDomainOutboxInTx(ctx, tx, tenantID, event)
		})
		return d, err
	})
}

func clearPrimaryForUpdate(ctx context.Context, tx *sql.Tx, tenantID string, d contracts.NetworkDomain) error {
	var version int64
	err := tx.QueryRowContext(ctx, queries.LockNetworkDomain, tenantID, d.ID).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return domainNotFound()
	}
	if err != nil {
		return mapDomainSQLError(err)
	}
	if version != d.Version {
		return staleVersion()
	}
	return clearPrimary(ctx, tx, tenantID, d)
}

func (a *PostgresServiceCatalogAdapter) DeleteNetworkDomain(ctx context.Context, key ports.DomainKey, version int64, event ports.DomainOutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.delete network_domain", func(ctx context.Context) error {
		return a.withDomainTx(ctx, key.TenantID, func(tx *sql.Tx) error {
			if err := refusePublishedRecords(ctx, tx, key); err != nil {
				return err
			}
			for _, query := range []string{queries.DeleteDomainRecordValues, queries.DeleteDomainRecords, queries.DeleteCertificateByDomain} {
				if _, err := tx.ExecContext(ctx, query, key.TenantID, key.DomainID); err != nil {
					return mapDomainSQLError(err)
				}
			}
			if err := expectOneRow(tx.ExecContext(ctx, queries.DeleteNetworkDomain, key.TenantID, key.DomainID, version)); err != nil {
				return err
			}
			return insertDomainOutboxInTx(ctx, tx, key.TenantID, event)
		})
	})
}

func refusePublishedRecords(ctx context.Context, tx *sql.Tx, key ports.DomainKey) error {
	var locked int64
	err := tx.QueryRowContext(ctx, queries.LockNetworkDomain, key.TenantID, key.DomainID).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return domainNotFound()
	}
	if err != nil {
		return mapDomainSQLError(err)
	}
	var count int
	if err := tx.QueryRowContext(ctx, queries.CountPublishedRecords, key.TenantID, key.DomainID).Scan(&count); err != nil {
		return mapDomainSQLError(err)
	}
	if count > 0 {
		return instrument.FromExternal(sharedErrors.NewConflictError("delete the published DNS records of this domain first"))
	}
	return nil
}

func (a *PostgresServiceCatalogAdapter) CountPublishedRecords(ctx context.Context, key ports.DomainKey) (int, error) {
	return instrument.ClientSpanResult(ctx, "db.count dns_records", func(ctx context.Context) (int, error) {
		var count int
		err := a.withDomainTx(ctx, key.TenantID, func(tx *sql.Tx) error {
			return mapDomainSQLError(tx.QueryRowContext(ctx, queries.CountPublishedRecords, key.TenantID, key.DomainID).Scan(&count))
		})
		return count, err
	})
}

func (a *PostgresServiceCatalogAdapter) GetCertificateStatus(ctx context.Context, key ports.DomainKey) (contracts.CertificateStatusView, error) {
	return instrument.ClientSpanResult(ctx, "db.select certificate_status", func(ctx context.Context) (contracts.CertificateStatusView, error) {
		view := contracts.CertificateStatusView{DomainID: key.DomainID}
		err := a.withDomainTx(ctx, key.TenantID, func(tx *sql.Tx) error {
			err := tx.QueryRowContext(ctx, queries.SelectDomainCertificateStatus, key.TenantID, key.DomainID).
				Scan(&view.Status, &view.NotAfter, &view.FailureMessage)
			if errors.Is(err, sql.ErrNoRows) {
				return domainNotFound()
			}
			return mapDomainSQLError(err)
		})
		return view, err
	})
}
