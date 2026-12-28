/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES WORKLOAD INGRESS ROUTER

1. Routing Flow Execution:
  - Registers declarative endpoints for Kubernetes Workload Provisioning API.
  - Binds root endpoint constants from shared system constants.
  - Attaches Role-Based Access Control (RBAC) permission evaluation when middleware is supplied.
  - Segregates collection endpoints (POST /api/v1/workloads) from entity lookups (GET /api/v1/workloads/{id}).

2. Invariants:
  - Zero inline comments inside function bodies.
  - All functions strictly maintain a length <= 20 lines.
  - All endpoint paths reference centralized package constants.
*/
package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type KubernetesWorkloadRouter struct {
	handler     *KubernetesWorkloadHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewKubernetesWorkloadRouter(h *KubernetesWorkloadHandler, m *middleware.RBACMiddleware) *KubernetesWorkloadRouter {
	return NewKubernetesWorkloadRouterWithIdempotency(h, m, nil)
}

func NewKubernetesWorkloadRouterWithIdempotency(h *KubernetesWorkloadHandler, m *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *KubernetesWorkloadRouter {
	return &KubernetesWorkloadRouter{
		handler:     h,
		rbacMiddle:  m,
		idempMiddle: idemp,
	}
}

func (r *KubernetesWorkloadRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *KubernetesWorkloadRouter) RegisterRoutes(mux *http.ServeMux) {
	workloadHandler := r.buildWorkloadHandler()
	singleWorkloadHandler := r.buildSingleWorkloadHandler()
	timelineHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.RecordTimelineEvent(w, req)
		case http.MethodGet:
			r.handler.ListTimelineEvents(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})

	if r.rbacMiddle != nil {
		r.registerSecuredRoutes(mux, workloadHandler, singleWorkloadHandler)
		mux.HandleFunc(constants.EndpointTimelinePrefix, r.guardByMethod(
			authz.ResourceInfrastructure,
			r.wrapIdem(constants.EndpointTimelinePrefix, timelineHandler),
		))
		return
	}
	r.registerUnsecuredRoutes(mux, workloadHandler, singleWorkloadHandler)
	mux.HandleFunc(constants.EndpointTimelinePrefix, r.wrapIdem(constants.EndpointTimelinePrefix, timelineHandler))
}

func (r *KubernetesWorkloadRouter) buildWorkloadHandler() http.HandlerFunc {
	return r.wrapIdem(constants.EndpointWorkloads, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.ProvisionWorkload(w, req)
		case http.MethodGet:
			r.handler.ListWorkloads(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
}

func (r *KubernetesWorkloadRouter) buildSingleWorkloadHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, constants.EndpointWorkloadsPrefix) && req.Method == http.MethodGet {
			r.handler.GetWorkload(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	}
}

func (r *KubernetesWorkloadRouter) registerSecuredRoutes(mux *http.ServeMux, wh, swh http.HandlerFunc) {
	mux.HandleFunc(constants.EndpointWorkloads, r.rbacMiddle.RequirePermission(
		authz.ResourceServiceCatalog,
		authz.ActionWrite,
		wh,
	))
	mux.HandleFunc(constants.EndpointWorkloadsPrefix, r.rbacMiddle.RequirePermission(
		authz.ResourceServiceCatalog,
		authz.ActionRead,
		swh,
	))
}

func (r *KubernetesWorkloadRouter) guardByMethod(resource authz.Resource, next http.HandlerFunc) http.HandlerFunc {
	read := r.rbacMiddle.RequirePermission(resource, authz.ActionRead, next)
	write := r.rbacMiddle.RequirePermission(resource, authz.ActionWrite, next)
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			read(w, req)
			return
		}
		write(w, req)
	}
}

func (r *KubernetesWorkloadRouter) registerUnsecuredRoutes(mux *http.ServeMux, wh, swh http.HandlerFunc) {
	mux.HandleFunc(constants.EndpointWorkloads, wh)
	mux.HandleFunc(constants.EndpointWorkloadsPrefix, swh)
}
