/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RBAC INGRESS MIDDLEWARE

 1. Ingress Execution (G-06, VI.1 #9):
    - Extracts Bearer JWT and ABAC / Break-Glass / Split-Brain HTTP headers.
    - Delegates authorization strictly through the kernel authz.Authorizer capability (X-02).
    - Stores verified *authz.SubjectContext on request context without importing feature internals (G-01).
    - Zero mid-function inline comments.
*/
package middleware

import (
	"context"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type contextKey string

const SubjectContextKey contextKey = "rbac_subject"

type RBACMiddleware struct {
	authorizer authz.Authorizer
	policy     ingressPolicy
}

type ingressPolicy struct {
	production       bool
	changeFreeze     bool
	requireStepUpMFA bool
}

const (
	msgAuthzUnavailable     = "The authorization service is temporarily unavailable. Wait for the Retry-After interval, then resend the same request unchanged."
	environmentProduction   = "production"
	msgAuthenticationFailed = "The bearer credential is missing, invalid or expired. Obtain a valid access token and resend with the header Authorization: Bearer <token>."
	msgAccessDenied         = "The authenticated principal is not permitted to perform this operation. Stop and request the required access from your tenant administrator."
)

func (m *RBACMiddleware) WithServerPolicy(cfg *config.AppConfig) *RBACMiddleware {
	if cfg != nil {
		m.policy = ingressPolicy{
			production:       strings.EqualFold(strings.TrimSpace(cfg.Environment), environmentProduction),
			changeFreeze:     cfg.RBAC.ChangeFreezeActive,
			requireStepUpMFA: cfg.RBAC.RequireStepUpMFA,
		}
	}
	return m
}

func (p ingressPolicy) tighten(req authz.RouteCheckRequest) authz.RouteCheckRequest {
	if !p.production || req.Action == authz.ActionRead || !(p.changeFreeze || p.requireStepUpMFA) {
		return req
	}
	req.TargetEnvironment = environmentProduction
	req.ChangeFreezeActive = req.ChangeFreezeActive || p.changeFreeze
	req.RequireStepUpMFA = req.RequireStepUpMFA || p.requireStepUpMFA
	return req
}

func NewRBACMiddleware(authorizer authz.Authorizer) *RBACMiddleware {
	return &RBACMiddleware{authorizer: authorizer}
}

func (m *RBACMiddleware) RequirePermission(resource authz.Resource, action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	return m.require(buildRouteCheckRequest(resource, action), next)
}

// Allows asks the authorizer about a second permission of an already verified subject; any failure is a no.
func (m *RBACMiddleware) Allows(ctx context.Context, subject *authz.SubjectContext, resource authz.Resource, action authz.Action) bool {
	if m.authorizer == nil || subject == nil {
		return false
	}
	decision, err := m.authorizer.Check(ctx, authz.CheckRequest{
		Principal: kernel.Principal{Subject: subject.ID, TenantID: subject.TenantID, Roles: subject.Roles},
		Resource:  string(resource), Action: string(action), TenantID: subject.TenantID,
	})
	return err == nil && (decision == authz.DecisionPermit || decision == authz.DecisionElevatedPermit)
}

// RequireAuthenticated admits any verified principal, for operations on the caller's own state.
func (m *RBACMiddleware) RequireAuthenticated(next http.HandlerFunc) http.HandlerFunc {
	return m.require(authz.RouteCheckRequest{Action: authz.ActionWrite, AuthenticationOnly: true}, next)
}

func (m *RBACMiddleware) require(check authz.RouteCheckRequest, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var authSubject *authz.SubjectContext
		var allowed bool
		_ = instrument.Span(r.Context(), "middleware.authorize", func(ctx context.Context) error {
			authSubject, allowed = m.evaluateAuthorization(ctx, w, r, check)
			return nil
		})
		if !allowed {
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), SubjectContextKey, authSubject)))
	}
}

func (m *RBACMiddleware) evaluateAuthorization(ctx context.Context, w http.ResponseWriter, r *http.Request, check authz.RouteCheckRequest) (*authz.SubjectContext, bool) {
	instrument.SetAttrs(ctx,
		attribute.String("app.role", "middleware"),
		attribute.String("authz.resource", string(check.Resource)),
		attribute.String("authz.action", string(check.Action)),
	)
	subject, ok := m.authenticateSubject(ctx, w, r, check)
	if !ok {
		return nil, false
	}
	if !m.verifyOverrides(ctx, w, r, subject) {
		return nil, false
	}
	if !enforcePrincipalMatchAndRate(ctx, w, r, subject) {
		return nil, false
	}
	instrument.AddEvent(ctx, "authz.decision", attribute.String("outcome", "allowed"))
	return subject, true
}

func (m *RBACMiddleware) authenticateSubject(ctx context.Context, w http.ResponseWriter, r *http.Request, check authz.RouteCheckRequest) (*authz.SubjectContext, bool) {
	if m.authorizer == nil {
		instrument.AddEvent(ctx, "authz.decision", attribute.String("outcome", "unavailable"))
		WriteProblem(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", msgAuthzUnavailable)
		return nil, false
	}
	authHeader := r.Header.Get(constants.HeaderAuthorization)
	if authHeader == "" || !strings.HasPrefix(authHeader, constants.BearerPrefix) {
		instrument.AddEvent(ctx, "authz.decision", attribute.String("outcome", "missing_token"))
		WriteProblem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", msgAuthenticationFailed)
		return nil, false
	}
	evalReq := m.policy.tighten(check)
	subject, err := m.authorizer.AuthenticateAndAuthorizeHTTP(ctx, strings.TrimPrefix(authHeader, constants.BearerPrefix), evalReq)
	if err != nil {
		writeAuthorizationFailure(ctx, w, r, err)
		return nil, false
	}
	return subject, true
}

func writeAuthorizationFailure(ctx context.Context, w http.ResponseWriter, r *http.Request, err error) {
	logUnmappedCause(r, err)
	appErr := MapErrorToApplicationError(err)
	switch {
	case sharedErrors.IsUnauthorizedError(err):
		appErr = sharedErrors.NewUnauthorizedError(msgAuthenticationFailed)
	case sharedErrors.IsForbiddenError(err) || appErr.StatusCode < http.StatusInternalServerError:
		appErr = sharedErrors.NewForbiddenError(msgAccessDenied)
	}
	instrument.AddEvent(ctx, "authz.decision", attribute.String("outcome", "denied"), attribute.Int("http.status_code", appErr.StatusCode))
	WriteApplicationProblem(w, r, appErr)
}

func (m *RBACMiddleware) verifyOverrides(ctx context.Context, w http.ResponseWriter, r *http.Request, subject *authz.SubjectContext) bool {
	if impersonateUser := r.Header.Get(constants.HeaderXImpersonateUser); impersonateUser != "" {
		callerMTLS := r.TLS != nil && len(r.TLS.PeerCertificates) > 0
		targetProtected := strings.EqualFold(impersonateUser, "PlatformAdmin") || strings.EqualFold(impersonateUser, "admin")
		if err := m.authorizer.VerifyImpersonation(ctx, callerMTLS, subjectHasImpersonateGrant(*subject), targetProtected); err != nil {
			instrument.AddEvent(ctx, "authz.decision", attribute.String("outcome", "impersonation_denied"))
			writeOverrideDenied(w, r, err)
			return false
		}
	}
	if delegationTenant := r.Header.Get(constants.HeaderXDelegationTenant); delegationTenant != "" {
		if err := m.authorizer.VerifyDelegationScope(ctx, true, subject.TenantID, delegationTenant); err != nil {
			instrument.AddEvent(ctx, "authz.decision", attribute.String("outcome", "delegation_denied"))
			writeOverrideDenied(w, r, err)
			return false
		}
	}
	return true
}

func writeOverrideDenied(w http.ResponseWriter, r *http.Request, err error) {
	logUnmappedCause(r, err)
	if appErr := MapErrorToApplicationError(err); appErr.StatusCode >= http.StatusInternalServerError {
		WriteApplicationProblem(w, r, appErr)
		return
	}
	WriteApplicationProblem(w, r, sharedErrors.NewForbiddenError(msgAccessDenied))
}

func enforcePrincipalMatchAndRate(ctx context.Context, w http.ResponseWriter, r *http.Request, subject *authz.SubjectContext) bool {
	instrument.SetAttrs(ctx, attribute.String("tenant.id", subject.TenantID), attribute.String("principal.id", subject.ID))
	ctxWithSub := context.WithValue(ctx, SubjectContextKey, subject)
	if matchErr := VerifyPrincipalMatch(r.WithContext(ctxWithSub), ""); matchErr != nil {
		instrument.AddEvent(ctx, "authz.decision", attribute.String("outcome", "tenant_mismatch"))
		WriteApplicationProblem(w, r, matchErr.(*sharedErrors.ApplicationError))
		return false
	}
	observability.BindRequestTenant(ctx, subject.TenantID)
	if !AllowPrincipalRequest(subject.ID, subject.TenantID, subject.ClientType) {
		instrument.AddEvent(ctx, "authz.decision", attribute.String("outcome", "rate_limited"))
		WriteProblem(w, r, http.StatusTooManyRequests, constants.ErrCodeRateLimited, "The principal or tenant rate limit was exceeded. Slow down, wait for the Retry-After interval, then resend.")
		return false
	}
	if r.Method == http.MethodDelete && strings.EqualFold(subject.ClientType, constants.SubjectTypeAgent) {
		WriteProblem(w, r, http.StatusForbidden, constants.ErrCodeForbidden, "Agents cannot run destructive operations without a person's approval.")
		return false
	}
	return !rejectNegotiationAndMedia(w, r, requestIDPattern())
}

func GetSubjectFromContext(ctx context.Context) *authz.SubjectContext {
	val := ctx.Value(SubjectContextKey)
	if val == nil {
		return nil
	}
	if sub, ok := val.(*authz.SubjectContext); ok {
		return sub
	}
	return nil
}

func buildRouteCheckRequest(resource authz.Resource, action authz.Action) authz.RouteCheckRequest {
	return authz.RouteCheckRequest{Resource: resource, Action: action}
}

func subjectHasImpersonateGrant(sub authz.SubjectContext) bool {
	for _, p := range sub.Permissions {
		if strings.EqualFold(string(p.Resource), "iam") && strings.EqualFold(string(p.Action), "impersonate") {
			return true
		}
		if p.Resource == authz.ResourceAll && p.Action == authz.ActionAll {
			return true
		}
	}
	return false
}
