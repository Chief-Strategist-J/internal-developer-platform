/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts identity-integration endpoints behind RBAC and idempotency middleware using canonical constants.
 2. Invariants:
    - Zero magic route literals; zero business logic; zero inline comments below header.
*/
package restv1

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"internal-developer-platform/src/shared/errors"
	"io"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type IdentityRouter struct {
	handler     *IdentityHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewIdentityRouter(handler *IdentityHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware) *IdentityRouter {
	return &IdentityRouter{handler: handler, rbacMiddle: rbacM, idempMiddle: idempM}
}

func (r *IdentityRouter) guard(resource authz.Resource, action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(resource, action, requireOwnIdentity(next))
}

const (
	errUnreadableBody   = "request body could not be read"
	errNoPrincipal      = "authenticated principal is required"
	errApproverMismatch = "approver does not match the authenticated principal"
)

type bodyIdentity struct {
	TenantID string `json:"tenantId"`
	Approver string `json:"approver"`
}

func requireOwnIdentity(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var raw []byte
		err := instrument.SpanWithDepth(req.Context(), contracts.SpanMiddlewareBody, instrument.D2, func(context.Context) error {
			var readErr error
			raw, readErr = io.ReadAll(req.Body)
			return instrument.FromExternal(readErr)
		})
		var tooLarge *http.MaxBytesError
		if stderrors.As(err, &tooLarge) {
			middleware.WriteProblem(w, req, http.StatusRequestEntityTooLarge, constants.ErrCodePayloadTooLarge, errUnreadableBody)
			return
		}
		if err != nil {
			middleware.WriteProblem(w, req, http.StatusBadRequest, constants.ErrCodeValidationFailed, errUnreadableBody)
			return
		}
		req.Body = io.NopCloser(bytes.NewReader(raw))
		var claimed bodyIdentity
		_ = json.NewDecoder(bytes.NewReader(raw)).Decode(&claimed)
		if err := instrument.SpanWithDepth(req.Context(), contracts.SpanMiddlewareOwnID, instrument.D2, func(ctx context.Context) error {
			return checkOwnIdentity(req.WithContext(ctx), claimed)
		}); err != nil {
			middleware.WriteDomainError(w, req, err, http.StatusForbidden)
			return
		}
		next(w, req)
	}
}

func checkOwnIdentity(req *http.Request, claimed bodyIdentity) error {
	sub := middleware.GetSubjectFromContext(req.Context())
	if sub == nil {
		return errors.NewUnauthorizedError(errNoPrincipal)
	}
	if err := middleware.VerifyPrincipalMatch(req, strings.TrimSpace(claimed.TenantID)); err != nil {
		return err
	}
	if approver := strings.TrimSpace(claimed.Approver); approver != "" && approver != sub.ID {
		return errors.NewForbiddenError(errApproverMismatch)
	}
	return nil
}

func (r *IdentityRouter) wrapUnsafe(next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired("", next)
}

func (r *IdentityRouter) wrapOptional(next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.Wrap(next)
}

func allowIDMethod(fn http.HandlerFunc, methods ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		for _, m := range methods {
			if req.Method == m {
				fn(w, req)
				return
			}
		}
		middleware.WriteMethodNotAllowed(w, req, methods...)
	}
}

func (r *IdentityRouter) RegisterRoutes(mux *http.ServeMux) {
	r.registerOIDCRoutes(mux)
	r.registerSCIMAndMappingRoutes(mux)
	r.registerUserAndSessionRoutes(mux)
	r.registerTrustAndWorkloadRoutes(mux)
}

func (r *IdentityRouter) registerGetPostRoute(mux *http.ServeMux, pattern string, resource authz.Resource, handler http.HandlerFunc) {
	read := r.guard(resource, authz.ActionRead, handler)
	write := r.guard(resource, authz.ActionWrite, r.wrapUnsafe(handler))
	mux.HandleFunc(pattern, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			read(w, req)
		case http.MethodPost:
			write(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
}

func (r *IdentityRouter) registerOIDCRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointIdentityOIDCAuthorize, allowIDMethod(r.handler.HandleOIDCAuthorize, http.MethodGet))
	mux.HandleFunc(constants.EndpointIdentityOIDCCallback, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			r.handler.HandleOIDCCallback(w, req)
		case http.MethodPost:
			r.wrapOptional(r.handler.HandleOIDCCallback)(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	mux.HandleFunc(constants.EndpointIdentityOIDCBackchannelLogout, allowIDMethod(r.handler.HandleOIDCBackchannelLogout, http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentitySSFEvents, allowIDMethod(r.handler.HandleSSFEvents, http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentitySessionsRefresh, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSessionsRefresh)), http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentitySessionsLogout, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionRead, r.wrapUnsafe(r.handler.HandleSessionsLogout)), http.MethodPost))
}

func (r *IdentityRouter) registerSCIMAndMappingRoutes(mux *http.ServeMux) {
	r.registerGetPostRoute(mux, constants.EndpointIdentitySCIMUsers, authz.ResourceAuth, r.handler.HandleSCIMUsers)
	r.registerSCIMUserItemRoute(mux)
	r.registerGetPostRoute(mux, constants.EndpointIdentitySCIMGroups, authz.ResourceAuth, r.handler.HandleSCIMGroups)
	mux.HandleFunc(constants.EndpointIdentitySCIMGroupsPrefix, r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSCIMGroupByID)))
	mux.HandleFunc(constants.EndpointIdentityReconcileTrigger, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleReconcileTrigger)), http.MethodPost))
	r.registerGetPostRoute(mux, constants.EndpointIdentityGroupMappings, authz.ResourceAuth, r.handler.HandleGroupMappings)
	mux.HandleFunc(constants.EndpointIdentityGroupMappingsPrefix, r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleGroupMappingByID)))
	mux.HandleFunc(constants.EndpointIdentityGroupMappingsApprove, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleGroupMappingsApprove)), http.MethodPost))
}

func (r *IdentityRouter) registerSCIMUserItemRoute(mux *http.ServeMux) {
	read := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleSCIMUserByID)
	write := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSCIMUserByID))
	mux.HandleFunc(constants.EndpointIdentitySCIMUsersPrefix, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			read(w, req)
		case http.MethodPatch, http.MethodPut, http.MethodDelete:
			write(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet, http.MethodPatch, http.MethodPut)
		}
	})
}

func (r *IdentityRouter) registerUserAndSessionRoutes(mux *http.ServeMux) {
	r.registerProvidersAndIssuers(mux)
	userRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleUserByID)
	userWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleUserByID))
	mux.HandleFunc(constants.EndpointIdentityUsersPrefix, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			userRead(w, req)
		case http.MethodPatch, http.MethodDelete:
			userWrite(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet, http.MethodPatch)
		}
	})
	mux.HandleFunc(constants.EndpointIdentityUsersApprove, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleUsersApprove)), http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentitySessions, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleSessions), http.MethodGet))
	r.registerSessionItemRoute(mux)
}

func (r *IdentityRouter) registerProvidersAndIssuers(mux *http.ServeMux) {
	provRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleProviders)
	provWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleIssuers))
	mux.HandleFunc(constants.EndpointIdentityProviders, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			provRead(w, req)
		case http.MethodPost:
			provWrite(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	r.registerGetPostRoute(mux, constants.EndpointIdentityIssuers, authz.ResourceAuth, r.handler.HandleIssuers)
}

func (r *IdentityRouter) registerSessionItemRoute(mux *http.ServeMux) {
	sessRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleSessionByID)
	sessWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSessionByID))
	mux.HandleFunc(constants.EndpointIdentitySessionsPrefix, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			sessRead(w, req)
		case http.MethodDelete:
			sessWrite(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet)
		}
	})
}

func (r *IdentityRouter) registerTrustAndWorkloadRoutes(mux *http.ServeMux) {
	r.registerGetPostRoute(mux, constants.EndpointIdentityCITrust, authz.ResourceAuth, r.handler.HandleCITrust)
	ciRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleCITrustByID)
	ciWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleCITrustByID))
	mux.HandleFunc(constants.EndpointIdentityCITrustPrefix, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			ciRead(w, req)
		case http.MethodPost, http.MethodDelete:
			ciWrite(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet, http.MethodPost)
		}
	})
	mux.HandleFunc(constants.EndpointIdentityTokensExchange, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionExecute, r.wrapOptional(r.handler.HandleTokensExchange)), http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentityMFAStepUp, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleMFAStepUp)), http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentityBreakglassActivate, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionExecute, r.wrapUnsafe(r.handler.HandleBreakglassActivate)), http.MethodPost))
	r.registerGetPostRoute(mux, constants.EndpointIdentityWorkloadIdentities, authz.ResourceInfrastructure, r.handler.HandleWorkloadIdentities)
	mux.HandleFunc(constants.EndpointIdentityAuditLogs, allowIDMethod(r.guard(authz.ResourceAuditLogs, authz.ActionRead, r.handler.HandleAuditLogs), http.MethodGet))
}

func (r *IdentityRouter) KernelRoutes() []kernel.Route {
	mux := http.NewServeMux()
	r.RegisterRoutes(mux)
	routes := append(r.coreIdentityKernelRoutes(), r.adminIdentityKernelRoutes()...)
	for i := range routes {
		routes[i].Handler = mux
	}
	return routes
}

func (r *IdentityRouter) coreIdentityKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityOIDCAuthorize, Handler: http.HandlerFunc(r.handler.HandleOIDCAuthorize)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityOIDCCallback, Handler: http.HandlerFunc(r.handler.HandleOIDCCallback)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityOIDCCallback, Handler: http.HandlerFunc(r.handler.HandleOIDCCallback)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentitySessionsRefresh, Handler: http.HandlerFunc(r.handler.HandleSessionsRefresh)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentitySessionsLogout, Handler: http.HandlerFunc(r.handler.HandleSessionsLogout)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityOIDCBackchannelLogout, Handler: http.HandlerFunc(r.handler.HandleOIDCBackchannelLogout)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentitySSFEvents, Handler: http.HandlerFunc(r.handler.HandleSSFEvents)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentitySCIMUsers, Handler: http.HandlerFunc(r.handler.HandleSCIMUsers)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentitySCIMUsers, Handler: http.HandlerFunc(r.handler.HandleSCIMUsers)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentitySCIMUsersPrefix, Handler: http.HandlerFunc(r.handler.HandleSCIMUserByID)},
		{Method: http.MethodPatch, Pattern: constants.EndpointIdentitySCIMUsersPrefix, Handler: http.HandlerFunc(r.handler.HandleSCIMUserByID)},
		{Method: http.MethodDelete, Pattern: constants.EndpointIdentitySCIMUsersPrefix, Handler: http.HandlerFunc(r.handler.HandleSCIMUserByID)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentitySCIMGroups, Handler: http.HandlerFunc(r.handler.HandleSCIMGroups)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentitySCIMGroups, Handler: http.HandlerFunc(r.handler.HandleSCIMGroups)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityReconcileTrigger, Handler: http.HandlerFunc(r.handler.HandleReconcileTrigger)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityGroupMappings, Handler: http.HandlerFunc(r.handler.HandleGroupMappings)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityGroupMappings, Handler: http.HandlerFunc(r.handler.HandleGroupMappings)},
		{Method: http.MethodDelete, Pattern: constants.EndpointIdentityGroupMappingsPrefix, Handler: http.HandlerFunc(r.handler.HandleGroupMappingByID)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityGroupMappingsApprove, Handler: http.HandlerFunc(r.handler.HandleGroupMappingsApprove)},
	}
}

func (r *IdentityRouter) adminIdentityKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityProviders, Handler: http.HandlerFunc(r.handler.HandleProviders)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityProviders, Handler: http.HandlerFunc(r.handler.HandleIssuers)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityIssuers, Handler: http.HandlerFunc(r.handler.HandleIssuers)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityIssuers, Handler: http.HandlerFunc(r.handler.HandleIssuers)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityUsersPrefix, Handler: http.HandlerFunc(r.handler.HandleUserByID)},
		{Method: http.MethodPatch, Pattern: constants.EndpointIdentityUsersPrefix, Handler: http.HandlerFunc(r.handler.HandleUserByID)},
		{Method: http.MethodDelete, Pattern: constants.EndpointIdentityUsersPrefix, Handler: http.HandlerFunc(r.handler.HandleUserByID)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityUsersApprove, Handler: http.HandlerFunc(r.handler.HandleUsersApprove)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentitySessions, Handler: http.HandlerFunc(r.handler.HandleSessions)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentitySessionsPrefix, Handler: http.HandlerFunc(r.handler.HandleSessionByID)},
		{Method: http.MethodDelete, Pattern: constants.EndpointIdentitySessionsPrefix, Handler: http.HandlerFunc(r.handler.HandleSessionByID)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityCITrust, Handler: http.HandlerFunc(r.handler.HandleCITrust)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityCITrust, Handler: http.HandlerFunc(r.handler.HandleCITrust)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityCITrustPrefix, Handler: http.HandlerFunc(r.handler.HandleCITrustByID)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityCITrustPrefix, Handler: http.HandlerFunc(r.handler.HandleCITrustByID)},
		{Method: http.MethodDelete, Pattern: constants.EndpointIdentityCITrustPrefix, Handler: http.HandlerFunc(r.handler.HandleCITrustByID)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityTokensExchange, Handler: http.HandlerFunc(r.handler.HandleTokensExchange)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityMFAStepUp, Handler: http.HandlerFunc(r.handler.HandleMFAStepUp)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityBreakglassActivate, Handler: http.HandlerFunc(r.handler.HandleBreakglassActivate)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityWorkloadIdentities, Handler: http.HandlerFunc(r.handler.HandleWorkloadIdentities)},
		{Method: http.MethodPost, Pattern: constants.EndpointIdentityWorkloadIdentities, Handler: http.HandlerFunc(r.handler.HandleWorkloadIdentities)},
		{Method: http.MethodGet, Pattern: constants.EndpointIdentityAuditLogs, Handler: http.HandlerFunc(r.handler.HandleAuditLogs)},
	}
}
