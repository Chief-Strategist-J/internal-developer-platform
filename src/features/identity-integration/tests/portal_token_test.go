package tests

import (
	"testing"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/domain/rules"
)

func TestOnlyApprovedCodeSignInsEarnAPortalToken(t *testing.T) {
	code := contracts.OIDCCallbackRequest{State: "state", Code: "code"}
	active := contracts.IdentityUser{Status: contracts.UserStatusActive}
	if !rules.EarnsPortalToken(code, active) {
		t.Fatal("approved code sign-in refused")
	}
	for name, c := range map[string]struct {
		req  contracts.OIDCCallbackRequest
		user contracts.IdentityUser
	}{
		"pending user": {code, contracts.IdentityUser{Status: contracts.UserStatusPendingApproval}},
		"no state":     {contracts.OIDCCallbackRequest{Code: "code"}, active},
	} {
		if rules.EarnsPortalToken(c.req, c.user) {
			t.Fatal(name, "must not earn a token")
		}
	}
}
