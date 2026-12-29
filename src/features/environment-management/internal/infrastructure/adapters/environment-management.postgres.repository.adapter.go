/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT POSTGRES ADAPTER (V.3 role 11, D-01, D-02)

 1. Role:
    - Concrete PostgreSQL persistence adapter for tenant_projects and onboarding transitions with RLS.
 2. Invariants:
    - Sets app.current_tenant in transaction before every query.
    - Maps SQLSTATE violations to typed domain errors.
    - Zero inline comments below this header; <= 30 lines per function.
*/
package adapters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"internal-developer-platform/src/infra/effect"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

type UUIDGenerator struct{}

func (UUIDGenerator) NewID() string { return uuid.NewString() }

type PostgresRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRepositoryAdapter(db *sql.DB) *PostgresRepositoryAdapter {
	return &PostgresRepositoryAdapter{db: db}
}

func generatePublicID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func mapPGError(err error) error {
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		if pqErr.Code == "23505" {
			return sharedErrors.NewConflictError("resource already exists")
		}
		if pqErr.Code == "23514" || pqErr.Code == "23P01" || pqErr.Code == "23502" || pqErr.Code == "23503" {
			return sharedErrors.NewValidationError("database constraint violation")
		}
	}
	return sharedErrors.NewInternalError("database operation failed")
}

func (a *PostgresRepositoryAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, contracts.SpanDBTx, func(spanCtx context.Context) error {
		return a.withTenantTxScoped(spanCtx, tenantID, fn)
	}, repositoryTxAttrs()...)
}

func (a *PostgresRepositoryAdapter) withTenantTxScoped(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	if tenantID == "" {
		return sharedErrors.NewUnauthorizedError("tenant scope is required")
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: registrySchema, Role: registryRole, TenantID: tenantID})
	if err != nil {
		return sharedErrors.NewInternalError("database transaction failed", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return sharedErrors.NewInternalError("database commit failed", err)
	}
	return nil
}

func (a *PostgresRepositoryAdapter) SaveProject(ctx context.Context, rec contracts.TenantProjectRecord, fromStatus contracts.OnboardingStatus, reason string) error {
	return instrument.ClientSpan(ctx, "db.upsert environment_management.tenant_projects", func(ctx context.Context) error {
		if rec.PublicID == "" {
			rec.PublicID = generatePublicID("tproj")
		}
		return a.withTenantTx(ctx, rec.TenantID, func(tx *sql.Tx) error {
			return upsertProjectAndTransition(ctx, tx, rec, fromStatus, reason)
		})
	})
}

func upsertProjectAndTransition(ctx context.Context, tx *sql.Tx, rec contracts.TenantProjectRecord, fromStatus contracts.OnboardingStatus, reason string) error {
	apisJSON, err := json.Marshal(rec.EnabledAPIs)
	if err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	_, execErr := tx.ExecContext(ctx, queries.QueryUpsertTenantProject,
		rec.ID, rec.PublicID, rec.TenantID, rec.GCPProjectID, rec.ParentResource, rec.BillingAccountID,
		string(rec.Mode), string(rec.Status), string(apisJSON), rec.ErrorMessage)
	if execErr != nil {
		return mapPGError(execErr)
	}
	_, transErr := tx.ExecContext(ctx, queries.QueryInsertOnboardingTransition,
		generatePublicID("etran"), rec.TenantID, rec.ID, string(fromStatus), string(rec.Status), reason)
	return mapPGError(transErr)
}

func (a *PostgresRepositoryAdapter) GetProject(ctx context.Context, tenantID string, gcpProjectID string) (*contracts.TenantProjectRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.tenant_projects", func(ctx context.Context) (*contracts.TenantProjectRecord, error) {
		var rec contracts.TenantProjectRecord
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			row := tx.QueryRowContext(ctx, queries.QueryGetTenantProject, tenantID, gcpProjectID)
			scanned, scanErr := scanTenantProject(row)
			if errors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			if scanErr != nil {
				return mapPGError(scanErr)
			}
			rec = scanned
			return nil
		})
		if err != nil || rec.ID == "" {
			return nil, err
		}
		return &rec, nil
	})
}

func (a *PostgresRepositoryAdapter) ListProjects(ctx context.Context, tenantID string) ([]contracts.TenantProjectRecord, error) {
	return a.queryProjects(ctx, queries.QueryListTenantProjects, tenantID)
}

func (a *PostgresRepositoryAdapter) PageProjects(ctx context.Context, tenantID string, lastID string, limit int) ([]contracts.TenantProjectRecord, error) {
	return a.queryProjects(ctx, queries.QueryPageTenantProjects, tenantID, lastID, limit)
}

func (a *PostgresRepositoryAdapter) queryProjects(ctx context.Context, query, tenantID string, extra ...any) ([]contracts.TenantProjectRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select environment_management.tenant_projects", func(ctx context.Context) ([]contracts.TenantProjectRecord, error) {
		out := make([]contracts.TenantProjectRecord, 0)
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, queryErr := tx.QueryContext(ctx, query, append([]any{tenantID}, extra...)...)
			if queryErr != nil {
				return mapPGError(queryErr)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				rec, scanErr := scanTenantProject(rows)
				if scanErr != nil {
					return mapPGError(scanErr)
				}
				out = append(out, rec)
			}
			return rows.Err()
		})
		return out, err
	})
}

func scanTenantProject(s rowScanner) (contracts.TenantProjectRecord, error) {
	var rec contracts.TenantProjectRecord
	var modeStr, statusStr string
	var apisRaw []byte
	err := s.Scan(
		&rec.ID, &rec.PublicID, &rec.TenantID, &rec.GCPProjectID, &rec.ParentResource, &rec.BillingAccountID,
		&modeStr, &statusStr, &apisRaw, &rec.ErrorMessage, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		return contracts.TenantProjectRecord{}, err
	}
	rec.Mode = contracts.OnboardingMode(modeStr)
	rec.Status = contracts.OnboardingStatus(statusStr)
	if err := decodeStored(apisRaw, &rec.EnabledAPIs); err != nil {
		return contracts.TenantProjectRecord{}, err
	}
	return rec, nil
}
