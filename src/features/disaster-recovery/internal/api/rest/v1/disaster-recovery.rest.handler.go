/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DISASTER RECOVERY INGRESS HANDLER

1. Ingress Flow Execution:
  - Ingests W3C trace context, correlation, causation, tenant ID, and idempotency key via shared utils.
  - Wraps execution in OpenTelemetry Tier-2 handler spans ("disaster_recovery.handler.*").
  - Enforces closed-schema JSON request validation (additionalProperties: false).
  - Routes to DisasterRecoveryService methods:
  - Plans: CreatePlan, GetPlan, ListPlans, CheckReadiness.
  - Incidents: DeclareIncident, ApproveIncident.
  - Failover: InitiateFailover, ApproveAndExecuteFailover, AbortFailover.
  - Failback: ExecuteFailback.
  - Fencing: FenceDataset, GetFencingEpoch.
  - Drills: RunDrill.
  - Restore: InitiateRestore.
  - Breakglass: ActivateBreakglass.
  - Encapsulates results in standard RFC-compliant ApiResponse envelopes.

2. Invariants:
  - Zero mid-function comments.
  - All responses return strictly typecast envelope payloads.
  - 100% comment-free function bodies.
*/
package restv1

import (
	"context"
	stderrors "errors"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/features/disaster-recovery/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/constants"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

type DisasterRecoveryHandler struct {
	service *service.DisasterRecoveryService
}

func NewDisasterRecoveryHandler(s *service.DisasterRecoveryService) *DisasterRecoveryHandler {
	return &DisasterRecoveryHandler{service: s}
}

func (h *DisasterRecoveryHandler) HandlePlans(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.plans", func(ctx context.Context) error {
		switch r.Method {
		case http.MethodPost:
			h.createPlan(w, r, ctx, meta)
		case http.MethodGet:
			h.listPlans(w, r, ctx, meta)
		default:
			middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
		}
		return nil
	})
}

func (h *DisasterRecoveryHandler) HandleSinglePlan(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.single_plan", func(ctx context.Context) error {
		path := strings.TrimPrefix(r.URL.Path, constants.EndpointDRPlansPrefix)

		if strings.HasSuffix(path, ":checkReadiness") && r.Method == http.MethodPost {
			planID := strings.TrimSuffix(path, ":checkReadiness")
			h.checkReadiness(w, r, ctx, meta, planID)
			return nil
		}

		if strings.HasSuffix(path, "/rpo") && r.Method == http.MethodGet {
			planID := strings.TrimSuffix(path, "/rpo")
			h.getPlanRPO(w, r, ctx, meta, planID)
			return nil
		}

		if r.Method == http.MethodGet {
			h.getPlan(w, r, ctx, meta, path)
			return nil
		}

		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
		return nil
	})
}

func (h *DisasterRecoveryHandler) HandleDeclareIncident(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.declare_incident", func(ctx context.Context) error {
		if !requirePostMethod(w, r) {
			return nil
		}
		var cmd contracts.DeclareIncidentCommand
		if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
			return err
		}
		if !h.bindAndMatchTenant(ctx, w, r, meta, &cmd.TenantID) {
			return nil
		}
		inc, err := h.service.DeclareIncident(ctx, cmd)
		return writeTypedResult(h, w, r.WithContext(ctx), actionOutcome[*contracts.DRIncidentRecord]{http.StatusAccepted, inc, err})
	})
}

func (h *DisasterRecoveryHandler) HandleApproveIncident(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.approve_incident", func(ctx context.Context) error {
		if !requirePostMethod(w, r) {
			return nil
		}
		var cmd contracts.ApproveIncidentCommand
		if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
			return err
		}
		cmd.IncidentID = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointDRIncidentsApprovePrefix), ":approve")
		if !h.bindAndMatchTenant(ctx, w, r, meta, &cmd.TenantID) {
			return nil
		}
		inc, err := h.service.ApproveIncident(ctx, cmd)
		return writeTypedResult(h, w, r.WithContext(ctx), actionOutcome[*contracts.DRIncidentRecord]{http.StatusOK, inc, err})
	})
}

func (h *DisasterRecoveryHandler) HandleFailovers(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.failovers", func(ctx context.Context) error {
		if !requirePostMethod(w, r) {
			return nil
		}
		var cmd contracts.InitiateFailoverCommand
		if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
			return err
		}
		if !h.bindAndMatchTenant(ctx, w, r, meta, &cmd.TenantID) {
			return nil
		}
		op, err := h.service.InitiateFailover(ctx, cmd)
		return writeTypedResult(h, w, r.WithContext(ctx), actionOutcome[*contracts.DRFailoverOperationRecord]{http.StatusAccepted, op, err})
	})
}

func (h *DisasterRecoveryHandler) HandleSingleFailover(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.single_failover", func(ctx context.Context) error {
		path := strings.TrimPrefix(r.URL.Path, constants.EndpointDRFailoversPrefix)
		if strings.HasSuffix(path, ":approve") && r.Method == http.MethodPost {
			h.approveFailover(w, r, ctx, meta, strings.TrimSuffix(path, ":approve"))
			return nil
		}
		if strings.HasSuffix(path, ":abort") && r.Method == http.MethodPost {
			h.abortFailover(w, r, ctx, meta, strings.TrimSuffix(path, ":abort"))
			return nil
		}
		if r.Method == http.MethodGet {
			h.getFailoverOperation(w, r, ctx, meta, path)
			return nil
		}
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
		return nil
	})
}

func (h *DisasterRecoveryHandler) HandleFailback(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.failback", func(ctx context.Context) error {
		if id, ok := extractGetSuffix(r, constants.EndpointDRFailbacksPrefix); ok {
			h.getFailbackOperation(w, r, ctx, meta, id)
			return nil
		}
		if !requireGetOrPost(w, r) {
			return nil
		}
		var cmd contracts.ExecuteFailbackCommand
		if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
			return err
		}
		if !h.bindAndMatchTenant(ctx, w, r, meta, &cmd.TenantID) {
			return nil
		}
		op, err := h.service.ExecuteFailback(ctx, cmd)
		return writeTypedResult(h, w, r.WithContext(ctx), actionOutcome[*contracts.DRFailbackOperationRecord]{http.StatusOK, op, err})
	})
}

func (h *DisasterRecoveryHandler) HandleDatasets(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.datasets", func(ctx context.Context) error {
		path := strings.TrimPrefix(r.URL.Path, constants.EndpointDRDatasetsPrefix)
		if strings.HasSuffix(path, ":fence") && r.Method == http.MethodPost {
			h.fenceDataset(w, r, ctx, meta, strings.TrimSuffix(path, ":fence"))
			return nil
		}
		if strings.HasSuffix(path, "/epoch") && r.Method == http.MethodGet {
			h.getDatasetEpoch(w, r, ctx, meta, strings.TrimSuffix(path, "/epoch"))
			return nil
		}
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
		return nil
	})
}

func (h *DisasterRecoveryHandler) HandleDrills(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.drills", func(ctx context.Context) error {
		if id, ok := extractGetSuffix(r, constants.EndpointDRDrillsPrefix); ok {
			h.getDrillRun(w, r, ctx, meta, id)
			return nil
		}
		if !requireGetOrPost(w, r) {
			return nil
		}
		var cmd contracts.RunDrillCommand
		if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
			return err
		}
		if !h.bindAndMatchTenant(ctx, w, r, meta, &cmd.TenantID) {
			return nil
		}
		rec, err := h.service.RunDrill(ctx, cmd)
		return writeTypedResult(h, w, r.WithContext(ctx), actionOutcome[*contracts.DrillRunRecord]{http.StatusOK, rec, err})
	})
}

func (h *DisasterRecoveryHandler) HandleRestores(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.restores", func(ctx context.Context) error {
		if id, ok := extractGetSuffix(r, constants.EndpointDRRestoresPrefix); ok {
			h.getRestoreOperation(w, r, ctx, meta, id)
			return nil
		}
		if !requireGetOrPost(w, r) {
			return nil
		}
		var cmd contracts.InitiateRestoreCommand
		if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
			return err
		}
		if !h.bindAndMatchTenant(ctx, w, r, meta, &cmd.TenantID) {
			return nil
		}
		rec, err := h.service.InitiateRestore(ctx, cmd)
		return writeTypedResult(h, w, r.WithContext(ctx), actionOutcome[*contracts.DRRestoreOperationRecord]{http.StatusAccepted, rec, err})
	})
}

func (h *DisasterRecoveryHandler) HandleEvidence(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.evidence", func(ctx context.Context) error {
		if r.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, r, http.MethodGet)
			return nil
		}
		path := strings.TrimPrefix(r.URL.Path, constants.EndpointDREvidencePrefix)
		if path == "" || path == r.URL.Path {
			middleware.WriteProblem(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "missing evidence runId")
			return nil
		}
		h.getEvidenceBundle(w, r, ctx, meta, path)
		return nil
	})
}

func (h *DisasterRecoveryHandler) HandleBreakglass(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "disaster_recovery.handler.breakglass", func(ctx context.Context) error {
		if !requirePostMethod(w, r) {
			return nil
		}
		var cmd contracts.ActivateBreakglassCommand
		if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
			return err
		}
		if !h.bindAndMatchTenant(ctx, w, r, meta, &cmd.TenantID) {
			return nil
		}
		rec, err := h.service.ActivateBreakglass(ctx, cmd)
		return writeTypedResult(h, w, r.WithContext(ctx), actionOutcome[*contracts.BreakglassGrantRecord]{http.StatusOK, rec, err})
	})
}

func requirePostMethod(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		middleware.WriteMethodNotAllowed(w, r, http.MethodPost)
		return false
	}
	return true
}

func requireGetOrPost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
		return false
	}
	return true
}

func extractGetSuffix(r *http.Request, prefix string) (string, bool) {
	if r.Method != http.MethodGet {
		return "", false
	}
	id := strings.TrimPrefix(r.URL.Path, prefix)
	return id, id != "" && id != r.URL.Path
}

func (h *DisasterRecoveryHandler) bindAndMatchTenant(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, tenantID *string) bool {
	if *tenantID == "" {
		*tenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, *tenantID); err != nil {
		h.writeError(ctx, w, r, meta, err)
		return false
	}
	return true
}

type actionOutcome[T any] struct {
	status int
	data   T
	err    error
}

func writeTypedResult[T any](h *DisasterRecoveryHandler, w http.ResponseWriter, r *http.Request, res actionOutcome[T]) error {
	meta := middleware.ExtractIngressMetadata(r)
	if res.err != nil {
		h.writeError(r.Context(), w, r, meta, res.err)
		return res.err
	}
	h.writeSuccess(w, r, meta, res.status, res.data)
	return nil
}

func (h *DisasterRecoveryHandler) createPlan(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata) {
	var cmd contracts.CreateDRPlanCommand
	if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
		return
	}

	if cmd.TenantID == "" {
		cmd.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cmd.TenantID); err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	if cmd.CorrelationID == "" {
		cmd.CorrelationID = meta.CorrelationID
	}
	if cmd.IdempotencyKey == "" {
		cmd.IdempotencyKey = meta.IdempotencyKey
	}

	plan, err := h.service.CreatePlan(ctx, cmd)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}

	h.writeSuccess(w, r, meta, http.StatusCreated, plan)
}

func (h *DisasterRecoveryHandler) listPlans(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata) {
	if err := contracts.ValidateTenantID(meta.TenantID); err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	plans, err := h.service.ListPlans(ctx, meta.TenantID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	paged, pageReq, pErr := middleware.PaginateSlice(r.WithContext(ctx), plans, func(p contracts.DRPlanRecord) string { return p.ID }, middleware.BuildFilterHash("plans"))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	h.writeSuccess(w, pageReq, meta, http.StatusOK, paged)
}

func (h *DisasterRecoveryHandler) getPlan(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, planID string) {
	plan, err := h.service.GetPlan(ctx, meta.TenantID, planID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, plan)
}

func (h *DisasterRecoveryHandler) getPlanRPO(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, planID string) {
	rpo, err := h.service.GetPlanRPO(ctx, meta.TenantID, planID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, rpo)
}

func (h *DisasterRecoveryHandler) getFailoverOperation(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, opID string) {
	op, err := h.service.GetFailoverOperation(ctx, meta.TenantID, opID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, op)
}

func (h *DisasterRecoveryHandler) getFailbackOperation(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, opID string) {
	op, err := h.service.GetFailbackOperation(ctx, meta.TenantID, opID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, op)
}

func (h *DisasterRecoveryHandler) getDrillRun(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, runID string) {
	drill, err := h.service.GetDrillRun(ctx, meta.TenantID, runID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, drill)
}

func (h *DisasterRecoveryHandler) getEvidenceBundle(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, runID string) {
	evidence, err := h.service.GetEvidenceBundle(ctx, meta.TenantID, runID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, evidence)
}

func (h *DisasterRecoveryHandler) getRestoreOperation(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, opID string) {
	restore, err := h.service.GetRestoreOperation(ctx, meta.TenantID, opID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, restore)
}

func (h *DisasterRecoveryHandler) checkReadiness(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, planID string) {
	result, err := h.service.CheckReadiness(ctx, meta.TenantID, planID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, result)
}

func (h *DisasterRecoveryHandler) approveFailover(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, opID string) {
	var cmd contracts.ApproveFailoverCommand
	if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
		return
	}

	cmd.OperationID = opID
	if cmd.TenantID == "" {
		cmd.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cmd.TenantID); err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}

	op, err := h.service.ApproveAndExecuteFailover(ctx, cmd)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}

	h.writeSuccess(w, r, meta, http.StatusOK, op)
}

func (h *DisasterRecoveryHandler) abortFailover(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, opID string) {
	var cmd contracts.AbortFailoverCommand
	if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
		return
	}

	cmd.OperationID = opID
	if cmd.TenantID == "" {
		cmd.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cmd.TenantID); err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}

	op, err := h.service.AbortFailover(ctx, cmd)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}

	h.writeSuccess(w, r, meta, http.StatusOK, op)
}

func (h *DisasterRecoveryHandler) fenceDataset(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, datasetID string) {
	var cmd contracts.FenceDatasetCommand
	if err := h.decodeStrict(ctx, w, r, &cmd); err != nil {
		return
	}

	cmd.DatasetID = datasetID
	if cmd.TenantID == "" {
		cmd.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cmd.TenantID); err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}

	epoch, err := h.service.FenceDataset(ctx, cmd)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}

	h.writeSuccess(w, r, meta, http.StatusOK, epoch)
}

func (h *DisasterRecoveryHandler) getDatasetEpoch(w http.ResponseWriter, r *http.Request, ctx context.Context, meta utils.IngressMetadata, datasetID string) {
	epoch, err := h.service.GetFencingEpoch(ctx, datasetID)
	if err != nil {
		h.writeError(ctx, w, r, meta, err)
		return
	}
	h.writeSuccess(w, r, meta, http.StatusOK, epoch)
}

func (h *DisasterRecoveryHandler) decodeStrict(ctx context.Context, w http.ResponseWriter, r *http.Request, dst interface{}) error {
	status, code, err := middleware.DecodeStrictJSON(r, dst)
	if err == nil {
		return nil
	}
	span := observability.CurrentSpan(ctx)
	if span != nil && span.IsRecording() {
		observability.RecordError(span, err)
	}
	middleware.WriteProblem(w, r, status, code, err.Error())
	return err
}

func (h *DisasterRecoveryHandler) writeSuccess(w http.ResponseWriter, r *http.Request, _ utils.IngressMetadata, statusCode int, data interface{}) {
	middleware.WriteSuccessEnvelope(w, r, statusCode, data)
}

func (h *DisasterRecoveryHandler) writeError(ctx context.Context, w http.ResponseWriter, r *http.Request, _ utils.IngressMetadata, err error) {
	span := observability.CurrentSpan(ctx)
	if span != nil && span.IsRecording() {
		observability.RecordError(span, err)
	}

	statusCode := http.StatusInternalServerError
	errCode := constants.ErrCodeInternalError
	errMsg := "internal server error"
	var appErr *appErrors.ApplicationError
	if stderrors.As(err, &appErr) {
		statusCode = appErr.StatusCode
		if appErr.CanonicalCode != "" {
			errCode = appErr.CanonicalCode
		}
		if statusCode < http.StatusInternalServerError && appErr.Message != "" {
			errMsg = appErr.Message
		}
	}
	middleware.WriteProblem(w, r, statusCode, errCode, errMsg)
}
