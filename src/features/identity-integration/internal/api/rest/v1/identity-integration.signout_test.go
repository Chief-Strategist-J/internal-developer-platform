package restv1

import (
	"context"
	"net/http"
	"testing"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestMaySignOutOwnSessionOrWithAuthWrite(t *testing.T) {
	session := &contracts.IdentitySession{UserID: "usr-1", Issuer: "idp", Subject: "alice"}
	cases := []struct {
		name string
		sub  authz.SubjectContext
		want bool
	}{
		{"own user id", authz.SubjectContext{ID: "usr-1"}, true},
		{"own subject", authz.SubjectContext{ID: "idp|alice"}, true},
		{"someone else", authz.SubjectContext{ID: "usr-2"}, false},
		{"auth writer", authz.SubjectContext{ID: "usr-2", Permissions: []authz.Permission{{Resource: authz.ResourceAuth, Action: authz.ActionWrite}}}, true},
	}
	for _, tc := range cases {
		ctx := context.WithValue(context.Background(), middleware.SubjectContextKey, &tc.sub)
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := maySignOut(r, session); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}
