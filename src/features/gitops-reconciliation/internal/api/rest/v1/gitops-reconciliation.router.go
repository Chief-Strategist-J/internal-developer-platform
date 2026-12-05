package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type GitOpsReconciliationRouter struct {
	handler     *GitOpsReconciliationHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewGitOpsReconciliationRouter(h *GitOpsReconciliationHandler, m *middleware.RBACMiddleware) *GitOpsReconciliationRouter {
	return NewGitOpsReconciliationRouterWithIdempotency(h, m, nil)
}

func NewGitOpsReconciliationRouterWithIdempotency(h *GitOpsReconciliationHandler, m *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *GitOpsReconciliationRouter {
	return &GitOpsReconciliationRouter{
		handler:     h,
		rbacMiddle:  m,
		idempMiddle: idemp,
	}
}

func (r *GitOpsReconciliationRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *GitOpsReconciliationRouter) RegisterRoutes(mux *http.ServeMux) {
	reconcileHandler := r.wrapIdem(constants.EndpointReconciliations, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.TriggerSync(w, req)
		case http.MethodGet:
			r.handler.ListReconciliations(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})

	singleReconcileHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, "/diff") && req.Method == http.MethodGet {
			r.handler.GetDriftDiff(w, req)
			return
		}
		if strings.HasPrefix(req.URL.Path, constants.EndpointReconciliationsPrefix) && req.Method == http.MethodGet {
			r.handler.GetReconciliation(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})

	webhookHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.HandleWebhook(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	})

	secretConfigHandler := r.wrapIdem(constants.EndpointGitOpsSecretsConfig, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPut, http.MethodPost:
			r.handler.ConfigureSecretMechanism(w, req)
		case http.MethodGet:
			r.handler.GetSecretMechanismConfig(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost, http.MethodPut)
		}
	})
	secretValidateHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.ValidateSecretManifest(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	})
	fleetRolloutHandler := r.wrapIdem(constants.EndpointGitOpsFleetRollout, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.handler.ExecuteFleetRollout(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
	})

	if r.rbacMiddle != nil {
		mux.HandleFunc(constants.EndpointGitOpsSecretsConfig, r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, authz.ActionWrite, secretConfigHandler))
		mux.HandleFunc(constants.EndpointGitOpsSecretsValidate, r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, authz.ActionRead, secretValidateHandler))
		mux.HandleFunc(constants.EndpointGitOpsFleetRollout, r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, authz.ActionWrite, fleetRolloutHandler))
		mux.HandleFunc(constants.EndpointReconciliations, r.rbacMiddle.RequirePermission(
			authz.ResourceServiceCatalog,
			authz.ActionWrite,
			reconcileHandler,
		))
		mux.HandleFunc(constants.EndpointReconciliationsPrefix, r.rbacMiddle.RequirePermission(
			authz.ResourceServiceCatalog,
			authz.ActionRead,
			singleReconcileHandler,
		))
	} else {
		mux.HandleFunc(constants.EndpointGitOpsSecretsConfig, secretConfigHandler)
		mux.HandleFunc(constants.EndpointGitOpsSecretsValidate, secretValidateHandler)
		mux.HandleFunc(constants.EndpointGitOpsFleetRollout, fleetRolloutHandler)
		mux.HandleFunc(constants.EndpointReconciliations, reconcileHandler)
		mux.HandleFunc(constants.EndpointReconciliationsPrefix, singleReconcileHandler)
	}

	mux.HandleFunc(constants.EndpointGitOpsWebhook, webhookHandler)
}
