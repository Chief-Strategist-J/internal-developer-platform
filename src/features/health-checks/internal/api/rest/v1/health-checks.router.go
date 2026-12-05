package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
)

type HealthCheckRouter struct {
	handler *HealthCheckHandler
}

func NewHealthCheckRouter(h *HealthCheckHandler) *HealthCheckRouter {
	return &HealthCheckRouter{handler: h}
}

func (r *HealthCheckRouter) RegisterAdminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleLiveness(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
	mux.HandleFunc("/livez", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleLiveness(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleReadiness(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
	mux.HandleFunc("/health/live", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleLiveness(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
	mux.HandleFunc("/health/ready", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleReadiness(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
}

func (r *HealthCheckRouter) RegisterPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleLiveness(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleReadiness(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
	mux.HandleFunc("/api/v1/health", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.HandleSystemHealth(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	})
}
