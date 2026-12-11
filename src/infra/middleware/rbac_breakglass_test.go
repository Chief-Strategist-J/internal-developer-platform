package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestRouteCheck_IgnoresCallerSuppliedBreakGlass(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set(constants.HeaderXBreakGlassTicket, "INC-1")
	req.Header.Set(constants.HeaderXBreakGlassApproved, "true")
	req.Header.Set(constants.HeaderXBreakGlassDualAuth, "true")
	req.Header.Set(constants.HeaderXBreakGlassTTL, "60")

	got := buildRouteCheckRequestFromHTTP(req, "tenant-a", authz.ResourceInfrastructure, authz.ActionWrite)

	if got.BreakGlassTicketID != "" || got.BreakGlassApproved || got.BreakGlassDualAuth {
		t.Fatalf("headers granted break-glass: %+v", got)
	}
}
