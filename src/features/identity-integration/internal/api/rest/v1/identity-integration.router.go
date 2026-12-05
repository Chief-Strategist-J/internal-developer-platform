/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts identity-integration endpoints behind RBAC and idempotency middleware using canonical constants.
 2. Invariants:
    - Zero magic route literals; zero business logic; zero inline comments below header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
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
	return r.rbacMiddle.RequirePermission(resource, action, next)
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
	mux.HandleFunc(constants.EndpointIdentityOIDCAuthorize, allowIDMethod(r.handler.HandleOIDCAuthorize, http.MethodGet))
	mux.HandleFunc(constants.EndpointIdentityOIDCCallback, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleOIDCCallback(w, req)
			return
		}
		if req.Method == http.MethodPost {
			r.wrapOptional(r.handler.HandleOIDCCallback)(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})
	mux.HandleFunc(constants.EndpointIdentityOIDCBackchannelLogout, allowIDMethod(r.handler.HandleOIDCBackchannelLogout, http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentitySSFEvents, allowIDMethod(r.handler.HandleSSFEvents, http.MethodPost))

	sessRefresh := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSessionsRefresh))
	mux.HandleFunc(constants.EndpointIdentitySessionsRefresh, allowIDMethod(sessRefresh, http.MethodPost))
	sessLogout := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSessionsLogout))
	mux.HandleFunc(constants.EndpointIdentitySessionsLogout, allowIDMethod(sessLogout, http.MethodPost))

	scimUsersRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleSCIMUsers)
	scimUsersWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSCIMUsers))
	mux.HandleFunc(constants.EndpointIdentitySCIMUsers, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			scimUsersRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			scimUsersWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})

	scimUserRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleSCIMUserByID)
	scimUserWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSCIMUserByID))
	mux.HandleFunc(constants.EndpointIdentitySCIMUsersPrefix, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			scimUserRead(w, req)
			return
		}
		if req.Method == http.MethodPatch || req.Method == http.MethodPut || req.Method == http.MethodDelete {
			scimUserWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet, http.MethodPatch, http.MethodPut)
	})

	scimGroupsRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleSCIMGroups)
	scimGroupsWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSCIMGroups))
	mux.HandleFunc(constants.EndpointIdentitySCIMGroups, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			scimGroupsRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			scimGroupsWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})

	scimGroupItem := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSCIMGroupByID))
	mux.HandleFunc(constants.EndpointIdentitySCIMGroupsPrefix, scimGroupItem)

	recon := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleReconcileTrigger))
	mux.HandleFunc(constants.EndpointIdentityReconcileTrigger, allowIDMethod(recon, http.MethodPost))

	mapRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleGroupMappings)
	mapWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleGroupMappings))
	mux.HandleFunc(constants.EndpointIdentityGroupMappings, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			mapRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			mapWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})

	mapItem := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleGroupMappingByID))
	mux.HandleFunc(constants.EndpointIdentityGroupMappingsPrefix, mapItem)

	mapApprove := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleGroupMappingsApprove))
	mux.HandleFunc(constants.EndpointIdentityGroupMappingsApprove, allowIDMethod(mapApprove, http.MethodPost))

	providersRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleProviders)
	providersWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleIssuers))
	mux.HandleFunc(constants.EndpointIdentityProviders, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			providersRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			providersWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})

	issuersRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleIssuers)
	issuersWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleIssuers))
	mux.HandleFunc(constants.EndpointIdentityIssuers, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			issuersRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			issuersWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})

	userRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleUserByID)
	userWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleUserByID))
	mux.HandleFunc(constants.EndpointIdentityUsersPrefix, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			userRead(w, req)
			return
		}
		if req.Method == http.MethodPatch || req.Method == http.MethodDelete {
			userWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet, http.MethodPatch)
	})

	userApprove := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleUsersApprove))
	mux.HandleFunc(constants.EndpointIdentityUsersApprove, allowIDMethod(userApprove, http.MethodPost))

	sessionsRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleSessions)
	mux.HandleFunc(constants.EndpointIdentitySessions, allowIDMethod(sessionsRead, http.MethodGet))

	sessRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleSessionByID)
	sessWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleSessionByID))
	mux.HandleFunc(constants.EndpointIdentitySessionsPrefix, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			sessRead(w, req)
			return
		}
		if req.Method == http.MethodDelete {
			sessWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet)
	})

	ciRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleCITrust)
	ciWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleCITrust))
	mux.HandleFunc(constants.EndpointIdentityCITrust, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			ciRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			ciWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})

	ciItemRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleCITrustByID)
	ciItemWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleCITrustByID))
	mux.HandleFunc(constants.EndpointIdentityCITrustPrefix, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			ciItemRead(w, req)
			return
		}
		if req.Method == http.MethodPost || req.Method == http.MethodDelete {
			ciItemWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet, http.MethodPost)
	})

	tokExchange := r.guard(authz.ResourceAuth, authz.ActionExecute, r.wrapOptional(r.handler.HandleTokensExchange))
	mux.HandleFunc(constants.EndpointIdentityTokensExchange, allowIDMethod(tokExchange, http.MethodPost))

	mfaStepUp := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleMFAStepUp))
	mux.HandleFunc(constants.EndpointIdentityMFAStepUp, allowIDMethod(mfaStepUp, http.MethodPost))

	bgActivate := r.guard(authz.ResourceAuth, authz.ActionExecute, r.wrapUnsafe(r.handler.HandleBreakglassActivate))
	mux.HandleFunc(constants.EndpointIdentityBreakglassActivate, allowIDMethod(bgActivate, http.MethodPost))

	wifRead := r.guard(authz.ResourceInfrastructure, authz.ActionRead, r.handler.HandleWorkloadIdentities)
	wifWrite := r.guard(authz.ResourceInfrastructure, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleWorkloadIdentities))
	mux.HandleFunc(constants.EndpointIdentityWorkloadIdentities, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			wifRead(w, req)
			return
		}
		if req.Method == http.MethodPost {
			wifWrite(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})

	auditRead := r.guard(authz.ResourceAuditLogs, authz.ActionRead, r.handler.HandleAuditLogs)
	mux.HandleFunc(constants.EndpointIdentityAuditLogs, allowIDMethod(auditRead, http.MethodGet))
}

func (r *IdentityRouter) KernelRoutes() []kernel.Route {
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
