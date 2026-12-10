// Package middlewaretest attaches a verified principal to requests in handler tests that run without RBAC.
package middlewaretest

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

// HeaderPrincipal overrides the principal ID of a test request.
const HeaderPrincipal = "X-Test-Principal"

// As serves next as a principal of the tenant the request names, or of fallbackTenant when it names none.
func As(next http.Handler, fallbackTenant ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		tenant := cmp.Or(r.Header.Get(constants.HeaderXTenantID), q.Get("tenantId"), q.Get("tenant"), bodyTenant(r))
		if tenant == "" && len(fallbackTenant) > 0 {
			tenant = fallbackTenant[0]
		}
		sub := &authz.SubjectContext{ID: cmp.Or(r.Header.Get(HeaderPrincipal), "test-principal"), TenantID: tenant}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), middleware.SubjectContextKey, sub)))
	})
}

func bodyTenant(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	raw, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	for _, key := range []string{"tenantId", "tenant_id", "tenant_ref", "tenantRef", "tenant"} {
		if v, ok := body[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}
