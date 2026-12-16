/*
ALGORITHM & ARCHITECTURE BLUEPRINT: REQUEST-SCOPED TENANT / PLATFORM SCOPE CARRIER

1. Purpose:
  - Carries the tenant resolved from the verified principal (or an explicit platform scope for
    internal reapers/relays) down to repository adapters so every query runs inside a scoped transaction.

2. Invariants:
  - Absent scope means fail closed; platform scope is never derived from request input.
*/
package db

import (
	"context"
	"errors"
	"strings"
)

var ErrScopeRequired = errors.New("tenant or platform scope is required")

type scopeCtxKey struct{}

type Scope struct {
	TenantID string
	Platform bool
}

func WithTenantScope(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, scopeCtxKey{}, Scope{TenantID: strings.TrimSpace(tenantID)})
}

func WithScope(ctx context.Context, sc Scope) context.Context {
	sc.TenantID = strings.TrimSpace(sc.TenantID)
	return context.WithValue(ctx, scopeCtxKey{}, sc)
}

func WithPlatformScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, scopeCtxKey{}, Scope{Platform: true})
}

func ScopeFromContext(ctx context.Context) (Scope, error) {
	sc, ok := ctx.Value(scopeCtxKey{}).(Scope)
	if !ok || (!sc.Platform && sc.TenantID == "") {
		return Scope{}, ErrScopeRequired
	}
	return sc, nil
}
