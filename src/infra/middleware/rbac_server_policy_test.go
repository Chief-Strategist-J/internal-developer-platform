package middleware

import (
	"testing"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestServerPolicyAppliesWithoutCallerHeaders(t *testing.T) {
	cfg := &config.AppConfig{Environment: "production"}
	cfg.RBAC.ChangeFreezeActive = true
	policy := NewRBACMiddleware(nil).WithServerPolicy(cfg).policy
	if got := policy.tighten(authz.RouteCheckRequest{Action: authz.ActionWrite}); !got.ChangeFreezeActive || got.TargetEnvironment != environmentProduction {
		t.Fatalf("write must be frozen: %+v", got)
	}
	if got := policy.tighten(authz.RouteCheckRequest{Action: authz.ActionRead}); got.ChangeFreezeActive {
		t.Fatal("reads must stay allowed during a freeze")
	}
}
