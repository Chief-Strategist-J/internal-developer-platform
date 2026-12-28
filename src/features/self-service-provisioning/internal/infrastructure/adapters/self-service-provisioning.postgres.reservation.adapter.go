/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING RESERVATION ADAPTERS (V.3 role 11)

 1. Role:
    - Enforces INV-04 atomic reservations, INV-05 IP space quota, INV-15 tenant isolation, and EC-03 unique normalized name 409 conflict.
 2. Invariants:
    - Uses RunTracedClient / WithClientSpan (SpanKindClient); single-transaction PostgreSQL reservation checks.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

const (
	defaultReservationTTLSeconds = 900
	reservationStatusReserved    = "RESERVED"
	spanRuleCapacity             = "self_service.rules.capacity_reservation"
)

type PostgresProvisioningReservationAdapter struct {
	db *sql.DB
}

func NewPostgresProvisioningReservationAdapter(db *sql.DB) *PostgresProvisioningReservationAdapter {
	return &PostgresProvisioningReservationAdapter{db: db}
}

func (a *PostgresProvisioningReservationAdapter) Reserve(ctx context.Context, req contracts.ReservationRequest) (*contracts.ReservationRecord, error) {
	return observability.RunTracedClient(ctx, "self_service.reservation.postgres.reserve", func(ctx context.Context) (*contracts.ReservationRecord, error) {
		if a.db == nil {
			return nil, errors.NewInternalError("provisioning reservation database connection is nil")
		}
		req, ttl := normalizeReservationReq(req)
		return a.reserveInTx(ctx, req, ttl)
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant.id", req.TenantID))
}

func (a *PostgresProvisioningReservationAdapter) reserveInTx(ctx context.Context, req contracts.ReservationRequest, ttl int) (*contracts.ReservationRecord, error) {
	tx, err := beginSSPFeatureTx(ctx, a.db, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to begin reservation transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := validateReservationInTx(ctx, tx, req); err != nil {
		return nil, err
	}
	rec := buildReservationRecord(req, time.Now())
	if err := insertReservationTx(ctx, tx, rec, time.Now().Add(time.Duration(ttl)*time.Second)); err != nil {
		return nil, contracts.WithCause(err, instrument.FromExternal(err))
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return nil, fmt.Errorf("failed to commit reservation: %w", contracts.WithCause(err, instrument.FromExternal(err)))
	}
	return &rec, nil
}

func validateReservationInTx(ctx context.Context, tx *sql.Tx, req contracts.ReservationRequest) error {
	if _, err := tx.ExecContext(ctx, queries.ExpireStaleReservationsSQL); err != nil {
		return fmt.Errorf("failed to expire stale reservations: %w", contracts.WithCause(err, instrument.FromExternal(err)))
	}
	ceiling := rules.DefaultTenantCapacityCeiling(req.TenantID)
	row := tx.QueryRowContext(ctx, queries.SelectTenantCapacityCeilingSQL, req.TenantID)
	if scanErr := row.Scan(&ceiling.MaxQuotaUnits, &ceiling.MaxIPCIDRBlocks, &ceiling.MaxClusterIPUtilPct); scanErr != nil && !stderrors.Is(scanErr, sql.ErrNoRows) {
		return fmt.Errorf("failed to load tenant capacity ceiling: %w", contracts.WithCause(scanErr, instrument.FromExternal(scanErr)))
	}
	var quotaUsed, ipUsed int
	if err := tx.QueryRowContext(ctx, queries.SumTenantActiveReservationsSQL, req.TenantID).Scan(&quotaUsed, &ipUsed); err != nil {
		return fmt.Errorf("failed to sum tenant active reservations: %w", contracts.WithCause(err, instrument.FromExternal(err)))
	}
	return instrument.SpanWithDepth(ctx, spanRuleCapacity, instrument.D3, func(context.Context) error {
		return rules.ValidateCapacityReservation(quotaUsed, ipUsed, req, ceiling)
	})
}

func insertReservationTx(ctx context.Context, tx *sql.Tx, rec contracts.ReservationRecord, expiresAt time.Time) error {
	_, err := tx.ExecContext(ctx, queries.InsertProvisioningReservationSQL,
		rec.ID, rec.PublicID, rec.TenantID, rec.ResourceKind, rec.NormalizedName, rec.QuotaUnits, rec.IPCIDRBlocks, expiresAt)
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if stderrors.As(err, &pqErr) && pqErr.Code == "23505" {
		return errors.NewConflictError(fmt.Sprintf("resource name %q is already reserved", rec.NormalizedName))
	}
	return fmt.Errorf("failed to insert reservation: %w", contracts.WithCause(err, instrument.FromExternal(err)))
}

func (a *PostgresProvisioningReservationAdapter) Commit(ctx context.Context, reservationID string) error {
	return observability.WithClientSpan(ctx, "self_service.reservation.postgres.commit", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("provisioning reservation database connection is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, "")
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.CommitProvisioningReservationSQL, reservationID); err != nil {
			return contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return nil
	}, attribute.String("db.system", "postgresql"), attribute.String("reservation.id", reservationID))
}

func (a *PostgresProvisioningReservationAdapter) Release(ctx context.Context, reservationID string) error {
	return observability.WithClientSpan(ctx, "self_service.reservation.postgres.release", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("provisioning reservation database connection is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, "")
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.ReleaseProvisioningReservationSQL, reservationID); err != nil {
			return contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return nil
	}, attribute.String("db.system", "postgresql"), attribute.String("reservation.id", reservationID))
}

func (a *PostgresProvisioningReservationAdapter) SetTenantCeiling(ctx context.Context, ceiling contracts.TenantCapacityCeiling) error {
	return observability.WithClientSpan(ctx, "self_service.reservation.postgres.set_ceiling", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("provisioning reservation database connection is nil")
		}
		tx, err := beginSSPFeatureTx(ctx, a.db, ceiling.TenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.UpsertTenantCapacityCeilingSQL, ceiling.TenantID, ceiling.MaxQuotaUnits, ceiling.MaxIPCIDRBlocks, ceiling.MaxClusterIPUtilPct); err != nil {
			return contracts.WithCause(err, instrument.FromExternal(err))
		}
		if cErr := effect.Commit(ctx, tx); cErr != nil {
			return contracts.WithCause(cErr, instrument.FromExternal(cErr))
		}
		return nil
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant.id", ceiling.TenantID))
}

func normalizeReservationReq(req contracts.ReservationRequest) (contracts.ReservationRequest, int) {
	if req.NormalizedName == "" {
		req.NormalizedName = rules.NormalizeResourceName(req.RawName)
	}
	ttl := req.TTLSeconds
	if ttl <= 0 {
		ttl = defaultReservationTTLSeconds
	}
	return req, ttl
}

func buildReservationRecord(req contracts.ReservationRequest, now time.Time) contracts.ReservationRecord {
	resID := fmt.Sprintf("ssp-res-%s", ids.Hex(13))
	sum := sha256.Sum256([]byte(resID + ":" + req.TenantID + ":" + req.NormalizedName))
	publicID := "sspr_" + hex.EncodeToString(sum[:13])
	return contracts.ReservationRecord{
		ID:             resID,
		PublicID:       publicID,
		TenantID:       req.TenantID,
		ResourceKind:   req.ResourceKind,
		NormalizedName: req.NormalizedName,
		QuotaUnits:     req.QuotaUnits,
		IPCIDRBlocks:   req.IPCIDRBlocks,
		Status:         reservationStatusReserved,
	}
}
