/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY REST HANDLER (V.3 role 02)

 1. Role:
    - HTTP handlers for /v1/env-classes, /v1/env-types, /v1/environments, /v1/previews,
      /v1/flows, /v1/promotions, and /v1/environments/{env_uid}/access*.
 2. Invariants:
    - Zero business logic; zero inline comments below this header; <= 30 lines per function.
*/
package restv1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type EnvironmentRegistryHandler struct {
	svc *service.EnvironmentRegistryService
}

func NewEnvironmentRegistryHandler(svc *service.EnvironmentRegistryService) *EnvironmentRegistryHandler {
	return &EnvironmentRegistryHandler{svc: svc}
}

func writeRegistryErr(w http.ResponseWriter, err error, fallbackStatus int) {
	status := fallbackStatus
	switch {
	case sharedErrors.IsNotFoundError(err) || errors.Is(err, adapters.ErrRegistryNotFound):
		status = http.StatusNotFound
	case sharedErrors.IsConflictError(err):
		status = http.StatusConflict
	case sharedErrors.IsUnauthorizedError(err):
		status = http.StatusUnauthorized
	case sharedErrors.IsForbiddenError(err) || errors.Is(err, rules.ErrRequesterForbidden) || errors.Is(err, rules.ErrPromotionTenantDeny) || errors.Is(err, rules.ErrPromotionFreeze):
		status = http.StatusForbidden
	case errors.Is(err, rules.ErrRegionNotAllowed), errors.Is(err, rules.ErrInvalidFlowKind), errors.Is(err, rules.ErrTTLBeyondMax),
		errors.Is(err, rules.ErrPromotionSourceDeny), errors.Is(err, rules.ErrPromotionDigestOnly), errors.Is(err, rules.ErrApproverSameAsReq),
		errors.Is(err, rules.ErrPlanHashMismatch), errors.Is(err, rules.ErrAccessDurationBounds), errors.Is(err, rules.ErrUnresolvedTemplate),
		errors.Is(err, rules.ErrCrossEnvHardcoding), errors.Is(err, rules.ErrFlowExpiryRequired), errors.Is(err, rules.ErrFlowScopeRequired):
		status = http.StatusUnprocessableEntity
	case strings.Contains(err.Error(), "unavailable"):
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (h *EnvironmentRegistryHandler) HandleEnvClasses(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		classes, err := h.svc.ListEnvClasses(r.Context())
		if err != nil {
			writeRegistryErr(w, err, http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, classes)
	case http.MethodPost, http.MethodPatch:
		var req contracts.EnvironmentClass
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeRegistryErr(w, err, http.StatusBadRequest)
			return
		}
		res, err := h.svc.UpsertEnvClass(r.Context(), req)
		if err != nil {
			writeRegistryErr(w, err, http.StatusUnprocessableEntity)
			return
		}
		writeJSON(w, http.StatusOK, res)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *EnvironmentRegistryHandler) HandleEnvTypes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		types, err := h.svc.ListEnvTypes(r.Context())
		if err != nil {
			writeRegistryErr(w, err, http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, types)
	case http.MethodPost, http.MethodPatch:
		var req contracts.EnvironmentType
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeRegistryErr(w, err, http.StatusBadRequest)
			return
		}
		res, err := h.svc.UpsertEnvType(r.Context(), req)
		if err != nil {
			writeRegistryErr(w, err, http.StatusUnprocessableEntity)
			return
		}
		writeJSON(w, http.StatusOK, res)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *EnvironmentRegistryHandler) HandlePlanEnvironment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req contracts.CreateEnvironmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	plan, err := h.svc.PlanEnvironment(r.Context(), req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (h *EnvironmentRegistryHandler) HandleEnvironments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		tenant := r.URL.Query().Get("tenant")
		envs, err := h.svc.ListEnvironments(r.Context(), tenant)
		if err != nil {
			writeRegistryErr(w, err, http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, envs)
	case http.MethodPost:
		h.handleCreateEnvironment(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *EnvironmentRegistryHandler) handleCreateEnvironment(w http.ResponseWriter, r *http.Request) {
	var req contracts.CreateEnvironmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	if sub := middleware.GetSubjectFromContext(r.Context()); sub != nil && req.Requester == "" {
		req.Requester = sub.ID
	}
	env, err := h.svc.CreateOrAdoptEnvironment(r.Context(), req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusAccepted, env)
}

func (h *EnvironmentRegistryHandler) HandleEnvironmentByID(w http.ResponseWriter, r *http.Request) {
	_ = instrument.ServerSpan(r.Context(), "HTTP.EnvironmentByID", func(ctx context.Context) error {
		r = r.WithContext(ctx)
		path := strings.TrimPrefix(r.URL.Path, constants.EndpointEnvironmentsPrefix)
		if path == "" {
			w.WriteHeader(http.StatusNotFound)
			return nil
		}
		if h.dispatchEnvAction(w, r, path) {
			return nil
		}
		parts := strings.Split(path, "/")
		if h.dispatchEnvSubresource(w, r, parts) {
			return nil
		}
		h.handleEnvResourceMethod(w, r, parts[0])
		return nil
	})
}

func (h *EnvironmentRegistryHandler) dispatchEnvAction(w http.ResponseWriter, r *http.Request, path string) bool {
	if r.Method != http.MethodPost {
		return false
	}
	actions := []struct {
		suffix string
		fn     func(http.ResponseWriter, *http.Request, string)
	}{
		{":retire", h.handleRetireEnv},
		{constants.EndpointTerraformSuffix, h.handleRenderTerraform},
		{constants.EndpointPostureSuffix, h.handleVerifyPosture},
		{constants.EndpointConfigRenderSuffix, h.handleRenderConfig},
		{constants.EndpointDriftSuffix, h.handleScanDrift},
		{constants.EndpointPlanCheckSuffix, h.handlePlanCheck},
	}
	for _, a := range actions {
		if strings.HasSuffix(path, a.suffix) {
			a.fn(w, r, strings.TrimSuffix(path, a.suffix))
			return true
		}
	}
	return false
}

func (h *EnvironmentRegistryHandler) handleRenderTerraform(w http.ResponseWriter, r *http.Request, envUID string) {
	cfg, err := h.svc.RenderEnvironmentTerraform(r.Context(), envUID)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *EnvironmentRegistryHandler) handleScanDrift(w http.ResponseWriter, r *http.Request, envUID string) {
	res, err := h.svc.ScanEnvironmentDrift(r.Context(), envUID)
	if err != nil {
		writeRegistryErr(w, err, http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *EnvironmentRegistryHandler) handlePlanCheck(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.TerraformPlanCheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	if err := h.svc.CheckEnvironmentPlanPolicy(r.Context(), envUID, req); err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "passed"})
}

func (h *EnvironmentRegistryHandler) handleRetireEnv(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.RetireEnvironmentRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	env, err := h.svc.RetireEnvironment(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusAccepted, env)
}

func (h *EnvironmentRegistryHandler) handleVerifyPosture(w http.ResponseWriter, r *http.Request, envUID string) {
	var in contracts.PostureCheckInput
	var inPtr *contracts.PostureCheckInput
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeRegistryErr(w, err, http.StatusBadRequest)
			return
		}
		inPtr = &in
	}
	rep, err := h.svc.VerifyEnvironmentPosture(r.Context(), envUID, inPtr)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *EnvironmentRegistryHandler) handleRenderConfig(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.ConfigRenderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	res, err := h.svc.RenderEnvironmentConfig(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *EnvironmentRegistryHandler) dispatchEnvSubresource(w http.ResponseWriter, r *http.Request, parts []string) bool {
	if len(parts) != 2 {
		return false
	}
	envUID, sub := parts[0], parts[1]
	switch {
	case sub == "audit" && r.Method == http.MethodGet:
		h.handleGetAudit(w, r, envUID)
		return true
	case sub == "promotions" && r.Method == http.MethodPost:
		h.handleCreatePromo(w, r, envUID)
		return true
	case sub == "access-requests" && r.Method == http.MethodPost:
		h.handleCreateAccess(w, r, envUID)
		return true
	case sub == "access" && r.Method == http.MethodGet:
		h.handleListAccess(w, r, envUID)
		return true
	}
	return false
}

func (h *EnvironmentRegistryHandler) handleGetAudit(w http.ResponseWriter, r *http.Request, envUID string) {
	env, err := h.svc.GetEnvironment(r.Context(), envUID)
	if err != nil {
		writeRegistryErr(w, err, http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, contracts.EnvironmentAuditResponse{
		EnvUID: env.EnvUID, State: env.State, PostureStatus: env.PostureStatus, Findings: env.AuditFindings,
	})
}

func (h *EnvironmentRegistryHandler) handleCreatePromo(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.CreatePromotionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	promo, err := h.svc.CreatePromotion(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusAccepted, promo)
}

func (h *EnvironmentRegistryHandler) handleCreateAccess(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.CreateAccessRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	grant, err := h.svc.CreateAccessRequest(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusCreated, grant)
}

func (h *EnvironmentRegistryHandler) handleListAccess(w http.ResponseWriter, r *http.Request, envUID string) {
	grants, err := h.svc.ListAccessGrants(r.Context(), envUID)
	if err != nil {
		writeRegistryErr(w, err, http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, grants)
}

func (h *EnvironmentRegistryHandler) handleEnvResourceMethod(w http.ResponseWriter, r *http.Request, envUID string) {
	switch r.Method {
	case http.MethodGet:
		env, err := h.svc.GetEnvironment(r.Context(), envUID)
		if err != nil {
			writeRegistryErr(w, err, http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, env)
	case http.MethodPatch:
		var req contracts.UpdateEnvironmentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeRegistryErr(w, err, http.StatusBadRequest)
			return
		}
		env, err := h.svc.UpdateEnvironment(r.Context(), envUID, req)
		if err != nil {
			writeRegistryErr(w, err, http.StatusUnprocessableEntity)
			return
		}
		writeJSON(w, http.StatusOK, env)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *EnvironmentRegistryHandler) HandlePreviews(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req contracts.CreatePreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	preview, err := h.svc.CreatePreview(r.Context(), req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusAccepted, preview)
}

func (h *EnvironmentRegistryHandler) HandlePreviewByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointPreviewsPrefix)
	if strings.HasSuffix(path, ":extend") && r.Method == http.MethodPost {
		var req contracts.ExtendPreviewRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeRegistryErr(w, err, http.StatusBadRequest)
			return
		}
		preview, err := h.svc.ExtendPreview(r.Context(), strings.TrimSuffix(path, ":extend"), req)
		if err != nil {
			writeRegistryErr(w, err, http.StatusUnprocessableEntity)
			return
		}
		writeJSON(w, http.StatusOK, preview)
		return
	}
	if r.Method == http.MethodDelete {
		preview, err := h.svc.DeletePreview(r.Context(), path)
		if err != nil {
			writeRegistryErr(w, err, http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusAccepted, preview)
		return
	}
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func (h *EnvironmentRegistryHandler) HandleFlows(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		flows, err := h.svc.ListFlows(r.Context(), r.URL.Query().Get("env"))
		if err != nil {
			writeRegistryErr(w, err, http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, flows)
	case http.MethodPost:
		var req contracts.CreateFlowRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeRegistryErr(w, err, http.StatusBadRequest)
			return
		}
		flow, err := h.svc.CreateFlow(r.Context(), req)
		if err != nil {
			writeRegistryErr(w, err, http.StatusUnprocessableEntity)
			return
		}
		writeJSON(w, http.StatusAccepted, flow)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *EnvironmentRegistryHandler) HandleFlowByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointFlowsPrefix)
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if strings.HasSuffix(path, ":approve") {
		h.handleApproveFlow(w, r, strings.TrimSuffix(path, ":approve"))
		return
	}
	if strings.HasSuffix(path, ":revoke") {
		flow, err := h.svc.RevokeFlow(r.Context(), strings.TrimSuffix(path, ":revoke"))
		if err != nil {
			writeRegistryErr(w, err, http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, flow)
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

func (h *EnvironmentRegistryHandler) handleApproveFlow(w http.ResponseWriter, r *http.Request, id string) {
	var req contracts.ApproveFlowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	flow, err := h.svc.ApproveFlow(r.Context(), id, req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, flow)
}

func (h *EnvironmentRegistryHandler) HandlePromotionByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointPromotionsPrefix)
	if strings.HasSuffix(path, ":approve") && r.Method == http.MethodPost {
		h.handleApprovePromotion(w, r, strings.TrimSuffix(path, ":approve"))
		return
	}
	if strings.HasSuffix(path, constants.EndpointRolloutSuffix) && r.Method == http.MethodPost {
		h.handlePromotionRollout(w, r, strings.TrimSuffix(path, constants.EndpointRolloutSuffix))
		return
	}
	if r.Method == http.MethodGet {
		promo, err := h.svc.GetPromotion(r.Context(), path)
		if err != nil {
			writeRegistryErr(w, err, http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, promo)
		return
	}
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func (h *EnvironmentRegistryHandler) handleApprovePromotion(w http.ResponseWriter, r *http.Request, id string) {
	var req contracts.ApprovePromotionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRegistryErr(w, err, http.StatusBadRequest)
		return
	}
	promo, err := h.svc.ApprovePromotion(r.Context(), id, req)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, promo)
}

func (h *EnvironmentRegistryHandler) handlePromotionRollout(w http.ResponseWriter, r *http.Request, id string) {
	var req contracts.RolloutTriggerRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeRegistryErr(w, err, http.StatusBadRequest)
			return
		}
	}
	promo, err := h.svc.ExecutePromotionRollout(r.Context(), id, req.Failed)
	if err != nil {
		writeRegistryErr(w, err, http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, promo)
}
