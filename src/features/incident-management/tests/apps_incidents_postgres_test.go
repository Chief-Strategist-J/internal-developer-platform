/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT APPS INCIDENTS POSTGRES TESTS (V.3 role 12)

 1. Role:
    - Exercises GET /api/v1/apps/{appId}/incidents against real PostgreSQL with RLS tenant
    isolation, status filtering (OPEN, ACKNOWLEDGED, RESOLVED), cursor pagination,
    validation errors, and fail-closed router check without RBAC.
 2. Invariants:
    - Every function <= 28 total lines; <= 5 parameters; zero comments below package line.
    - Zero Fake/Mock/Stub/InMemory types; zero cross-feature imports.
*/
package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	incidentmanagement "internal-developer-platform/src/features/incident-management"
	restv1 "internal-developer-platform/src/features/incident-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/incident-management/internal/service"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
)

const imtTestAppID = "app_0123456789abcdef0123456789"

func seedAppIncident(t *testing.T, repo *adapters.PostgresAdapter, tenant string, inc contracts.Incident) {
	t.Helper()
	err := repo.RunTenant(context.Background(), tenant, func(ctx context.Context) error {
		if err := repo.InsertIncident(ctx, inc); err != nil {
			return err
		}
		return repo.AppendTimeline(ctx, contracts.TimelineEntry{
			ID: "tl-" + inc.ID, TenantID: tenant, IncidentID: inc.ID,
			Kind: contracts.EntryAlert, AlertKey: "k-" + inc.ID, OccurredAt: inc.OpenedAt,
		})
	})
	imtMust(t, err)
}

func newAppIncidentHandlerMux(t *testing.T) (*http.ServeMux, *adapters.PostgresAdapter, string) {
	t.Helper()
	db := imtOpenDB(t)
	repo := adapters.NewPostgresAdapter(db)
	cfg := contracts.Config{MaxListLimit: 100}.WithDefaults()
	svc := service.NewIncidentService(service.Deps{
		Repo: repo, Pager: adapters.NewHTTPPager(cfg, nil),
		Runtime: contracts.DefaultRuntime(), Config: cfg,
	})
	h := restv1.NewIncidentHandler(svc, cfg)
	mux := http.NewServeMux()
	mux.HandleFunc(constants.EndpointAppIncidents, h.HandleListAppIncidents)
	return mux, repo, imtUniqueTenant()
}

func callAppIncidents(t *testing.T, mux http.Handler, tenant, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set(constants.HeaderXTenantID, tenant)
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	return rec
}

func decodeAppIncidents(t *testing.T, rec *httptest.ResponseRecorder, wantCode int) (contracts.AppIncidentPage, string) {
	t.Helper()
	if rec.Code != wantCode {
		t.Fatalf("want %d, got %d: %s", wantCode, rec.Code, rec.Body.String())
	}
	var env struct {
		Success bool                      `json:"success"`
		Data    contracts.AppIncidentPage `json:"data"`
		Meta    struct {
			Page struct {
				HasMore    bool   `json:"hasMore"`
				NextCursor string `json:"nextCursor"`
			} `json:"page"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || !env.Success {
		t.Fatalf("decode envelope: %v (%s)", err, rec.Body.String())
	}
	return env.Data, env.Meta.Page.NextCursor
}

func seedThreeAppIncidents(t *testing.T, repo *adapters.PostgresAdapter, tenant string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Millisecond)
	ackBy := "sre-oncall"
	seedAppIncident(t, repo, tenant, contracts.Incident{
		ID: "inc-a1-" + tenant, TenantID: tenant, Fingerprint: "fp-1", Service: imtTestAppID,
		Environment: "prod", Title: "High error rate", Severity: contracts.Sev1,
		State: contracts.StateDeclared, Version: 1, OpenedAt: now, LastAlertAt: now,
	})
	seedAppIncident(t, repo, tenant, contracts.Incident{
		ID: "inc-a2-" + tenant, TenantID: tenant, Fingerprint: "fp-2", Service: imtTestAppID,
		Environment: "staging", Title: "Latency spike", Severity: contracts.Sev2,
		State: contracts.StateAcknowledged, Version: 2, OpenedAt: now, LastAlertAt: now,
		AcknowledgedAt: &now, AcknowledgedBy: ackBy,
	})
	seedAppIncident(t, repo, tenant, contracts.Incident{
		ID: "inc-a3-" + tenant, TenantID: tenant, Fingerprint: "fp-3", Service: "other-svc",
		Environment: "prod", Title: "Unrelated service", Severity: contracts.Sev2,
		State: contracts.StateDeclared, Version: 1, OpenedAt: now, LastAlertAt: now,
	})
}

func TestAppIncidentsPostgres_FilterPaginationAndIsolation(t *testing.T) {
	mux, repo, tenant := newAppIncidentHandlerMux(t)
	seedThreeAppIncidents(t, repo, tenant)
	page1, cursor := decodeAppIncidents(t, callAppIncidents(t, mux, tenant, "/api/v1/apps/"+imtTestAppID+"/incidents?limit=1"), http.StatusOK)
	if len(page1.Items) != 1 || cursor == "" {
		t.Fatalf("expected 1 item + nextCursor, got len=%d cursor=%q", len(page1.Items), cursor)
	}
	page2, cursor2 := decodeAppIncidents(t, callAppIncidents(t, mux, tenant, "/api/v1/apps/"+imtTestAppID+"/incidents?limit=1&cursor="+cursor), http.StatusOK)
	if len(page2.Items) != 1 || cursor2 != "" || page2.Items[0].ID == page1.Items[0].ID {
		t.Fatalf("unexpected page2: len=%d cursor=%q items=%+v", len(page2.Items), cursor2, page2.Items)
	}
	openPage, _ := decodeAppIncidents(t, callAppIncidents(t, mux, tenant, "/api/v1/apps/"+imtTestAppID+"/incidents?status=OPEN"), http.StatusOK)
	if len(openPage.Items) != 1 || openPage.Items[0].Status != "OPEN" {
		t.Fatalf("expected 1 OPEN incident, got %+v", openPage.Items)
	}
	ackPage, _ := decodeAppIncidents(t, callAppIncidents(t, mux, tenant, "/api/v1/apps/"+imtTestAppID+"/incidents?status=ACKNOWLEDGED"), http.StatusOK)
	if len(ackPage.Items) != 1 || ackPage.Items[0].Status != "ACKNOWLEDGED" {
		t.Fatalf("expected 1 ACKNOWLEDGED incident, got %+v", ackPage.Items)
	}
	foreign, _ := decodeAppIncidents(t, callAppIncidents(t, mux, tenant+"-other", "/api/v1/apps/"+imtTestAppID+"/incidents"), http.StatusOK)
	if len(foreign.Items) != 0 {
		t.Fatalf("expected tenant isolation, got %+v", foreign.Items)
	}
}

func TestAppIncidents_ValidationAndFailClosedModule(t *testing.T) {
	mux, _, tenant := newAppIncidentHandlerMux(t)
	for _, bad := range []string{"/api/v1/apps/bad-app/incidents", "/api/v1/apps/" + imtTestAppID + "/incidents?status=INVALID"} {
		if rec := callAppIncidents(t, mux, tenant, bad); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: want 400, got %d (%s)", bad, rec.Code, rec.Body.String())
		}
	}
	mod, err := incidentmanagement.BuildModule(incidentmanagement.ModuleDeps{DB: imtOpenDB(t)})
	imtMust(t, err)
	modMux := http.NewServeMux()
	mod.RegisterRoutes(modMux)
	if rec := callAppIncidents(t, modMux, tenant, "/api/v1/apps/"+imtTestAppID+"/incidents"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed without RBAC, got %d", rec.Code)
	}
}
