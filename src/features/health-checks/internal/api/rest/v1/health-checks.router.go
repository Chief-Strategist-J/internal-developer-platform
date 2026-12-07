package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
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

func (r *HealthCheckRouter) RegisterAdminRoutes(mux *http.ServeMux) {
	registerHealthGET(mux, constants.EndpointHealthz, r.handler.HandleLiveness)
	registerHealthGET(mux, constants.EndpointLivez, r.handler.HandleLiveness)
	registerHealthGET(mux, constants.EndpointReadyz, r.handler.HandleReadiness)
	registerHealthGET(mux, constants.EndpointHealthLive, r.handler.HandleLiveness)
	registerHealthGET(mux, constants.EndpointHealthReady, r.handler.HandleReadiness)
}

func (r *HealthCheckRouter) RegisterPublicRoutes(mux *http.ServeMux) {
	registerHealthGET(mux, constants.EndpointHealthz, r.handler.HandleLiveness)
	registerHealthGET(mux, constants.EndpointReadyz, r.handler.HandleReadiness)
	registerHealthGET(mux, constants.EndpointHealthSystem, r.handler.HandleSystemHealth)
}
