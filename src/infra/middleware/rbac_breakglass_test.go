package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestIsPlatformPrincipal(t *testing.T) {
	cases := []struct {
		name string
		sub  *authz.SubjectContext
		want bool
	}{
		{name: "nil subject", sub: nil, want: false},
		{name: "developer role", sub: &authz.SubjectContext{ID: "u1", TenantID: "t1", Roles: []string{"Developer"}}, want: false},
		{name: "wildcard permission", sub: &authz.SubjectContext{ID: "u2", TenantID: "t1", Permissions: []authz.Permission{{Resource: authz.ResourceAll, Action: authz.ActionAll}}}, want: true},
		{name: "platform admin role", sub: &authz.SubjectContext{ID: "u3", TenantID: "t1", Roles: []string{authz.RolePlatformAdmin}}, want: true},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.sub != nil {
			req = req.WithContext(context.WithValue(req.Context(), SubjectContextKey, tc.sub))
		}
		if got := IsPlatformPrincipal(req); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
