/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ACTIVE INCIDENTS OVERVIEW POSTGRES TEST (BR-INC-01..05)

 1. Role:
    - Drives monitoring, commander, operator update and overview against real PostgreSQL with RLS and the guard trigger.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"errors"
	"testing"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/incident-management/internal/service"
)

func imtPatch(t *testing.T, svc *service.IncidentService, inc contracts.Incident, req contracts.PatchIncident) contracts.Incident {
	t.Helper()
	out, err := svc.Patch(context.Background(), imtCommand(inc), req)
	imtMust(t, err)
	return out
}

func TestBRINC02_MonitoringCommanderUpdateAndResolvedIsImmutable(t *testing.T) {
	db, ctx, tenant := imtOpenDB(t), context.Background(), imtUniqueTenant()
	cfg := contracts.Config{}.WithDefaults()
	repo := adapters.NewPostgresAdapter(db)
	svc := service.NewIncidentService(service.Deps{Repo: repo, Pager: adapters.NewHTTPPager(cfg, nil), Runtime: contracts.DefaultRuntime(), Config: cfg})
	inc, err := svc.Create(ctx, tenant, "user-1", contracts.CreateIncident{Title: "slow", Service: "api", Severity: contracts.Sev2})
	imtMust(t, err)
	ack, monitoring, resolved, lead := contracts.StateAcknowledged, contracts.StateMonitoring, contracts.StateResolved, "user-2"
	inc = imtPatch(t, svc, inc, contracts.PatchIncident{Status: &ack})
	inc = imtPatch(t, svc, inc, contracts.PatchIncident{Status: &monitoring, CommanderUserID: &lead})
	imtMust(t, svc.PostUpdate(ctx, imtCommand(inc), "throttled"))
	open, err := svc.Overview(ctx, tenant, cfg.MaxListLimit)
	imtMust(t, err)
	if open.OpenCount != 1 || len(open.Open) != 1 || open.Open[0].State != monitoring || *open.Open[0].CommanderUserID != lead {
		t.Fatalf("unexpected open overview: %+v", open)
	}
	if n := imtTimeline(t, db, tenant, inc.ID, contracts.EntryOperatorUpdate); n != 1 {
		t.Fatalf("want one operator_update row, got %d", n)
	}
	inc = imtPatch(t, svc, inc, contracts.PatchIncident{Status: &resolved})
	if err = svc.PostUpdate(ctx, imtCommand(inc), "late"); !errors.Is(err, contracts.ErrTransition) {
		t.Fatalf("a resolved incident took an update: %v", err)
	}
	err = repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		inc.State, inc.ResolvedAt = ack, nil
		return repo.UpdateIncident(ctx, inc)
	})
	if err == nil {
		t.Fatal("the guard trigger accepted a change to a resolved incident")
	}
	done, err := svc.Overview(ctx, tenant, cfg.MaxListLimit)
	imtMust(t, err)
	if done.OpenCount != 0 || len(done.ResolvedToday) != 1 {
		t.Fatalf("unexpected overview after resolve: %+v", done)
	}
}
