/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PRINCIPAL TENANT SCOPE MIDDLEWARE (AP-02)

1. Purpose:
  - Resolves the tenant ONLY from the verified principal and binds it to the request context
    so repositories load and mutate inside a tenant-scoped transaction.

2. Invariants:
  - No authenticated subject or no tenant on the subject => 401 (fail closed); never reads tenant from body, query or headers.
*/
package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func PrincipalTenant(r *http.Request) (string, bool) {
	sub := GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.TenantID) == "" {
		return "", false
	}
	return strings.TrimSpace(sub.TenantID), true
}

func tracedTenant(r *http.Request) (tenant string, ok bool) {
	instrument.Step(r.Context(), "middleware.tenant", func(ctx context.Context) string {
		if tenant, ok = PrincipalTenant(r); !ok {
			return "denied"
		}
		observability.BindRequestTenant(ctx, tenant)
		instrument.SetAttrs(ctx, attribute.String("tenant.id", tenant))
		return ""
	})
	return tenant, ok
}

func RequireTenantScope(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenant, ok := tracedTenant(r)
		if !ok {
			WriteApplicationProblem(w, r, sharedErrors.NewUnauthorizedError("authenticated tenant principal is required"))
			return
		}
		next(w, r.WithContext(db.WithTenantScope(r.Context(), tenant)))
	}
}

func BindPrincipalActor(w http.ResponseWriter, r *http.Request, field *string) bool {
	sub := GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.ID) == "" {
		WriteApplicationProblem(w, r, sharedErrors.NewUnauthorizedError("authenticated principal is required"))
		return false
	}
	if v := strings.TrimSpace(*field); v != "" && v != sub.ID {
		WriteProblem(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "actor in body does not match the authenticated principal")
		return false
	}
	*field = sub.ID
	return true
}

func RequireIfMatch(w http.ResponseWriter, r *http.Request, currentVersion int64) bool {
	ifMatch := strings.TrimSpace(r.Header.Get(constants.HeaderIfMatch))
	if ifMatch == "" {
		WriteProblem(w, r, http.StatusPreconditionRequired, constants.ErrCodePreconditionRequired, "If-Match header is required")
		return false
	}
	if etag := fmt.Sprintf(`"%d"`, currentVersion); ifMatch != etag {
		w.Header().Set(constants.HeaderETag, etag)
		WriteProblem(w, r, http.StatusPreconditionFailed, constants.ErrCodePreconditionFailed, "If-Match ETag does not match current version")
		return false
	}
	return true
}

func BindPrincipalDBScope(isPlatform func(*http.Request) bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenant, ok := tracedTenant(r)
		if !ok {
			WriteApplicationProblem(w, r, sharedErrors.NewUnauthorizedError("authenticated tenant principal is required"))
			return
		}
		sc := db.Scope{TenantID: tenant, Platform: isPlatform != nil && isPlatform(r)}
		next(w, r.WithContext(db.WithScope(r.Context(), sc)))
	}
}

func IsPlatformPrincipal(r *http.Request) bool {
	sub := GetSubjectFromContext(r.Context())
	if sub == nil {
		return false
	}
	for _, p := range sub.Permissions {
		if p.Resource == authz.ResourceAll && p.Action == authz.ActionAll {
			return true
		}
	}
	for _, role := range sub.Roles {
		if role == authz.RolePlatformAdmin {
			return true
		}
	}
	return false
}
