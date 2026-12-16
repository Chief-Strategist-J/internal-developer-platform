/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK REST ROUTER (V.3 role 01)

1. Purpose:
   - Registers Automated Rollback REST routes on ServeMux with RBAC and Idempotency enforcement.
2. Invariants:
   - Enforces closed method sets and returns 405 ProblemDetails for unsupported methods.
   - Zero inline comments below this header.
*/

package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type AutomatedRollbackRouter struct {
	handler     *AutomatedRollbackHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewAutomatedRollbackRouter(h *AutomatedRollbackHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware) *AutomatedRollbackRouter {
	return &AutomatedRollbackRouter{handler: h, rbacMiddle: rbacM, idempMiddle: idempM}
}

func (r *AutomatedRollbackRouter) wrapIdem(pattern string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(pattern, next)
}

func (r *AutomatedRollbackRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *AutomatedRollbackRouter) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAutomatedRollbackPreflight, r.guard(authz.ActionRead, r.wrapIdem(constants.EndpointAutomatedRollbackPreflight, r.allowPost(r.handler.HandlePreflight))))
	mux.HandleFunc(constants.EndpointAutomatedRollbackSignals, r.guard(authz.ActionRead, r.wrapIdem(constants.EndpointAutomatedRollbackSignals, r.allowPost(r.handler.HandleSignals))))
	mux.HandleFunc(constants.EndpointAutomatedRollbackRollbacks, r.rollbacksCollectionHandler())
	mux.HandleFunc(constants.EndpointAutomatedRollbackReasons, r.reasonsHandler())
	mux.HandleFunc(constants.EndpointAutomatedRollbackTargets, r.guard(authz.ActionRead, r.getOnly(r.handler.HandlePreviewRollbackTarget)))
	mux.HandleFunc(constants.EndpointAutomatedRollbackPrefix, r.rollbackSubresourceHandler())
	mux.HandleFunc(constants.EndpointAutomatedRollbackFreezesPrefix, r.guard(authz.ActionWrite, r.wrapIdem(constants.EndpointAutomatedRollbackFreezesPrefix, r.breakerResetHandler())))
	mux.HandleFunc(constants.EndpointAutomatedRollbackSettings, r.settingsHandler())
}

func (r *AutomatedRollbackRouter) allowPost(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			next(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	}
}

func (r *AutomatedRollbackRouter) reasonsHandler() http.HandlerFunc {
	postH := r.guard(authz.ActionWrite, r.wrapIdem(constants.EndpointAutomatedRollbackReasons, r.handler.HandleCreateReason))
	getH := r.guard(authz.ActionRead, r.handler.HandleListReasons)
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			postH(w, req)
		case http.MethodGet:
			getH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *AutomatedRollbackRouter) getOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			next(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	}
}

func (r *AutomatedRollbackRouter) rollbacksCollectionHandler() http.HandlerFunc {
	postH := r.guard(authz.ActionWrite, r.wrapIdem(constants.EndpointAutomatedRollbackRollbacks, r.handler.HandleTriggerRollback))
	getH := r.guard(authz.ActionRead, r.handler.HandleListRollbacks)
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			postH(w, req)
		case http.MethodGet:
			getH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *AutomatedRollbackRouter) rollbackSubresourceHandler() http.HandlerFunc {
	reconcileH := r.guard(authz.ActionWrite, r.wrapIdem(constants.EndpointAutomatedRollbackPrefix, r.handler.HandleReconcileGit))
	falsePosH := r.guard(authz.ActionUpdate, r.wrapIdem(constants.EndpointAutomatedRollbackPrefix, r.handler.HandleMarkFalsePositive))
	getH := r.guard(authz.ActionRead, r.handler.HandleGetRollback)
	return func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, ":mark-false-positive") {
			if req.Method == http.MethodPost {
				falsePosH(w, req)
				return
			}
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		if strings.HasSuffix(req.URL.Path, ":reconcile-git") {
			if req.Method == http.MethodPost {
				reconcileH(w, req)
				return
			}
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		if req.Method == http.MethodGet {
			getH(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	}
}

func (r *AutomatedRollbackRouter) breakerResetHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, "/breaker:reset") {
			if req.Method == http.MethodPost {
				r.handler.HandleResetBreaker(w, req)
				return
			}
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
			return
		}
		middleware.WriteProblem(w, req, http.StatusNotFound, constants.ErrCodeNotFound, "unknown freeze subresource")
	}
}

func (r *AutomatedRollbackRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointAutomatedRollbackPreflight, Handler: http.HandlerFunc(r.handler.HandlePreflight)},
		{Method: http.MethodPost, Pattern: constants.EndpointAutomatedRollbackSignals, Handler: http.HandlerFunc(r.handler.HandleSignals)},
		{Method: http.MethodGet, Pattern: constants.EndpointAutomatedRollbackRollbacks, Handler: http.HandlerFunc(r.handler.HandleListRollbacks)},
		{Method: http.MethodPost, Pattern: constants.EndpointAutomatedRollbackRollbacks, Handler: http.HandlerFunc(r.handler.HandleTriggerRollback)},
		{Method: http.MethodGet, Pattern: constants.EndpointAutomatedRollbackTargets, Handler: http.HandlerFunc(r.handler.HandlePreviewRollbackTarget)},
		{Method: http.MethodGet, Pattern: constants.EndpointAutomatedRollbackReasons, Handler: http.HandlerFunc(r.handler.HandleListReasons)},
		{Method: http.MethodPost, Pattern: constants.EndpointAutomatedRollbackReasons, Handler: http.HandlerFunc(r.handler.HandleCreateReason)},
		{Method: http.MethodGet, Pattern: constants.EndpointAutomatedRollbackPrefix, Handler: http.HandlerFunc(r.handler.HandleGetRollback)},
		{Method: http.MethodPost, Pattern: constants.EndpointAutomatedRollbackPrefix, Handler: http.HandlerFunc(r.handler.HandleReconcileGit)},
		{Method: http.MethodPost, Pattern: constants.EndpointAutomatedRollbackFreezesPrefix, Handler: http.HandlerFunc(r.handler.HandleResetBreaker)},
		{Method: http.MethodGet, Pattern: constants.EndpointAutomatedRollbackSettings, Handler: http.HandlerFunc(r.handler.HandleGetSettings)},
		{Method: http.MethodPut, Pattern: constants.EndpointAutomatedRollbackSettings, Handler: http.HandlerFunc(r.handler.HandleUpdateSettings)},
		{Method: http.MethodPatch, Pattern: constants.EndpointAutomatedRollbackSettings, Handler: http.HandlerFunc(r.handler.HandleUpdateSettings)},
	}
}

func (r *AutomatedRollbackRouter) settingsHandler() http.HandlerFunc {
	getH := r.guard(authz.ActionRead, r.handler.HandleGetSettings)
	putH := r.guard(authz.ActionUpdate, r.wrapIdem(constants.EndpointAutomatedRollbackSettings, r.handler.HandleUpdateSettings))
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getH(w, req)
		case http.MethodPut, http.MethodPatch:
			putH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPut, http.MethodPatch)
		}
	}
}
