package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type captureAuthz struct {
	authz.Authorizer
	got *authz.RouteCheckRequest
}

func (c captureAuthz) AuthenticateAndAuthorizeHTTP(_ context.Context, _ string, req authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	*c.got = req
	return &authz.SubjectContext{}, nil
}

func TestRouteCheck_IgnoresCallerSuppliedBreakGlass(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set(constants.HeaderXBreakGlassTicket, "INC-1")
	req.Header.Set(constants.HeaderXBreakGlassApproved, "true")
	req.Header.Set(constants.HeaderXBreakGlassDualAuth, "true")
	req.Header.Set(constants.HeaderXBreakGlassTTL, "60")

	req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"token")
	var got authz.RouteCheckRequest
	m := &RBACMiddleware{authorizer: captureAuthz{got: &got}}
	if _, ok := m.authenticateSubject(req.Context(), httptest.NewRecorder(), req, authz.ResourceInfrastructure, authz.ActionWrite); !ok {
		t.Fatal("authentication rejected")
	}

	if got.BreakGlassTicketID != "" || got.BreakGlassApproved || got.BreakGlassDualAuth {
		t.Fatalf("headers granted break-glass: %+v", got)
	}
}
