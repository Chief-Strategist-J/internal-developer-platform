package adapters

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/lib/pq"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	queries "internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func recordEvent(rec contracts.DNSRecord, change string) ports.DomainOutboxEvent {
	return ports.DomainOutboxEvent{
		AggregateType: "dns_record", AggregateID: rec.ID, EventType: "service-catalog.dns_record." + change + ".v1",
		Payload: map[string]any{"recordId": rec.ID, "domainId": rec.DomainID, "state": rec.State},
	}
}

func insertRecord(ctx context.Context, tx *sql.Tx, tenantID string, rec contracts.DNSRecord) error {
	id, err := uuid.NewV7()
	if err != nil {
		return instrument.FromExternal(err)
	}
	if _, err := tx.ExecContext(ctx, queries.InsertDNSRecord, tenantID, id.String(), rec.ID, rec.DomainID,
		rec.Name, rec.Type, rec.TTL, rec.Ownership, rec.State); err != nil {
		return mapDomainSQLError(err)
	}
	return insertRecordValues(ctx, tx, tenantID, rec)
}

func insertRecordValues(ctx context.Context, tx *sql.Tx, tenantID string, rec contracts.DNSRecord) error {
	for position, value := range rec.Values {
		if _, err := tx.ExecContext(ctx, queries.InsertDNSRecordValue, tenantID, rec.ID, position, value); err != nil {
			return mapDomainSQLError(err)
		}
	}
	return nil
}

func scanRecord(row domainRowScanner) (contracts.DNSRecord, error) {
	var r contracts.DNSRecord
	err := row.Scan(&r.ID, &r.DomainID, &r.Type, &r.Name, &r.TTL, &r.Ownership, &r.State, &r.Version, pq.Array(&r.Values))
	return r, err
}

func (a *PostgresServiceCatalogAdapter) CreateRecord(ctx context.Context, tenantID string, rec contracts.DNSRecord) error {
	return instrument.ClientSpan(ctx, "db.insert dns_record", func(ctx context.Context) error {
		return a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			if err := insertRecord(ctx, tx, tenantID, rec); err != nil {
				return err
			}
			return insertDomainOutboxInTx(ctx, tx, tenantID, recordEvent(rec, "created"))
		})
	})
}

func (a *PostgresServiceCatalogAdapter) GetRecord(ctx context.Context, key ports.DomainKey, recordID string) (contracts.DNSRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select dns_record", func(ctx context.Context) (contracts.DNSRecord, error) {
		var out contracts.DNSRecord
		err := a.withDomainTx(ctx, key.TenantID, func(tx *sql.Tx) error {
			rec, err := scanRecord(tx.QueryRowContext(ctx, queries.SelectDNSRecord, key.TenantID, key.DomainID, recordID))
			if errors.Is(err, sql.ErrNoRows) {
				return instrument.FromExternal(sharedErrors.NewNotFoundError("DNS record not found"))
			}
			out = rec
			return mapDomainSQLError(err)
		})
		return out, err
	})
}

func (a *PostgresServiceCatalogAdapter) ListDomainRecords(ctx context.Context, key ports.DomainKey, page ports.PageQuery) ([]contracts.DNSRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select dns_records", func(ctx context.Context) ([]contracts.DNSRecord, error) {
		items := []contracts.DNSRecord{}
		err := a.withDomainTx(ctx, key.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListDNSRecords, key.TenantID, key.DomainID, page.LastID, page.Limit+1)
			if err != nil {
				return mapDomainSQLError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				rec, err := scanRecord(rows)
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

func (a *PostgresServiceCatalogAdapter) UpdateRecord(ctx context.Context, tenantID string, rec contracts.DNSRecord) (contracts.DNSRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.update dns_record", func(ctx context.Context) (contracts.DNSRecord, error) {
		err := a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			err := tx.QueryRowContext(ctx, queries.UpdateDNSRecord, tenantID, rec.ID, rec.TTL, rec.State, rec.Version).Scan(&rec.Version)
			if errors.Is(err, sql.ErrNoRows) {
				return staleVersion()
			}
			if err != nil {
				return mapDomainSQLError(err)
			}
			if _, err := tx.ExecContext(ctx, queries.DeleteOneRecordValues, tenantID, rec.ID); err != nil {
				return mapDomainSQLError(err)
			}
			if err := insertRecordValues(ctx, tx, tenantID, rec); err != nil {
				return err
			}
			return insertDomainOutboxInTx(ctx, tx, tenantID, recordEvent(rec, "updated"))
		})
		return rec, err
	})
}

func (a *PostgresServiceCatalogAdapter) DeleteRecord(ctx context.Context, key ports.DomainKey, rec contracts.DNSRecord) error {
	return instrument.ClientSpan(ctx, "db.delete dns_record", func(ctx context.Context) error {
		return a.withDomainTx(ctx, key.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.DeleteOneRecordValues, key.TenantID, rec.ID); err != nil {
				return mapDomainSQLError(err)
			}
			if err := expectOneRow(tx.ExecContext(ctx, queries.DeleteDNSRecord, key.TenantID, rec.ID, rec.Version)); err != nil {
				return err
			}
			return insertDomainOutboxInTx(ctx, tx, key.TenantID, recordEvent(rec, "deleted"))
		})
	})
}
