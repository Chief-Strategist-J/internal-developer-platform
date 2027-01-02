/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ON-CALL POSTGRES TEST (BR-ONC-01..03)

 1. Role:
    - Drives provider settings, native shifts and the paging count against real PostgreSQL with RLS.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/incident-management/internal/service"
)

func TestBRONC02_UnconfiguredThenNativeShiftCoversAndIsTenantScoped(t *testing.T) {
	db, ctx, tenant := imtOpenDB(t), context.Background(), imtUniqueTenant()
	cfg := contracts.Config{}.WithDefaults()
	repo := adapters.NewPostgresAdapter(db)
	svc := service.NewIncidentService(service.Deps{Repo: repo, Pager: adapters.NewHTTPPager(cfg, nil), Runtime: contracts.DefaultRuntime(), Config: cfg})
	before, err := svc.OncallNow(ctx, tenant)
	imtMust(t, err)
	if before.Configured || before.PagesLast7Days != nil {
		t.Fatalf("unconfigured tenant answered: %+v", before)
	}
	cmd := contracts.Command{TenantID: tenant, Actor: "user-1"}
	_, err = svc.SaveOncallSettings(ctx, cmd, contracts.SaveOncallSettings{Provider: contracts.OncallNative, QuietStart: "22:00", QuietEnd: "07:00", TimeZone: "UTC"})
	imtMust(t, err)
	now := time.Now().UTC()
	imtMust(t, repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		return repo.InsertShift(ctx, contracts.OncallShift{ID: tenant + "-s1", TenantID: tenant, UserID: "user-2", Role: contracts.ShiftPrimary,
			StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)}, "user-1", now)
	}))
	covered, err := svc.OncallNow(ctx, tenant)
	imtMust(t, err)
	if !covered.Covered || covered.Primary.UserID != "user-2" || *covered.PagesLast7Days != 0 {
		t.Fatalf("unexpected on-call: %+v", covered)
	}
	other, err := svc.Shifts(ctx, imtUniqueTenant())
	imtMust(t, err)
	if len(other) != 0 {
		t.Fatalf("another tenant saw shifts: %+v", other)
	}
}
