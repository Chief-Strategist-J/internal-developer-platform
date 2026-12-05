// Package handlers provides HTTP REST handlers for health check probes.
//
// Architectural Blueprint:
// - Step 02 Handler: Exposes liveness, readiness, and system health endpoints.
// - Spawns Tier-2 handler child spans via observability.WithSpan.
// - 100% comment-free function bodies.
package restv1

import (
	"context"
	"net/http"

	healthService "internal-developer-platform/src/features/health-checks/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
)

type HealthCheckHandler struct {
	service *healthService.HealthCheckService
}

func NewHealthCheckHandler(s *healthService.HealthCheckService) *HealthCheckHandler {
	return &HealthCheckHandler{service: s}
}

func (h *HealthCheckHandler) HandleLiveness(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "health.handler.liveness", func(ctx context.Context) error {
		if h.service.CheckLiveness(ctx) {
			middleware.WriteSuccessEnvelope(w, r, http.StatusOK, map[string]string{"status": "alive"})
			return nil
		}
		middleware.WriteProblem(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "service is dead")
		return nil
	})
}

func (h *HealthCheckHandler) HandleReadiness(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "health.handler.readiness", func(ctx context.Context) error {
		if h.service.CheckReadiness(ctx) {
			middleware.WriteSuccessEnvelope(w, r, http.StatusOK, map[string]string{"status": "ready"})
			return nil
		}
		middleware.WriteProblem(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "service is unready")
		return nil
	})
}

func (h *HealthCheckHandler) HandleSystemHealth(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "health.handler.system_health", func(ctx context.Context) error {
		report := h.service.EvaluateSystemHealth(ctx)
		if report.Status == "UNHEALTHY" {
			middleware.WriteProblem(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "system health degraded or unhealthy")
			return nil
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, report)
		return nil
	})
}
