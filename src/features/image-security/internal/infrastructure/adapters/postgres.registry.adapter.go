/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REGISTRY POSTGRES ADAPTER (V.3 role 09, D-01, D-02, OB v4.0)

 1. Role:
    - Implements RegistryRepositoryPort against PostgreSQL image_security.registries, images, and outbox
    with tenant RLS scoping and atomic outbox emission.
 2. Invariants:
    - Every public method wraps its query in a CLIENT span ("db.<op> <table>").
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/ports"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func insertOutboxInTx(ctx context.Context, tx *sql.Tx, tenantID string, evt ports.OutboxEvent) error {
	if evt.ID == "" || evt.EventType == "" {
		return nil
	}
	payload, err := json.Marshal(evt.Payload)
	if err != nil {
		return instrument.FromExternal(sharedErrors.NewInternalError(err.Error()))
	}
	return instrument.SpanWithDepth(ctx, "image-security.outbox.append", instrument.D3, func(ctx context.Context) error {
		_, err := tx.ExecContext(ctx, queries.InsertImageSecurityOutbox,
			tenantID, evt.ID, evt.AggregateType, evt.AggregateID, evt.EventType, string(payload))
		return instrument.FromExternal(mapRegistryPGError(err))
	}, attribute.String("event.type", evt.EventType), attribute.String("event.id", evt.ID))
}

func mapRegistryPGError(err error) error {
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Constraint {
		case "is_registries_tenant_name_uk", "idx_is_registries_single_default", "is_registries_pk":
			return sharedErrors.NewDuplicateResourceError("registry with the same name or default designation already exists", "name")
		case "is_images_registry_fk":
			return sharedErrors.NewConflictError("registry still has cataloged images and cannot be deleted")
		}
		if pqErr.Code == "23503" {
			return sharedErrors.NewConflictError("registry is referenced by dependent records")
		}
		if pqErr.Code == "23505" {
			return sharedErrors.NewDuplicateResourceError("resource already exists", "")
		}
		if pqErr.Code == "23514" || pqErr.Code == "23P01" || pqErr.Code == "23502" {
			return sharedErrors.NewValidationError("database constraint violation")
		}
	}
	return sharedErrors.NewInternalError("database operation failed")
}

func (a *PostgresRepositoryAdapter) CreateRegistry(ctx context.Context, reg contracts.Registry, evt ports.OutboxEvent) (contracts.Registry, error) {
	return instrument.ClientSpanResult(ctx, "db.insert registries", func(ctx context.Context) (contracts.Registry, error) {
		err := a.withTenantTx(ctx, reg.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.UpsertTenantRef, reg.TenantID); err != nil {
				return instrument.FromExternal(mapRegistryPGError(err))
			}
			if reg.IsDefault {
				if _, err := tx.ExecContext(ctx, queries.ClearDefaultRegistryForTenant, reg.TenantID); err != nil {
					return instrument.FromExternal(mapRegistryPGError(err))
				}
			}
			if _, err := tx.ExecContext(ctx, queries.InsertRegistry,
				reg.TenantID, reg.ID, reg.Name, string(reg.Type), reg.URL, reg.Namespace,
				string(reg.AuthType), reg.CredentialRef, reg.HasCredentials, string(reg.Status),
				reg.IsDefault, reg.LastTestedAt, reg.Version, reg.CreatedAt, reg.UpdatedAt); err != nil {
				return instrument.FromExternal(mapRegistryPGError(err))
			}
			return insertOutboxInTx(ctx, tx, reg.TenantID, evt)
		})
		return reg, err
	})
}

func (a *PostgresRepositoryAdapter) CountRegistries(ctx context.Context, tenantID string) (int, error) {
	return instrument.ClientSpanResult(ctx, "db.count registries", func(ctx context.Context) (int, error) {
		var total int
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			return instrument.FromExternal(mapRegistryPGError(tx.QueryRowContext(ctx, queries.CountTenantRegistries, tenantID).Scan(&total)))
		})
		return total, err
	})
}

func (a *PostgresRepositoryAdapter) GetRegistryByID(ctx context.Context, tenantID, registryID string) (contracts.Registry, error) {
	return instrument.ClientSpanResult(ctx, "db.select registries", func(ctx context.Context) (contracts.Registry, error) {
		var out contracts.Registry
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			row := tx.QueryRowContext(ctx, queries.SelectRegistryByID, tenantID, registryID)
			scanned, sErr := scanRegistryRow(row)
			if errors.Is(sErr, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("registry not found")
			}
			if sErr != nil {
				return instrument.FromExternal(mapRegistryPGError(sErr))
			}
			out = scanned
			return nil
		})
		return out, err
	})
}

func (a *PostgresRepositoryAdapter) ListRegistries(ctx context.Context, filter contracts.RegistryListFilter) ([]contracts.Registry, error) {
	return instrument.ClientSpanResult(ctx, "db.select registries", func(ctx context.Context) ([]contracts.Registry, error) {
		items := []contracts.Registry{}
		err := a.withTenantTx(ctx, filter.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListRegistriesCursor, filter.TenantID, filter.Type, filter.LastID, filter.Limit+1)
			if err != nil {
				return instrument.FromExternal(mapRegistryPGError(err))
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				item, sErr := scanRegistryRow(rows)
				if sErr != nil {
					return instrument.FromExternal(mapRegistryPGError(sErr))
				}
				items = append(items, item)
			}
			return instrument.FromExternal(mapRegistryPGError(rows.Err()))
		})
		return items, err
	})
}

func (a *PostgresRepositoryAdapter) UpdateRegistry(ctx context.Context, reg contracts.Registry, expectedVersion int64, evt ports.OutboxEvent) (contracts.Registry, error) {
	return instrument.ClientSpanResult(ctx, "db.update registries", func(ctx context.Context) (contracts.Registry, error) {
		err := a.withTenantTx(ctx, reg.TenantID, func(tx *sql.Tx) error {
			if reg.IsDefault {
				if _, err := tx.ExecContext(ctx, queries.ClearDefaultRegistryForTenant, reg.TenantID); err != nil {
					return instrument.FromExternal(mapRegistryPGError(err))
				}
			}
			var nextVer int64
			err := tx.QueryRowContext(ctx, queries.UpdateRegistryOptimistic,
				reg.TenantID, reg.ID, expectedVersion, reg.Name, reg.URL, reg.Namespace,
				string(reg.AuthType), reg.CredentialRef, reg.HasCredentials, string(reg.Status),
				reg.IsDefault, reg.UpdatedAt).Scan(&nextVer)
			if errors.Is(err, sql.ErrNoRows) {
				return sharedErrors.NewPreconditionFailedError("If-Match version does not match current registry version")
			}
			if err != nil {
				return instrument.FromExternal(mapRegistryPGError(err))
			}
			reg.Version = nextVer
			return insertOutboxInTx(ctx, tx, reg.TenantID, evt)
		})
		return reg, err
	})
}

func (a *PostgresRepositoryAdapter) DeleteRegistry(ctx context.Context, tenantID, registryID string, expectedVersion int64, evt ports.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.delete registries", func(ctx context.Context) error {
		return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			var imageCount int
			if err := tx.QueryRowContext(ctx, queries.CountImagesByRegistry, tenantID, registryID).Scan(&imageCount); err != nil {
				return instrument.FromExternal(mapRegistryPGError(err))
			}
			if imageCount > 0 {
				return sharedErrors.NewConflictError("registry still has cataloged images")
			}
			res, err := tx.ExecContext(ctx, queries.DeleteRegistryOptimistic, tenantID, registryID, expectedVersion)
			if err != nil {
				return instrument.FromExternal(mapRegistryPGError(err))
			}
			affected, err := res.RowsAffected()
			if err != nil {
				return instrument.FromExternal(mapRegistryPGError(err))
			}
			if affected == 0 {
				return sharedErrors.NewPreconditionFailedError("If-Match version does not match current registry version")
			}
			return insertOutboxInTx(ctx, tx, tenantID, evt)
		})
	})
}

func (a *PostgresRepositoryAdapter) UpdateRegistryTestResult(ctx context.Context, tenantID, registryID string, status contracts.RegistryStatus, res contracts.RegistryTestResult) error {
	return instrument.ClientSpan(ctx, "db.update registries", func(ctx context.Context) error {
		return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, queries.UpdateRegistryTestStatus, tenantID, registryID, string(status), res.CheckedAt)
			return instrument.FromExternal(mapRegistryPGError(err))
		})
	})
}

func (a *PostgresRepositoryAdapter) GetImageByID(ctx context.Context, tenantID, imageID string) (contracts.RegistryImage, error) {
	return instrument.ClientSpanResult(ctx, "db.select images", func(ctx context.Context) (contracts.RegistryImage, error) {
		var out contracts.RegistryImage
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			scanned, sErr := scanRegistryImageRow(tx.QueryRowContext(ctx, queries.SelectRegistryImageByID, tenantID, imageID))
			if errors.Is(sErr, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("image not found")
			}
			if sErr != nil {
				return instrument.FromExternal(mapRegistryPGError(sErr))
			}
			out = scanned
			return nil
		})
		return out, err
	})
}

func (a *PostgresRepositoryAdapter) ListImages(ctx context.Context, filter contracts.ImageListFilter) ([]contracts.RegistryImage, error) {
	return instrument.ClientSpanResult(ctx, "db.select images", func(ctx context.Context) ([]contracts.RegistryImage, error) {
		items := []contracts.RegistryImage{}
		err := a.withTenantTx(ctx, filter.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListRegistryImagesCursor,
				filter.TenantID, filter.RegistryID, filter.Repository, filter.AppID, filter.Digest, filter.LastID, filter.Limit+1)
			if err != nil {
				return instrument.FromExternal(mapRegistryPGError(err))
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				item, sErr := scanRegistryImageRow(rows)
				if sErr != nil {
					return instrument.FromExternal(mapRegistryPGError(sErr))
				}
				items = append(items, item)
			}
			return instrument.FromExternal(mapRegistryPGError(rows.Err()))
		})
		return items, err
	})
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRegistryRow(row rowScanner) (contracts.Registry, error) {
	var out contracts.Registry
	var regType, authType, status string
	var testedAt, updatedAt sql.NullTime
	err := row.Scan(
		&out.TenantID, &out.ID, &out.Name, &regType, &out.URL, &out.Namespace,
		&authType, &out.CredentialRef, &out.HasCredentials, &status, &out.IsDefault,
		&testedAt, &out.Version, &out.CreatedAt, &updatedAt,
	)
	if err != nil {
		return out, err
	}
	out.Type = contracts.RegistryType(regType)
	out.AuthType = contracts.RegistryAuthType(authType)
	out.Status = contracts.RegistryStatus(status)
	if testedAt.Valid {
		t := testedAt.Time.UTC()
		out.LastTestedAt = &t
	}
	if updatedAt.Valid {
		t := updatedAt.Time.UTC()
		out.UpdatedAt = &t
	}
	return out, nil
}

type scannedRegImageFields struct {
	tagsRaw                             []byte
	size                                sql.NullInt64
	osVal, arch, appID, buildID, status sql.NullString
	pushedAt, scannedAt                 sql.NullTime
	signed                              bool
	crit, high, med, low                sql.NullInt32
}

func scanRegistryImageRow(row rowScanner) (contracts.RegistryImage, error) {
	var out contracts.RegistryImage
	var s scannedRegImageFields
	err := row.Scan(
		&out.TenantID, &out.ID, &out.RegistryID, &out.Repository, &out.Digest, &s.tagsRaw,
		&s.size, &s.osVal, &s.arch, &s.pushedAt, &s.appID, &s.buildID, &s.signed,
		&s.status, &s.crit, &s.high, &s.med, &s.low, &s.scannedAt, &out.CreatedAt,
	)
	if err != nil {
		return out, err
	}
	if err := populateImageFields(&out, s); err != nil {
		return out, err
	}
	populateImageScan(&out, s)
	return out, nil
}

func populateImageFields(out *contracts.RegistryImage, s scannedRegImageFields) error {
	out.Tags = []string{}
	if len(s.tagsRaw) > 0 {
		if err := json.Unmarshal(s.tagsRaw, &out.Tags); err != nil {
			return instrument.FromExternal(err)
		}
	}
	if s.size.Valid {
		v := s.size.Int64
		out.SizeBytes = &v
	}
	out.OS = s.osVal.String
	out.Architecture = s.arch.String
	out.AppID = s.appID.String
	out.BuildID = s.buildID.String
	out.Signed = &s.signed
	if s.pushedAt.Valid {
		t := s.pushedAt.Time.UTC()
		out.PushedAt = &t
	}
	return nil
}

func populateImageScan(out *contracts.RegistryImage, s scannedRegImageFields) {
	if !s.status.Valid || s.status.String == "" {
		return
	}
	summary := &contracts.ImageScanSummary{Status: contracts.ImageScanSummaryStatus(s.status.String)}
	summary.Critical = intPtr(s.crit)
	summary.High = intPtr(s.high)
	summary.Medium = intPtr(s.med)
	summary.Low = intPtr(s.low)
	if s.scannedAt.Valid {
		t := s.scannedAt.Time.UTC()
		summary.ScannedAt = &t
	}
	out.Scan = summary
}

func intPtr(v sql.NullInt32) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}
