/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT POSTGRES ADAPTER (V.3 role 09, D-01, D-02)

 1. Role:
    - Concrete PostgreSQL persistence adapter for tenant_projects and onboarding transitions with RLS.
 2. Invariants:
    - Sets app.current_tenant in transaction before every query.
    - Maps SQLSTATE violations to typed domain errors.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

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
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		if pqErr.Code == "23505" {
			return sharedErrors.NewConflictError(pqErr.Message)
		}
		if pqErr.Code == "23514" || pqErr.Code == "23502" {
			return sharedErrors.NewValidationError(pqErr.Message)
		}
	}
	return sharedErrors.NewInternalError(err.Error())
}

func (a *PostgresRepositoryAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.current_tenant', $1, true)", tenantID); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	return nil
}

func (a *PostgresRepositoryAdapter) SaveProject(ctx context.Context, rec contracts.TenantProjectRecord, fromStatus contracts.OnboardingStatus, reason string) error {
	if rec.PublicID == "" {
		rec.PublicID = generatePublicID("tproj")
	}
	apisJSON, err := json.Marshal(rec.EnabledAPIs)
	if err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	return a.withTenantTx(ctx, rec.TenantID, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `
			INSERT INTO environment_management.tenant_projects (
				id, public_id, tenant_id, gcp_project_id, parent_resource, billing_account_id,
				onboarding_mode, status, enabled_apis, error_message
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10)
			ON CONFLICT (tenant_id, gcp_project_id)
			DO UPDATE SET status = EXCLUDED.status,
			              enabled_apis = EXCLUDED.enabled_apis,
			              error_message = EXCLUDED.error_message,
			              version = environment_management.tenant_projects.version + 1,
			              updated_at = NOW()`,
			rec.ID, rec.PublicID, rec.TenantID, rec.GCPProjectID, rec.ParentResource, rec.BillingAccountID,
			string(rec.Mode), string(rec.Status), string(apisJSON), rec.ErrorMessage)
		if execErr != nil {
			return mapPGError(execErr)
		}
		_, transErr := tx.ExecContext(ctx, `
			INSERT INTO environment_management.project_onboarding_transitions (
				id, tenant_id, project_record_id, from_status, to_status, reason
			) VALUES ($1,$2,$3,$4,$5,$6)`,
			generatePublicID("etran"), rec.TenantID, rec.ID, string(fromStatus), string(rec.Status), reason)
		if transErr != nil {
			return mapPGError(transErr)
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) GetProject(ctx context.Context, tenantID string, gcpProjectID string) (*contracts.TenantProjectRecord, error) {
	var rec contracts.TenantProjectRecord
	err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `
			SELECT id, public_id, tenant_id, gcp_project_id, parent_resource, billing_account_id,
			       onboarding_mode, status, enabled_apis, error_message, created_at, updated_at
			FROM environment_management.tenant_projects
			WHERE tenant_id = $1 AND gcp_project_id = $2
			LIMIT 1`, tenantID, gcpProjectID)
		var modeStr, statusStr string
		var apisRaw []byte
		scanErr := row.Scan(
			&rec.ID, &rec.PublicID, &rec.TenantID, &rec.GCPProjectID, &rec.ParentResource, &rec.BillingAccountID,
			&modeStr, &statusStr, &apisRaw, &rec.ErrorMessage, &rec.CreatedAt, &rec.UpdatedAt)
		if errors.Is(scanErr, sql.ErrNoRows) {
			return nil
		}
		if scanErr != nil {
			return mapPGError(scanErr)
		}
		rec.Mode = contracts.OnboardingMode(modeStr)
		rec.Status = contracts.OnboardingStatus(statusStr)
		_ = json.Unmarshal(apisRaw, &rec.EnabledAPIs)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rec.ID == "" {
		return nil, nil
	}
	return &rec, nil
}

func (a *PostgresRepositoryAdapter) ListProjects(ctx context.Context, tenantID string) ([]contracts.TenantProjectRecord, error) {
	out := make([]contracts.TenantProjectRecord, 0)
	err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
		rows, queryErr := tx.QueryContext(ctx, `
			SELECT id, public_id, tenant_id, gcp_project_id, parent_resource, billing_account_id,
			       onboarding_mode, status, enabled_apis, error_message, created_at, updated_at
			FROM environment_management.tenant_projects
			WHERE tenant_id = $1
			ORDER BY updated_at DESC`, tenantID)
		if queryErr != nil {
			return mapPGError(queryErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var rec contracts.TenantProjectRecord
			var modeStr, statusStr string
			var apisRaw []byte
			if scanErr := rows.Scan(
				&rec.ID, &rec.PublicID, &rec.TenantID, &rec.GCPProjectID, &rec.ParentResource, &rec.BillingAccountID,
				&modeStr, &statusStr, &apisRaw, &rec.ErrorMessage, &rec.CreatedAt, &rec.UpdatedAt); scanErr != nil {
				return mapPGError(scanErr)
			}
			rec.Mode = contracts.OnboardingMode(modeStr)
			rec.Status = contracts.OnboardingStatus(statusStr)
			_ = json.Unmarshal(apisRaw, &rec.EnabledAPIs)
			out = append(out, rec)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
