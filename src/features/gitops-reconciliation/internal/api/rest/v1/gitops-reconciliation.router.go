package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type GitOpsReconciliationRouter struct {
	handler     *GitOpsReconciliationHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
	apiCfg      config.APIConfig
}

func NewGitOpsReconciliationRouter(h *GitOpsReconciliationHandler, m *middleware.RBACMiddleware) *GitOpsReconciliationRouter {
	return NewGitOpsReconciliationRouterWithIdempotency(h, m, nil)
}

func NewGitOpsReconciliationRouterWithIdempotency(h *GitOpsReconciliationHandler, m *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *GitOpsReconciliationRouter {
	return NewGitOpsReconciliationRouterWithConfig(h, m, idemp, middleware.CurrentAPIConfig())
}

func NewGitOpsReconciliationRouterWithConfig(
	h *GitOpsReconciliationHandler,
	m *middleware.RBACMiddleware,
	idemp *middleware.IdempotencyMiddleware,
	apiCfg config.APIConfig,
) *GitOpsReconciliationRouter {
	return &GitOpsReconciliationRouter{
		handler:     h,
		rbacMiddle:  m,
		idempMiddle: idemp,
		apiCfg:      apiCfg,
	}
}

func (r *GitOpsReconciliationRouter) effectiveAPIConfig() config.APIConfig {
	if r.apiCfg.Limits.MaxBodyBytes <= 0 {
		return middleware.CurrentAPIConfig()
	}
	return r.apiCfg
}

func (r *GitOpsReconciliationRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *GitOpsReconciliationRouter) RegisterRoutes(mux *http.ServeMux) {
	singleHandler := r.singleReconcileHTTPHandler()
	secretConfigHandler := r.secretConfigHTTPHandler()
	secretValidateHandler := requireHTTPMethod(http.MethodPost, r.handler.ValidateSecretManifest)
	fleetHandler := r.wrapIdem(constants.EndpointGitOpsFleetRollout, requireHTTPMethod(http.MethodPost, r.handler.ExecuteFleetRollout))
	webhookHandler := middleware.WebhookChain(r.effectiveAPIConfig(), nil, requireHTTPMethod(http.MethodPost, r.handler.HandleWebhook))

	r.bindRoute(mux, constants.EndpointGitOpsSecretsConfig, authz.ActionWrite, secretConfigHandler)
	if r.handler.webhookSecrets != nil {
		mux.HandleFunc("GET "+constants.EndpointGitOpsWebhookSecret, r.guarded(authz.ActionRead, r.handler.HandleWebhookSecret))
		mux.HandleFunc("PUT "+constants.EndpointGitOpsWebhookSecret, r.guarded(authz.ActionWrite, r.handler.HandleWebhookSecret))
		mux.HandleFunc("DELETE "+constants.EndpointGitOpsWebhookSecret, r.guarded(authz.ActionWrite, r.handler.HandleWebhookSecret))
	}
	r.bindRoute(mux, constants.EndpointGitOpsSecretsValidate, authz.ActionRead, secretValidateHandler)
	r.bindRoute(mux, constants.EndpointGitOpsFleetRollout, authz.ActionWrite, fleetHandler)
	mux.HandleFunc(constants.EndpointReconciliations, r.reconcileHTTPHandler())
	r.bindRoute(mux, constants.EndpointReconciliationsPrefix, authz.ActionRead, singleHandler)
	mux.Handle(constants.EndpointGitOpsWebhook, webhookHandler)
}

func (r *GitOpsReconciliationRouter) guarded(action authz.Action, h http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle != nil {
		return r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, action, h)
	}
	return h
}

func (r *GitOpsReconciliationRouter) bindRoute(mux *http.ServeMux, pattern string, action authz.Action, h http.HandlerFunc) {
	mux.HandleFunc(pattern, r.guarded(action, h))
}

func (r *GitOpsReconciliationRouter) reconcileHTTPHandler() http.HandlerFunc {
	read := r.guarded(authz.ActionRead, r.handler.ListReconciliations)
	write := r.guarded(authz.ActionWrite, r.wrapIdem(constants.EndpointReconciliations, r.handler.TriggerSync))
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			write(w, req)
		case http.MethodGet:
			read(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *GitOpsReconciliationRouter) singleReconcileHTTPHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, "/diff") && req.Method == http.MethodGet {
			r.handler.GetDriftDiff(w, req)
			return
		}
		if strings.HasPrefix(req.URL.Path, constants.EndpointReconciliationsPrefix) && req.Method == http.MethodGet {
			r.handler.GetReconciliation(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	}
}

func (r *GitOpsReconciliationRouter) secretConfigHTTPHandler() http.HandlerFunc {
	return r.wrapIdem(constants.EndpointGitOpsSecretsConfig, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPut, http.MethodPost:
			r.handler.ConfigureSecretMechanism(w, req)
		case http.MethodGet:
			r.handler.GetSecretMechanismConfig(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost, http.MethodPut)
		}
	})
}

func requireHTTPMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == method {
			next(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, method)
	}
}
