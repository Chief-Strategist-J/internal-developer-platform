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
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type DeploymentStrategiesHandler struct {
	svc *service.DeploymentStrategiesService
}

func NewDeploymentStrategiesHandler(svc *service.DeploymentStrategiesService) *DeploymentStrategiesHandler {
	return &DeploymentStrategiesHandler{svc: svc}
}

func (h *DeploymentStrategiesHandler) HandleCreatePlan(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), contracts.FeatureName+".create_plan.handler", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var plan contracts.RolloutPlan
		if status, code, err := middleware.DecodeStrictJSON(r, &plan); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		if plan.TenantID == "" {
			plan.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, plan.TenantID); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return instrument.FromExternal(err)
		}
		if plan.CorrelationID == "" {
			plan.CorrelationID = meta.CorrelationID
		}
		instrument.Snapshot(ctx, "handler.create_plan",
			instrument.SnapshotField{Key: "tenant.id", Value: plan.TenantID, Class: instrument.DataClassInternal},
			instrument.SnapshotField{Key: "plan.strategy_type", Value: plan.StrategyType, Class: instrument.DataClassInternal},
		)
		if err := h.svc.CreatePlan(ctx, &plan); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusUnprocessableEntity)
			return instrument.FromExternal(err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, plan)
		return nil
	})
}

func (h *DeploymentStrategiesHandler) HandleStartRollout(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), contracts.FeatureName+".start_rollout.handler", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var input contracts.StartRolloutInput
		if status, code, err := middleware.DecodeStrictJSON(r, &input); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		if input.TenantID == "" {
			input.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, input.TenantID); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return instrument.FromExternal(err)
		}
		if input.CorrelationID == "" {
			input.CorrelationID = meta.CorrelationID
		}
		instrument.Snapshot(ctx, "handler.start_rollout",
			instrument.SnapshotField{Key: "tenant.id", Value: input.TenantID, Class: instrument.DataClassInternal},
			instrument.SnapshotField{Key: "plan.id", Value: input.PlanID, Class: instrument.DataClassInternal},
			instrument.SnapshotField{Key: "workload.id", Value: input.WorkloadID, Class: instrument.DataClassInternal},
		)
		exec, err := h.svc.StartRollout(ctx, input)
		if err != nil {
			writeRolloutError(w, r, err, http.StatusConflict)
			return instrument.FromExternal(err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, exec)
		return nil
	})
}

func (h *DeploymentStrategiesHandler) HandleGetRollout(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), contracts.FeatureName+".get_rollout.handler", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) < 3 {
			middleware.WriteProblem(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "missing executionId")
			return instrument.NewError("validation", "missing executionId")
		}
		exec, err := h.svc.GetExecution(ctx, meta.TenantID, parts[len(parts)-1])
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusNotFound)
			return instrument.FromExternal(err)
		}
		if err := middleware.VerifyPrincipalMatch(r, exec.TenantID); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return instrument.FromExternal(err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, exec)
		return nil
	})
}

func (h *DeploymentStrategiesHandler) HandleListRollouts(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), contracts.FeatureName+".list_rollouts.handler", func(ctx context.Context) error {
		if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return instrument.FromExternal(err)
		}
		tenantID := middleware.GetSubjectFromContext(r.Context()).TenantID
		pageReq, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID))
		if pErr != nil {
			writeRolloutError(w, r, pErr, http.StatusBadRequest)
			return instrument.FromExternal(pErr)
		}
		execs, err := h.svc.ListExecutionsPage(ctx, tenantID, pageReq.LastID, pageReq.Limit+1)
		if err != nil {
			writeRolloutError(w, r, err, http.StatusInternalServerError)
			return instrument.FromExternal(err)
		}
		paged, pagedReq := middleware.FinalizeCursorPage(r.WithContext(ctx), pageReq, execs, func(e contracts.RolloutExecution) string { return e.ID })
		middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
		return nil
	})
}

func (h *DeploymentStrategiesHandler) HandleListPlans(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), contracts.FeatureName+".list_plans.handler", func(ctx context.Context) error {
		if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return instrument.FromExternal(err)
		}
		tenantID := middleware.GetSubjectFromContext(r.Context()).TenantID
		pageReq, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID))
		if pErr != nil {
			writeRolloutError(w, r, pErr, http.StatusBadRequest)
			return instrument.FromExternal(pErr)
		}
		plans, err := h.svc.ListPlansPage(ctx, tenantID, pageReq.LastID, pageReq.Limit+1)
		if err != nil {
			writeRolloutError(w, r, err, http.StatusInternalServerError)
			return instrument.FromExternal(err)
		}
		paged, pagedReq := middleware.FinalizeCursorPage(r.WithContext(ctx), pageReq, plans, func(p contracts.RolloutPlan) string { return p.ID })
		middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
		return nil
	})
}

func writeRolloutError(w http.ResponseWriter, r *http.Request, err error, fallbackStatus int) {
	status := fallbackStatus
	if appErr, ok := errors.AsApplicationError(err); ok && appErr.StatusCode >= 400 {
		status = appErr.StatusCode
	}
	middleware.WriteDomainError(w, r, err, status)
}

func (h *DeploymentStrategiesHandler) HandleListCatalog(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), contracts.FeatureName+".list_catalog.handler", func(ctx context.Context) error {
		entries, err := h.svc.ListCatalog(ctx)
		if err != nil {
			writeRolloutError(w, r, err, http.StatusInternalServerError)
			return instrument.FromExternal(err)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, entries)
		return nil
	})
}
