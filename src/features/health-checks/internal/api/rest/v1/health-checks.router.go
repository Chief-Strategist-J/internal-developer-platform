package restv1

import (
	"net/http"

	healthContracts "internal-developer-platform/src/features/health-checks/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
)

type HealthCheckRouter struct {
	handler *HealthCheckHandler
}

func NewHealthCheckRouter(h *HealthCheckHandler) *HealthCheckRouter {
	return &HealthCheckRouter{handler: h}
}

func registerHealthGET(mux *http.ServeMux, pattern string, fn http.HandlerFunc) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			fn(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
}

func (r *HealthCheckRouter) liveness() http.HandlerFunc {
	return instrument.TracedHandler(healthContracts.SpanLivenessHandler, r.handler.HandleLiveness)
}

func (r *HealthCheckRouter) readiness() http.HandlerFunc {
	return instrument.TracedHandler(healthContracts.SpanReadinessHandler, r.handler.HandleReadiness)
}

func (r *HealthCheckRouter) RegisterAdminRoutes(mux *http.ServeMux) {
	registerHealthGET(mux, constants.EndpointHealthz, r.liveness())
	registerHealthGET(mux, constants.EndpointLivez, r.liveness())
	registerHealthGET(mux, constants.EndpointReadyz, r.readiness())
	registerHealthGET(mux, constants.EndpointHealthLive, r.liveness())
	registerHealthGET(mux, constants.EndpointHealthReady, r.readiness())
	registerHealthGET(mux, constants.EndpointHealthStartup, r.liveness())
}

func (r *HealthCheckRouter) RegisterPublicRoutes(mux *http.ServeMux) {
	registerHealthGET(mux, constants.EndpointHealthz, r.liveness())
	registerHealthGET(mux, constants.EndpointReadyz, r.readiness())
	registerHealthGET(mux, constants.EndpointHealthSystem, instrument.TracedHandler(healthContracts.SpanSystemHealthHandler, r.handler.HandleSystemHealth))
}
