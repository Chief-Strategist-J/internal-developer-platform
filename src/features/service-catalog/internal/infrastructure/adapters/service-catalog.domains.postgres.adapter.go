/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG APP DOMAINS POSTGRES ADAPTER (V.3 role 09)

 1. Role:
    - Implements AppDomainRepositoryPort against PostgreSQL service_catalog schema with FORCE RLS.
 2. Invariants:
    - Zero inline SQL (SQL-0); maps sc_domains_hostname_uk to DuplicateResourceError (409).
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"time"

	"internal-developer-platform/src/infra/effect"

	"github.com/google/uuid"
	"github.com/lib/pq"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	catalogQueries "internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (a *PostgresServiceCatalogAdapter) withDomainTx(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: catalogDBSchema, Role: catalogDBRole, TenantID: tenantID})
	if err != nil {
		return instrument.FromExternal(errors.Join(sharedErrors.NewInternalError("domain transaction begin failed"), err))
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, catalogQueries.SetActor, actorID(ctx)); err != nil {
		return mapDomainSQLError(err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return instrument.FromExternal(errors.Join(sharedErrors.NewInternalError("domain transaction commit failed"), err))
	}
	return nil
}

func mapDomainSQLError(err error) error {
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		if pqErr.Constraint == "domain_dns_records_name_type_uk" {
			return instrument.FromExternal(errors.Join(sharedErrors.NewDuplicateResourceError("a record with this name and type already exists", "name"), err))
		}
		if pqErr.Code == "23503" {
			return instrument.FromExternal(errors.Join(sharedErrors.NewConflictError("delete the DNS records of this domain first"), err))
		}
		if pqErr.Constraint == "sc_domains_hostname_uk" || pqErr.Code == "23505" {
			return instrument.FromExternal(errors.Join(sharedErrors.NewDuplicateResourceError("domain hostname is already registered", "hostname"), err))
		}
		if pqErr.Code == "23514" || pqErr.Code == "23502" {
			return instrument.FromExternal(errors.Join(sharedErrors.NewValidationError(pqErr.Message), err))
		}
	}
	return instrument.FromExternal(errors.Join(sharedErrors.NewInternalError("domain database operation failed"), err))
}

func insertDomainOutboxInTx(ctx context.Context, tx *sql.Tx, tenantID string, evt ports.DomainOutboxEvent) error {
	if evt.EventType == "" {
		return nil
	}
	return instrument.ClientSpan(ctx, "db.insert outbox", func(ctx context.Context) error {
		eventID := uuid.NewString()
		b, _ := json.Marshal(eventData(ctx, eventID, tenantID, evt.Payload))
		carrier := map[string]string{}
		instrument.InjectMap(ctx, carrier)
		headers, _ := json.Marshal(carrier)
		_, err := tx.ExecContext(ctx, catalogQueries.InsertDomainOutbox, eventID, tenantID, evt.AggregateType, evt.AggregateID, evt.EventType, string(b), string(headers))
		return mapDomainSQLError(err)
	})
}

func eventData(ctx context.Context, eventID, tenantID string, payload map[string]any) map[string]any {
	data := map[string]any{"eventId": eventID, "occurredAt": time.Now().UTC().Format(time.RFC3339Nano), "tenantId": tenantID, "traceId": instrument.TraceID(ctx)}
	maps.Copy(data, payload)
	return data
}

func jsonStringOrNull(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func (a *PostgresServiceCatalogAdapter) CountDomainsByApp(ctx context.Context, tenantID, appID string) (int, error) {
	return instrument.ClientSpanResult(ctx, "db.count app_domains", func(ctx context.Context) (int, error) {
		var total int
		err := a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			return mapDomainSQLError(tx.QueryRowContext(ctx, catalogQueries.CountDomainsForApp, tenantID, appID).Scan(&total))
		})
		return total, err
	})
}

func (a *PostgresServiceCatalogAdapter) CreateDomain(ctx context.Context, dom catalogContracts.AppDomain, evt ports.DomainOutboxEvent) (catalogContracts.AppDomain, error) {
	return instrument.ClientSpanResult(ctx, "db.insert app_domains", func(ctx context.Context) (catalogContracts.AppDomain, error) {
		err := a.withDomainTx(ctx, dom.TenantID, func(tx *sql.Tx) error {
			if dom.Primary {
				if _, err := tx.ExecContext(ctx, catalogQueries.ClearPrimaryDomainForAppEnv, dom.TenantID, dom.AppID, dom.Environment); err != nil {
					return mapDomainSQLError(err)
				}
			}
			if _, err := tx.ExecContext(ctx, catalogQueries.InsertAppDomain,
				dom.TenantID, dom.ID, dom.AppID, dom.Hostname, dom.Environment, dom.TargetPort, dom.Status,
				jsonStringOrNull(dom.Verification, "{}"), jsonStringOrNull(dom.SSL, "null"),
				dom.Primary, dom.RedirectToHTTPS, dom.Version, dom.CreatedAt, dom.UpdatedAt); err != nil {
				return mapDomainSQLError(err)
			}
			return insertDomainOutboxInTx(ctx, tx, dom.TenantID, evt)
		})
		return dom, err
	})
}

func (a *PostgresServiceCatalogAdapter) GetDomainByID(ctx context.Context, tenantID, appID, domainID string) (catalogContracts.AppDomain, error) {
	return instrument.ClientSpanResult(ctx, "db.select app_domains", func(ctx context.Context) (catalogContracts.AppDomain, error) {
		var out catalogContracts.AppDomain
		err := a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			d, sErr := scanDomainRow(tx.QueryRowContext(ctx, catalogQueries.SelectAppDomainByID, tenantID, appID, domainID))
			if errors.Is(sErr, sql.ErrNoRows) {
				return instrument.FromExternal(sharedErrors.NewNotFoundError("application domain not found"))
			}
			if sErr != nil {
				return mapDomainSQLError(sErr)
			}
			out = d
			return nil
		})
		return out, err
	})
}

func (a *PostgresServiceCatalogAdapter) ListDomains(ctx context.Context, f catalogContracts.DomainListFilter) ([]catalogContracts.AppDomain, error) {
	return instrument.ClientSpanResult(ctx, "db.select app_domains", func(ctx context.Context) ([]catalogContracts.AppDomain, error) {
		items := []catalogContracts.AppDomain{}
		err := a.withDomainTx(ctx, f.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, catalogQueries.ListAppDomainsCursor, f.TenantID, f.AppID, f.Environment, f.Status, f.LastID, f.Limit+1)
			if err != nil {
				return mapDomainSQLError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				item, sErr := scanDomainRow(rows)
				if sErr != nil {
					return mapDomainSQLError(sErr)
				}
				items = append(items, item)
			}
			return mapDomainSQLError(rows.Err())
		})
		return items, err
	})
}

func (a *PostgresServiceCatalogAdapter) UpdateDomain(ctx context.Context, dom catalogContracts.AppDomain, expectedVersion int64, evt ports.DomainOutboxEvent) (catalogContracts.AppDomain, error) {
	return instrument.ClientSpanResult(ctx, "db.update app_domains", func(ctx context.Context) (catalogContracts.AppDomain, error) {
		err := a.withDomainTx(ctx, dom.TenantID, func(tx *sql.Tx) error {
			if dom.Primary {
				if _, err := tx.ExecContext(ctx, catalogQueries.ClearPrimaryDomainForAppEnv, dom.TenantID, dom.AppID, dom.Environment); err != nil {
					return mapDomainSQLError(err)
				}
			}
			var nextVer int64
			err := tx.QueryRowContext(ctx, catalogQueries.UpdateAppDomainOptimistic,
				dom.TenantID, dom.AppID, dom.ID, dom.TargetPort, dom.Primary, dom.RedirectToHTTPS,
				dom.Status, jsonStringOrNull(dom.Verification, "{}"), jsonStringOrNull(dom.SSL, "null"),
				dom.UpdatedAt, expectedVersion).Scan(&nextVer)
			if errors.Is(err, sql.ErrNoRows) {
				return instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match version does not match current domain version"))
			}
			if err != nil {
				return mapDomainSQLError(err)
			}
			dom.Version = nextVer
			return insertDomainOutboxInTx(ctx, tx, dom.TenantID, evt)
		})
		return dom, err
	})
}

func (a *PostgresServiceCatalogAdapter) DeleteDomain(ctx context.Context, in ports.DeleteDomainInput) error {
	return instrument.ClientSpan(ctx, "db.delete app_domains", func(ctx context.Context) error {
		return a.withDomainTx(ctx, in.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, catalogQueries.DeleteCertificateByDomain, in.TenantID, in.DomainID); err != nil {
				return mapDomainSQLError(err)
			}
			res, err := tx.ExecContext(ctx, catalogQueries.DeleteAppDomainOptimistic, in.TenantID, in.AppID, in.DomainID, in.ExpectedVersion)
			if err != nil {
				return mapDomainSQLError(err)
			}
			affected, err := res.RowsAffected()
			if err != nil {
				return mapDomainSQLError(err)
			}
			if affected == 0 {
				return instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match version does not match current domain version"))
			}
			return insertDomainOutboxInTx(ctx, tx, in.TenantID, in.Event)
		})
	})
}

func (a *PostgresServiceCatalogAdapter) SaveCertificate(ctx context.Context, domID string, cert catalogContracts.Certificate, op catalogContracts.DomainAsyncOperation, evt ports.DomainOutboxEvent) (catalogContracts.DomainAsyncOperation, error) {
	return instrument.ClientSpanResult(ctx, "db.upsert ssl_certificates", func(ctx context.Context) (catalogContracts.DomainAsyncOperation, error) {
		err := a.withDomainTx(ctx, cert.TenantID, func(tx *sql.Tx) error {
			if err := execCertUpsert(ctx, tx, cert); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, catalogQueries.SyncDomainSSLSummary, cert.TenantID, domID, "", jsonStringOrNull(cert, "null"), cert.Status); err != nil {
				return mapDomainSQLError(err)
			}
			if _, err := tx.ExecContext(ctx, catalogQueries.InsertDomainAsyncOp,
				cert.TenantID, op.ID, op.Kind, op.Status, op.Resource.Type, op.Resource.ID, op.StatusURL, op.CreatedAt, op.CreatedAt); err != nil {
				return mapDomainSQLError(err)
			}
			return insertDomainOutboxInTx(ctx, tx, cert.TenantID, evt)
		})
		return op, err
	})
}

func execCertUpsert(ctx context.Context, tx *sql.Tx, cert catalogContracts.Certificate) error {
	_, err := tx.ExecContext(ctx, catalogQueries.UpsertDomainCertificate,
		cert.TenantID, cert.ID, cert.DomainID, cert.Status, cert.Issuer, cert.Challenge,
		jsonStringOrNull(cert.SubjectAltNames, "[]"), "", cert.NotBefore, cert.NotAfter,
		cert.FingerprintSHA256, cert.AutoRenew, cert.LastRenewalAt, cert.FailureMessage)
	return mapDomainSQLError(err)
}

func (a *PostgresServiceCatalogAdapter) GetCertificateByDomain(ctx context.Context, tenantID, appID, domainID string) (catalogContracts.Certificate, error) {
	return instrument.ClientSpanResult(ctx, "db.select ssl_certificates", func(ctx context.Context) (catalogContracts.Certificate, error) {
		var cert catalogContracts.Certificate
		err := a.withDomainTx(ctx, tenantID, func(tx *sql.Tx) error {
			c, sErr := scanCertificateRow(tx.QueryRowContext(ctx, catalogQueries.SelectCertificateByDomain, tenantID, appID, domainID))
			if errors.Is(sErr, sql.ErrNoRows) {
				return instrument.FromExternal(sharedErrors.NewNotFoundError("certificate not found for domain"))
			}
			if sErr != nil {
				return mapDomainSQLError(sErr)
			}
			cert = c
			return nil
		})
		return cert, err
	})
}

type domainRowScanner interface {
	Scan(dest ...any) error
}

func scanDomainRow(row domainRowScanner) (catalogContracts.AppDomain, error) {
	var d catalogContracts.AppDomain
	var verRaw, sslRaw []byte
	var updatedAt sql.NullTime
	err := row.Scan(
		&d.TenantID, &d.ID, &d.AppID, &d.Hostname, &d.Environment, &d.TargetPort, &d.Status,
		&verRaw, &sslRaw, &d.Primary, &d.RedirectToHTTPS, &d.Version, &d.CreatedAt, &updatedAt,
	)
	if err != nil {
		return d, err
	}
	if updatedAt.Valid {
		t := updatedAt.Time.UTC()
		d.UpdatedAt = &t
	}
	return d, decodeDomainDocs(&d, verRaw, sslRaw)
}

func decodeDomainDocs(d *catalogContracts.AppDomain, verRaw, sslRaw []byte) error {
	var ver catalogContracts.DomainVerification
	if err := json.Unmarshal(verRaw, &ver); err != nil {
		return instrument.FromExternal(err)
	}
	d.Verification = &ver
	if len(sslRaw) > 2 && string(sslRaw) != "null" {
		var cert catalogContracts.Certificate
		if err := json.Unmarshal(sslRaw, &cert); err != nil {
			return instrument.FromExternal(err)
		}
		d.SSL = &cert
	}
	return nil
}

func scanCertificateRow(row domainRowScanner) (catalogContracts.Certificate, error) {
	var c catalogContracts.Certificate
	var sanRaw []byte
	var nb, na, lr sql.NullTime
	err := row.Scan(
		&c.TenantID, &c.ID, &c.DomainID, &c.Status, &c.Issuer, &c.Challenge, &sanRaw,
		&nb, &na, &c.FingerprintSHA256, &c.AutoRenew, &lr, &c.FailureMessage,
	)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(sanRaw, &c.SubjectAltNames); err != nil {
		return c, instrument.FromExternal(err)
	}
	if nb.Valid {
		t := nb.Time.UTC()
		c.NotBefore = &t
	}
	if na.Valid {
		t := na.Time.UTC()
		c.NotAfter = &t
	}
	if lr.Valid {
		t := lr.Time.UTC()
		c.LastRenewalAt = &t
	}
	return c, nil
}
