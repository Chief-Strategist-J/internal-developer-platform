/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROBE REGION POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Probe regions and their results.
 2. Invariants:
    - Database text never leaves the adapter. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const regionCodeConstraint = "probe_regions_code_uq"

func (a *OperationsPostgresAdapter) Regions(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.ProbeRegion, error) {
	out := []contracts.ProbeRegion{}
	err := a.tenant(ctx, tenantID, "regions", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.RegionList, tenantID, limit, afterID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var r contracts.ProbeRegion
			if err := rows.Scan(&r.ID, &r.Code, &r.Label, &r.Lat, &r.Lon, &r.EndpointURL, &r.SecretRef, &r.LastSeenAt, &r.Version); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (a *OperationsPostgresAdapter) Region(ctx context.Context, tenantID, id string) (contracts.ProbeRegion, error) {
	var r contracts.ProbeRegion
	err := a.tenant(ctx, tenantID, "region", func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.RegionGet, tenantID, id).
			Scan(&r.ID, &r.Code, &r.Label, &r.Lat, &r.Lon, &r.EndpointURL, &r.SecretRef, &r.LastSeenAt, &r.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return sharedErrors.NewNotFoundError(contracts.MsgResourceNotFound)
		}
		return err
	})
	return r, err
}

func (a *OperationsPostgresAdapter) InsertRegion(ctx context.Context, tenantID string, r contracts.ProbeRegion, limit int, e contracts.AuditEntry) error {
	return a.tenant(ctx, tenantID, "insert_region", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ConnectionEnsureTenant, tenantID); err != nil {
			return err
		}
		if err := holdRoom(ctx, tx, roomCheck{tenantID, queries.RegionCount, limit, contracts.MsgRegionLimit}); err != nil {
			return err
		}
		if err := insertRegionRow(ctx, tx, tenantID, r); err != nil {
			return err
		}
		return recordAudit(ctx, tx, tenantID, e)
	})
}

func insertRegionRow(ctx context.Context, tx *sql.Tx, tenantID string, r contracts.ProbeRegion) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queries.RegionInsert, tenantID, id.String(), r.ID, r.Code, r.Label, r.Lat, r.Lon, r.EndpointURL, r.SecretRef)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && string(pqErr.Code) == pgConnectionUniqueViolation && pqErr.Constraint == regionCodeConstraint {
		return sharedErrors.NewConflictError(contracts.MsgRegionExists)
	}
	return err
}

func (a *OperationsPostgresAdapter) DeleteRegion(ctx context.Context, tenantID, id string, expected int64, e contracts.AuditEntry) error {
	return a.tenant(ctx, tenantID, "delete_region", func(ctx context.Context, tx *sql.Tx) error {
		if err := changed(tx.ExecContext(ctx, queries.RegionDelete, tenantID, id, expected)); err != nil {
			return err
		}
		return recordAudit(ctx, tx, tenantID, e)
	})
}

func (a *OperationsPostgresAdapter) AddRegionResult(ctx context.Context, tenantID string, r contracts.RegionResult) error {
	return a.tenant(ctx, tenantID, "add_region_result", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.RegionResultInsert, tenantID, r.RegionID, r.CheckID, r.At, r.Success, r.DurationSeconds); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, queries.RegionSeen, tenantID, r.RegionID, r.At); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.RegionResultPurge, tenantID, r.RegionID, r.KeepAfter)
		return err
	})
}

func (a *OperationsPostgresAdapter) RegionSamples(ctx context.Context, tenantID string, hourAgo, weekAgo time.Time) ([]contracts.RegionSample, error) {
	out := []contracts.RegionSample{}
	err := a.tenant(ctx, tenantID, "region_samples", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.RegionRollup, tenantID, hourAgo, weekAgo)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var s contracts.RegionSample
			if err := rows.Scan(&s.ID, &s.Code, &s.Label, &s.Lat, &s.Lon, &s.LastSeenAt, &s.HourMedianMs, &s.WeekMedianMs, &s.PeriodSecond); err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}
