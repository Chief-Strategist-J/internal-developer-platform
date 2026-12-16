package restv1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type viewerOnly struct{}

func (viewerOnly) Check(context.Context, authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	return authz.DecisionPermit, nil
}

func (viewerOnly) AuthenticateAndAuthorizeHTTP(_ context.Context, _ string, req authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	if req.Action != authz.ActionRead {
		return nil, sharedErrors.NewForbiddenError("viewer cannot write")
	}
	return &authz.SubjectContext{ID: "viewer", TenantID: "tenant-a"}, nil
}

func (viewerOnly) VerifyImpersonation(context.Context, bool, bool, bool) error { return nil }

func (viewerOnly) VerifyDelegationScope(context.Context, bool, string, string) error { return nil }

func TestReadRoutes_RejectWritesFromViewer(t *testing.T) {
	mux := http.NewServeMux()
	NewDisasterRecoveryRouter(nil, middleware.NewRBACMiddleware(viewerOnly{})).RegisterRoutes(mux)

	for _, path := range []string{
		constants.EndpointDRPlansPrefix,
		constants.EndpointDRFailbacksPrefix,
		constants.EndpointDRDrillsPrefix,
		constants.EndpointDRRestoresPrefix,
	} {
		req := httptest.NewRequest(http.MethodPost, path+"x", nil)
		req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"token")
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("POST %s = %d, want 403", path, rec.Code)
		}
	}
}
