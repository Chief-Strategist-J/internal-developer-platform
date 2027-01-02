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
	"internal-developer-platform/src/shared/snapshot"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	"internal-developer-platform/src/infra/middleware"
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

func setSpanHeader(w http.ResponseWriter, ctx context.Context) {
	w.Header().Set("X-Span-Id", instrument.SpanID(ctx))
}

func recordRejection(ctx context.Context, err error) {
	_ = instrument.Span(ctx, "deployment-orchestrator.request.reject", func(context.Context) error {
		return instrument.Originate("request_rejected", err)
	})
}

func writeDecodeProblem(w http.ResponseWriter, r *http.Request, status int, code string, err error) {
	recordRejection(r.Context(), err)
	middleware.WriteProblem(w, r, status, code, err.Error())
}

func writeDomainError(w http.ResponseWriter, r *http.Request, err error) {
	recordRejection(r.Context(), err)
	setSpanHeader(w, r.Context())
	if _, ok := errors.AsApplicationError(err); ok {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	status := http.StatusInternalServerError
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
	middleware.WriteDomainError(w, r, err, status)
}

func ownTenant(r *http.Request, claimed string) string {
	if tenant, ok := middleware.PrincipalTenant(r); ok {
		return tenant
	}
	return claimed
}

func principalSubjectID(r *http.Request) string {
	if sub := middleware.GetSubjectFromContext(r.Context()); sub != nil {
		return strings.TrimSpace(sub.ID)
	}
	return ""
}

func (h *DeploymentOrchestratorHandler) HandleCreateDeployment(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.create.handler", func(ctx context.Context) error {
		req := contracts.DeployRequest{Wait: true}
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			setSpanHeader(w, ctx)
			writeDecodeProblem(w, r.WithContext(ctx), status, code, err)
			return nil
		}
		if err := middleware.VerifyPrincipalMatch(r, req.TenantID); err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		req.TenantID = ownTenant(r, req.TenantID)
		req.TriggeredBy = principalSubjectID(r)
		instrument.SetAttrs(ctx,
			attribute.String("tenant.id", req.TenantID),
			attribute.String("service.name", req.ServiceName),
		)
		req.Wait = req.Wait || !h.svc.CanBackground()
		run, err := h.starter(req.Wait)(ctx, req)
		if err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		writeCreatedRun(w, r.WithContext(ctx), ctx, run, req.Wait)
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) starter(wait bool) func(context.Context, contracts.DeployRequest) (contracts.DeploymentRun, error) {
	if wait {
		return h.svc.StartDeployment
	}
	return h.svc.SubmitDeployment
}

func writeCreatedRun(w http.ResponseWriter, r *http.Request, ctx context.Context, run contracts.DeploymentRun, waited bool) {
	setSpanHeader(w, ctx)
	status := http.StatusCreated
	if !waited || run.BuildMode == contracts.BuildModeServer || run.BuildMode == contracts.BuildModeCI {
		status = http.StatusAccepted
		w.Header().Set("Location", constants.EndpointDeploymentsPrefix+run.ID)
	}
	middleware.WriteSuccessEnvelope(w, r, status, run)
}

func (h *DeploymentOrchestratorHandler) HandleRollbackDeployment(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.rollback.handler", func(ctx context.Context) error {
		rest := strings.TrimPrefix(r.URL.Path, constants.EndpointDeploymentsPrefix)
		runID := strings.TrimSuffix(rest, constants.EndpointDeploymentRollbackSuffix)
		if !contracts.ValidRunID(runID) {
			writeDomainError(w, r.WithContext(ctx), errors.NewValidationError("invalid deployment run id"))
			return nil
		}
		var in contracts.RollbackDeploymentRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			setSpanHeader(w, ctx)
			writeDecodeProblem(w, r.WithContext(ctx), status, code, err)
			return nil
		}
		run, created, err := h.svc.RollbackDeployment(ctx, ownTenant(r, ""), runID, principalSubjectID(r), in)
		if err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		setSpanHeader(w, ctx)
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		w.Header().Set("Location", constants.EndpointDeploymentsPrefix+run.ID)
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), status, run)
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) HandleListDeployments(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.list.handler", func(ctx context.Context) error {
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
		if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		tenantID = ownTenant(r, tenantID)
		page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenant_id="+tenantID))
		if pErr != nil {
			recordRejection(ctx, pErr)
			middleware.WriteDomainError(w, r.WithContext(ctx), pErr, http.StatusBadRequest)
			return nil
		}
		runs, err := h.svc.ListRuns(ctx, tenantID, page.LastID, page.Limit+1)
		if err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, runs, func(run contracts.DeploymentRun) string { return run.ID })
		setSpanHeader(w, ctx)
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) HandleListWorkloads(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.workloads.handler", func(ctx context.Context) error {
		ctx = snapshot.FromRefresh(ctx, r.URL.Query().Get("refresh"))
		inventory, err := h.svc.ListWorkloads(ctx, ownTenant(r, ""))
		if err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		setSpanHeader(w, ctx)
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, inventory)
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) HandleBuildOptions(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.build-options.handler", func(ctx context.Context) error {
		setSpanHeader(w, ctx)
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, h.svc.BuildOptions(ctx, ownTenant(r, "")))
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.settings.get.handler", func(ctx context.Context) error {
		setSpanHeader(w, ctx)
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, h.svc.BuildSettingsView(ctx, ownTenant(r, "")))
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.settings.update.handler", func(ctx context.Context) error {
		var in contracts.UpdateBuildSettingsRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			setSpanHeader(w, ctx)
			writeDecodeProblem(w, r.WithContext(ctx), status, code, err)
			return nil
		}
		view, err := h.svc.UpdateBuildSettings(ctx, ownTenant(r, ""), in)
		if err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		setSpanHeader(w, ctx)
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, view)
		return nil
	})
}

func (h *DeploymentOrchestratorHandler) HandleGetDeploymentByID(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "deployment-orchestrator.get.handler", func(ctx context.Context) error {
		runID := strings.TrimPrefix(r.URL.Path, constants.EndpointDeploymentsPrefix)
		if runID == "" || strings.Contains(runID, "/") {
			writeDomainError(w, r.WithContext(ctx), errors.NewValidationError("invalid deployment run id"))
			return nil
		}
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id"))
		if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		run, err := h.svc.DescribeRun(ctx, ownTenant(r, tenantID), runID)
		if err != nil {
			writeDomainError(w, r.WithContext(ctx), err)
			return nil
		}
		setSpanHeader(w, ctx)
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, run)
		return nil
	})
}
