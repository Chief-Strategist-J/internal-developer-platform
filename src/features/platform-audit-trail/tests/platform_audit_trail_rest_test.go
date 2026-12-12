/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL REST TESTS (AP-50, AP-81, AP-95)

 1. Role:
    - Keyset paging on both stores, tenant isolation, cursor binding and fail-closed routing.
 2. Invariants:
    - Two tenants share event shapes (TS-EC-04). Zero inline comments below this header.
*/
package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/platform-audit-trail/internal/api/rest/v1"
	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type patPage struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
	Meta struct {
		Page struct {
			NextCursor string `json:"nextCursor"`
			HasMore    bool   `json:"hasMore"`
		} `json:"page"`
	} `json:"meta"`
}

func patGet(t *testing.T, h *restv1.AuditHandler, tenant, query string) (int, patPage) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, constants.EndpointAuditEvents+query, nil)
	if tenant != "" {
		subject := &authz.SubjectContext{ID: "reader", TenantID: tenant}
		req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, subject))
	}
	rec := httptest.NewRecorder()
	h.HandleList(rec, req)
	var page patPage
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return rec.Code, page
}

func patWalk(t *testing.T, h *restv1.AuditHandler, tenant string) (ids []string, first string) {
	t.Helper()
	query := "?limit=2"
	for {
		code, page := patGet(t, h, tenant, query)
		if code != http.StatusOK {
			t.Fatalf("list: %d", code)
		}
		for _, ev := range page.Data {
			ids = append(ids, ev.ID)
		}
		if !page.Meta.Page.HasMore {
			return ids, first
		}
		if first == "" {
			first = page.Meta.Page.NextCursor
		}
		query = "?limit=2&cursor=" + page.Meta.Page.NextCursor
	}
}

func patConformListAPI(t *testing.T, b patBackend) {
	svc := patService(b)
	suffix := fmt.Sprintf("-%d", time.Now().UnixNano())
	tenantA, tenantB := "rest-a"+suffix, "rest-b"+suffix
	want := map[string][]string{}
	for _, tenant := range []string{tenantA, tenantB} {
		for range 3 {
			ev := patValidEvent(t, tenant)
			if err := patRecord(t, svc, b, ev); err != nil {
				t.Fatalf("record: %v", err)
			}
			want[tenant] = append(want[tenant], ev.ID)
		}
	}
	if _, err := svc.RelayPending(context.Background(), contracts.DefaultRelayBatchSize); err != nil {
		t.Fatalf("relay: %v", err)
	}
	h := restv1.NewAuditHandler(svc)
	got, cursor := patWalk(t, h, tenantA)
	slices.Sort(got)
	slices.Sort(want[tenantA])
	if !slices.Equal(got, want[tenantA]) {
		t.Fatalf("walk returned %v want %v", got, want[tenantA])
	}
	if code, _ := patGet(t, h, tenantB, "?cursor="+cursor); code != http.StatusBadRequest {
		t.Fatalf("foreign cursor: %d", code)
	}
	if code, _ := patGet(t, h, "", ""); code != http.StatusUnauthorized {
		t.Fatalf("no subject: %d", code)
	}
}

func TestAP50_AuditListMemory(t *testing.T) { patConformListAPI(t, patMemoryBackend()) }

func TestAP50_AuditListPostgres(t *testing.T) {
	patConformListAPI(t, patPostgresBackend(patOpenDB(t)))
}

func TestAP98_AuditRouteFailsClosedWithoutRBAC(t *testing.T) {
	mux := http.NewServeMux()
	restv1.NewAuditRouter(restv1.NewAuditHandler(patService(patMemoryBackend())), nil).RegisterRoutes(mux)
	for method, want := range map[string]int{http.MethodGet: http.StatusServiceUnavailable, http.MethodPost: http.StatusMethodNotAllowed} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, constants.EndpointAuditEvents, nil))
		if rec.Code != want {
			t.Fatalf("%s: got %d want %d", method, rec.Code, want)
		}
	}
}
