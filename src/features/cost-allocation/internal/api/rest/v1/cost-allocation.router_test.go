package restv1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestOperatorOnly_AllowsOnlyTheConfiguredTenant(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	for _, tc := range []struct {
		operator, caller string
		want             int
	}{
		{"operator", "operator", http.StatusOK},
		{"operator", "other", http.StatusNotFound},
		{"", "operator", http.StatusNotFound},
	} {
		router := &CostAllocationRouter{rbacMiddle: &middleware.RBACMiddleware{}, operator: tc.operator}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, &authz.SubjectContext{TenantID: tc.caller}))
		rec := httptest.NewRecorder()
		router.operatorOnly(errors.NewNotFoundError(errRunNotFound), ok)(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("operator %q caller %q: got %d, want %d", tc.operator, tc.caller, rec.Code, tc.want)
		}
	}
}
