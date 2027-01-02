/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ON-CALL POSTGRES ADAPTER (V.3 role 09, D-07)

 1. Role:
    - Persists on-call settings and shifts and counts real pages.
 2. Invariants:
    - Runs inside the tenant unit of work. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/queries"
)

func scanVersion(row scanner) (v int, err error) {
	err = row.Scan(&v)
	return v, err
}

func (a *PostgresAdapter) GetOncallSettings(ctx context.Context, tenantID string) (contracts.OncallSettings, error) {
	found, err := selectRows(ctx, "db.select oncall_settings", queries.FlowGetOncallSettings, func(row scanner) (s contracts.OncallSettings, err error) {
		err = row.Scan(&s.Provider, &s.QuietStart, &s.QuietEnd, &s.TimeZone, &s.SecondaryDelayMinutes, &s.PagerDutyPolicyID, &s.PagerDutyTokenRef, &s.Version, &s.PagerDutyAPIURL)
		return s, err
	}, tenantID)
	out := contracts.OncallSettings{}
	if len(found) > 0 {
		out = found[0]
	}
	out.TenantID = tenantID
	return out, err
}

func (a *PostgresAdapter) SaveOncallSettings(ctx context.Context, s contracts.OncallSettings, actor string, at time.Time) (int, error) {
	query := queries.FlowInsertOncallSettings
	args := []any{s.TenantID, s.Provider, s.QuietStart, s.QuietEnd, s.TimeZone, s.SecondaryDelayMinutes, s.PagerDutyPolicyID, s.PagerDutyTokenRef, actor, at, s.PagerDutyAPIURL}
	if s.Version > 0 {
		query, args = queries.FlowUpdateOncallSettings, append(args, s.Version)
	}
	saved, err := selectRows(ctx, "db.upsert oncall_settings", query, scanVersion, args...)
	if err != nil {
		return 0, err
	}
	if len(saved) == 0 {
		return 0, contracts.ErrOncallSettingsStale
	}
	return saved[0], nil
}

func (a *PostgresAdapter) ListShifts(ctx context.Context, tenantID string, endingAfter time.Time, afterID string, limit int) ([]contracts.OncallShift, error) {
	return selectRows(ctx, "db.select oncall_shifts", queries.FlowListShifts, func(row scanner) (s contracts.OncallShift, err error) {
		err = row.Scan(&s.ID, &s.UserID, &s.Role, &s.StartsAt, &s.EndsAt)
		s.TenantID, s.StartsAt, s.EndsAt = tenantID, s.StartsAt.UTC(), s.EndsAt.UTC()
		return s, err
	}, tenantID, endingAfter, limit, afterID)
}

func (a *PostgresAdapter) InsertShift(ctx context.Context, s contracts.OncallShift, actor string, at time.Time) error {
	return exec(ctx, "db.insert oncall_shifts", queries.FlowInsertShift, s.TenantID, s.ID, s.UserID, s.Role, s.StartsAt, s.EndsAt, actor, at)
}

func (a *PostgresAdapter) DeleteShift(ctx context.Context, tenantID, id string) error {
	deleted, err := selectRows(ctx, "db.delete oncall_shifts", queries.FlowDeleteShift, func(row scanner) (v string, err error) {
		err = row.Scan(&v)
		return v, err
	}, tenantID, id)
	if err == nil && len(deleted) == 0 {
		return contracts.ErrShiftNotFound
	}
	return err
}

func (a *PostgresAdapter) CountPages(ctx context.Context, q contracts.PageStatsQuery) (contracts.PageStats, error) {
	found, err := selectRows(ctx, "db.select incident_timeline", queries.FlowCountPages, func(row scanner) (s contracts.PageStats, err error) {
		err = row.Scan(&s.Total, &s.Night)
		return s, err
	}, q.TenantID, q.Since, q.QuietStart, q.QuietEnd, q.TimeZone)
	if err != nil || len(found) == 0 {
		return contracts.PageStats{}, err
	}
	return found[0], nil
}
