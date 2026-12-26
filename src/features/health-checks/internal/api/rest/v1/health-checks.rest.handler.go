// Package handlers provides HTTP REST handlers for health check probes.
//
// Architectural Blueprint:
// - Step 02 Handler: Exposes liveness, readiness, and system health endpoints.
// - Handler spans are opened by instrument.TracedHandler in the router.
// - 100% comment-free function bodies.
package restv1

import (
	"net/http"

	healthService "internal-developer-platform/src/features/health-checks/internal/service"
	"internal-developer-platform/src/infra/middleware"
)

type HealthCheckHandler struct {
	service *healthService.HealthCheckService
}

func NewHealthCheckHandler(s *healthService.HealthCheckService) *HealthCheckHandler {
	return &HealthCheckHandler{service: s}
}

func (h *HealthCheckHandler) HandleLiveness(w http.ResponseWriter, r *http.Request) {
	if h.service.CheckLiveness(r.Context()) {
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, map[string]string{"status": "alive"})
		return
	}
	middleware.WriteProblem(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "service is dead")
}

func (h *HealthCheckHandler) HandleReadiness(w http.ResponseWriter, r *http.Request) {
	if h.service.CheckReadiness(r.Context()) {
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, map[string]string{"status": "ready"})
		return
	}
	middleware.WriteProblem(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "service is unready")
}

func (h *HealthCheckHandler) HandleSystemHealth(w http.ResponseWriter, r *http.Request) {
	report := h.service.EvaluateSystemHealth(r.Context())
	if report.Status == "UNHEALTHY" {
		middleware.WriteProblem(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "system health degraded or unhealthy")
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, report)
}
