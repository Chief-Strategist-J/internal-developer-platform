/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR REST HANDLER (V.3 role 02, OB v4.0)

 1. Role:
    - Exposes HTTP endpoints for triggering single-command deployment runs and reading status.
 2. Invariants:
    - Sets X-Trace-Id and X-Span-Id on every response; zero inline comments below header.
*/
package restv1

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type DeploymentOrchestratorHandler struct {
	svc *service.DeploymentOrchestratorService
}

func NewDeploymentOrchestratorHandler(svc *service.DeploymentOrchestratorService) *DeploymentOrchestratorHandler {
	return &DeploymentOrchestratorHandler{svc: svc}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func setTraceHeaders(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Trace-Id", instrument.TraceID(r.Context()))
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
}

func writeDomainError(w http.ResponseWriter, r *http.Request, err error, run *contracts.DeploymentRun) {
	status := http.StatusBadRequest
	switch {
	case errors.IsNotFoundError(err):
		status = http.StatusNotFound
	case errors.IsConflictError(err):
		status = http.StatusConflict
	case errors.IsUnauthorizedError(err):
		status = http.StatusUnauthorized
	case errors.IsForbiddenError(err):
		status = http.StatusForbidden
	case strings.Contains(err.Error(), "unavailable"):
		status = http.StatusServiceUnavailable
	}
	setTraceHeaders(w, r)
	body := map[string]any{"success": false, "statusCode": status, "error": err.Error()}
	if run != nil {
		body["data"] = run
	}
	writeJSON(w, status, body)
}

func (h *DeploymentOrchestratorHandler) HandleCreateDeployment(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.create.handler", func(ctx context.Context) error {
		var req contracts.DeployRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeDomainError(w, r, errors.NewValidationError("invalid JSON payload"), nil)
			return nil
		}
		instrument.SetAttrs(ctx,
			attribute.String("tenant.id", req.TenantID),
			attribute.String("service.name", req.ServiceName),
		)
		run, err := h.svc.StartDeployment(ctx, req)
		if err != nil {
			writeDomainError(w, r, err, &run)
			return nil
		}
		setTraceHeaders(w, r)
		writeJSON(w, http.StatusCreated, map[string]any{
			"success":    true,
			"statusCode": http.StatusCreated,
			"data":       run,
		})
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) HandleListDeployments(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.list.handler", func(ctx context.Context) error {
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
		runs, err := h.svc.ListRuns(ctx, tenantID)
		if err != nil {
			writeDomainError(w, r, err, nil)
			return nil
		}
		setTraceHeaders(w, r)
		writeJSON(w, http.StatusOK, map[string]any{
			"success":    true,
			"statusCode": http.StatusOK,
			"data":       runs,
		})
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) HandleGetDeploymentByID(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.get.handler", func(ctx context.Context) error {
		runID := strings.TrimPrefix(r.URL.Path, constants.EndpointDeploymentsPrefix)
		if runID == "" || strings.Contains(runID, "/") {
			writeDomainError(w, r, errors.NewValidationError("invalid deployment run id"), nil)
			return nil
		}
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
		run, err := h.svc.GetRun(ctx, tenantID, runID)
		if err != nil {
			writeDomainError(w, r, err, nil)
			return nil
		}
		setTraceHeaders(w, r)
		writeJSON(w, http.StatusOK, map[string]any{
			"success":    true,
			"statusCode": http.StatusOK,
			"data":       run,
		})
		return nil
	})
}
