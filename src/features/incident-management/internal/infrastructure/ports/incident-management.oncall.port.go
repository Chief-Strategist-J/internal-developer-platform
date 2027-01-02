/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ON-CALL PORTS (V.3 role 04, D-01)

 1. Role:
    - Tenant on-call storage and the read-only external schedule.
 2. Invariants:
    - Every method runs inside the caller unit of work except the schedule read. Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

type OncallStore interface {
	GetOncallSettings(ctx context.Context, tenantID string) (contracts.OncallSettings, error)
	SaveOncallSettings(ctx context.Context, s contracts.OncallSettings, actor string, at time.Time) (int, error)
	ListShifts(ctx context.Context, tenantID string, endingAfter time.Time, afterID string, limit int) ([]contracts.OncallShift, error)
	InsertShift(ctx context.Context, s contracts.OncallShift, actor string, at time.Time) error
	DeleteShift(ctx context.Context, tenantID, id string) error
	CountPages(ctx context.Context, q contracts.PageStatsQuery) (contracts.PageStats, error)
}

type ScheduleReader interface {
	Roster(ctx context.Context, account contracts.PagerDutyAccount, limit int) (contracts.OncallRoster, error)
	PageTimes(ctx context.Context, account contracts.PagerDutyAccount, since time.Time, limit int) ([]time.Time, error)
}
