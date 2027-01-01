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

func (r *IdentityRouter) signedIn(next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequireAuthenticated(requireOwnIdentity(next))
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
	r.registerMemberRoutes(mux)
	r.registerOrgRoutes(mux)
	r.registerOffboardingRoutes(mux)
}

func (r *IdentityRouter) registerMemberRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointIdentityMembers, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleMembers), http.MethodGet))
	mux.HandleFunc(constants.EndpointIdentityDirectory, allowIDMethod(r.signedIn(r.handler.HandleDirectory), http.MethodGet))
	mux.HandleFunc(constants.EndpointIdentityMemberSummary, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleMemberSummary), http.MethodGet))
	mux.HandleFunc(constants.EndpointIdentityMemberSettings, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleMemberSettings)), http.MethodPut))
	photo := r.signedIn(r.handler.HandleMemberPhoto)
	role := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleMemberRole))
	mux.HandleFunc(constants.EndpointIdentityMembersPrefix, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			photo(w, req)
		case http.MethodPut:
			role(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPut)
		}
	})
	read := r.signedIn(r.handler.HandleOwnPhoto)
	write := r.signedIn(r.wrapUnsafe(r.handler.HandleOwnPhoto))
	mux.HandleFunc(constants.EndpointIdentityOwnPhoto, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			read(w, req)
		case http.MethodPut, http.MethodDelete:
			write(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet, http.MethodPut)
		}
	})
}

func (r *IdentityRouter) registerOrgRoutes(mux *http.ServeMux) {
	connRead := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.HandleAdminConnection)
	connWrite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleAdminConnection))
	mux.HandleFunc(constants.EndpointIdentityIDPAdmin, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			connRead(w, req)
		case http.MethodPut:
			connWrite(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPut)
		}
	})
	r.registerGetPostRoute(mux, constants.EndpointIdentityInvites, authz.ResourceAuth, r.handler.HandleInvites)
	invite := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleInviteByID))
	mux.HandleFunc(constants.EndpointIdentityInvitesPrefix, allowIDMethod(invite, http.MethodDelete, http.MethodPost, http.MethodPut))
	mux.HandleFunc(constants.EndpointIdentityOrg, allowIDMethod(r.signedIn(r.handler.HandleOrg), http.MethodGet))
	mux.HandleFunc(constants.EndpointIdentityOrgPrefix, allowIDMethod(r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapUnsafe(r.handler.HandleOrgProfile)), http.MethodPut))
}

func (r *IdentityRouter) registerOffboardingRoutes(mux *http.ServeMux) {
	r.registerGetPostRoute(mux, constants.EndpointIdentityOffboardingPrefix, authz.ResourceAuth, r.handler.HandleOffboarding)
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
	mux.HandleFunc(constants.EndpointIdentityOIDCCallback, allowIDMethod(r.wrapOptional(r.handler.HandleOIDCCallback), http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentityOIDCBackchannelLogout, allowIDMethod(r.handler.HandleOIDCBackchannelLogout, http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentitySSFEvents, allowIDMethod(r.handler.HandleSSFEvents, http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentitySessionsRefresh, allowIDMethod(r.handler.HandleSessionsRefresh, http.MethodPost))
	mux.HandleFunc(constants.EndpointIdentitySessionsLogout, allowIDMethod(r.signedIn(r.wrapUnsafe(r.handler.HandleSessionsLogout)), http.MethodPost))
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
