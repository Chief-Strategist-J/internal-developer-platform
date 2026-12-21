/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES REST HANDLER (V.3 role 02)

1. Purpose:
   - Exposes HTTP REST endpoints for progressive delivery (/api/v1/rollout-plans, /api/v1/rollouts).
   - Enforces trace propagation, tenant context resolution, and canonical JSON response envelopes.
2. Invariants:
   - Zero inline comments below header.
*/

package restv1

import (
	"context"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

type DeploymentStrategiesHandler struct {
	svc *service.DeploymentStrategiesService
}

func NewDeploymentStrategiesHandler(svc *service.DeploymentStrategiesService) *DeploymentStrategiesHandler {
	return &DeploymentStrategiesHandler{svc: svc}
}

func (h *DeploymentStrategiesHandler) HandleCreatePlan(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "deployment_strategies.api.create_plan", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var plan contracts.RolloutPlan
		if status, code, err := middleware.DecodeStrictJSON(r, &plan); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		if plan.TenantID == "" {
			plan.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, plan.TenantID); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return err
		}
		if plan.CorrelationID == "" {
			plan.CorrelationID = meta.CorrelationID
		}
		if err := h.svc.CreatePlan(ctx, &plan); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusUnprocessableEntity)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, plan)
		return nil
	})
}

func (h *DeploymentStrategiesHandler) HandleStartRollout(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "deployment_strategies.api.start_rollout", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var input contracts.StartRolloutInput
		if status, code, err := middleware.DecodeStrictJSON(r, &input); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		if input.TenantID == "" {
			input.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, input.TenantID); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return err
		}
		if input.CorrelationID == "" {
			input.CorrelationID = meta.CorrelationID
		}
		exec, err := h.svc.StartRollout(ctx, input)
		if err != nil {
			writeRolloutError(w, r, err, http.StatusConflict)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, exec)
		return nil
	})
}

func (h *DeploymentStrategiesHandler) HandleGetRollout(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "deployment_strategies.api.get_rollout", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) < 3 {
			middleware.WriteProblem(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "missing executionId")
			return nil
		}
		exec, err := h.svc.GetExecution(ctx, meta.TenantID, parts[len(parts)-1])
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusNotFound)
			return err
		}
		if err := middleware.VerifyPrincipalMatch(r, exec.TenantID); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, exec)
		return nil
	})
}

func (h *DeploymentStrategiesHandler) HandleListRollouts(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "deployment_strategies.api.list_rollouts", func(ctx context.Context) error {
		if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return err
		}
		tenantID := middleware.GetSubjectFromContext(r.Context()).TenantID
		pageReq, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID))
		if pErr != nil {
			writeRolloutError(w, r, pErr, http.StatusBadRequest)
			return pErr
		}
		execs, err := h.svc.ListExecutionsPage(ctx, tenantID, pageReq.LastID, pageReq.Limit+1)
		if err != nil {
			writeRolloutError(w, r, err, http.StatusInternalServerError)
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(r.WithContext(ctx), pageReq, execs, func(e contracts.RolloutExecution) string { return e.ID })
		middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
		return nil
	})
}

func (h *DeploymentStrategiesHandler) HandleListPlans(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "deployment_strategies.api.list_plans", func(ctx context.Context) error {
		if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return err
		}
		tenantID := middleware.GetSubjectFromContext(r.Context()).TenantID
		pageReq, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID))
		if pErr != nil {
			writeRolloutError(w, r, pErr, http.StatusBadRequest)
			return pErr
		}
		plans, err := h.svc.ListPlansPage(ctx, tenantID, pageReq.LastID, pageReq.Limit+1)
		if err != nil {
			writeRolloutError(w, r, err, http.StatusInternalServerError)
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(r.WithContext(ctx), pageReq, plans, func(p contracts.RolloutPlan) string { return p.ID })
		middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
		return nil
	})
}

func writeRolloutError(w http.ResponseWriter, r *http.Request, err error, fallbackStatus int) {
	status := fallbackStatus
	if appErr, ok := err.(*errors.ApplicationError); ok && appErr.StatusCode >= 400 {
		status = appErr.StatusCode
	}
	middleware.WriteDomainError(w, r, err, status)
}

func (h *DeploymentStrategiesHandler) HandleListCatalog(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "deployment_strategies.api.list_catalog", func(ctx context.Context) error {
		entries, err := h.svc.ListCatalog(ctx)
		if err != nil {
			writeRolloutError(w, r, err, http.StatusInternalServerError)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, entries)
		return nil
	})
}
