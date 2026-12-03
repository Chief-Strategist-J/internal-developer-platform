/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY REST HANDLER (V.3 role 02)

 1. Role:
    - HTTP handlers for /v1/env-classes, /v1/env-types, /v1/environments, /v1/previews,
      /v1/flows, /v1/promotions, and /v1/environments/{env_uid}/access*.
 2. Invariants:
    - Zero business logic; zero inline comments below this header.
*/
package restv1

import (
	"encoding/json"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/shared/constants"
	"go.opentelemetry.io/otel"
)

type EnvironmentRegistryHandler struct {
	svc *service.EnvironmentRegistryService
}

func NewEnvironmentRegistryHandler(svc *service.EnvironmentRegistryService) *EnvironmentRegistryHandler {
	return &EnvironmentRegistryHandler{svc: svc}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *EnvironmentRegistryHandler) HandleEnvClasses(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		classes, err := h.svc.ListEnvClasses(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, classes)
	case http.MethodPost, http.MethodPatch:
		var req contracts.EnvironmentClass
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := h.svc.UpsertEnvClass(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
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
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, types)
	case http.MethodPost, http.MethodPatch:
		var req contracts.EnvironmentType
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := h.svc.UpsertEnvType(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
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
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	plan, err := h.svc.PlanEnvironment(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (h *EnvironmentRegistryHandler) HandleEnvironments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req contracts.CreateEnvironmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	env, err := h.svc.CreateOrAdoptEnvironment(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, env)
}

func (h *EnvironmentRegistryHandler) HandleEnvironmentByID(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("environment-management.http").Start(r.Context(), "HTTP.EnvironmentByID")
	defer span.End()
	r = r.WithContext(ctx)
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointEnvironmentsPrefix)
	if path == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if strings.HasSuffix(path, ":retire") && r.Method == http.MethodPost {
		envUID := strings.TrimSuffix(path, ":retire")
		env, err := h.svc.RetireEnvironment(r.Context(), envUID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, env)
		return
	}
	parts := strings.Split(path, "/")
	envUID := parts[0]
	if len(parts) == 2 && parts[1] == "audit" && r.Method == http.MethodGet {
		env, err := h.svc.GetEnvironment(r.Context(), envUID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, contracts.EnvironmentAuditResponse{
			EnvUID:   env.EnvUID,
			State:    env.State,
			Findings: env.AuditFindings,
		})
		return
	}
	if len(parts) == 2 && parts[1] == "promotions" && r.Method == http.MethodPost {
		var req contracts.CreatePromotionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		promo, err := h.svc.CreatePromotion(r.Context(), envUID, req)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, promo)
		return
	}
	if len(parts) == 2 && parts[1] == "access-requests" && r.Method == http.MethodPost {
		var req contracts.CreateAccessRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		grant, err := h.svc.CreateAccessRequest(r.Context(), envUID, req)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, grant)
		return
	}
	if len(parts) == 2 && parts[1] == "access" && r.Method == http.MethodGet {
		grants, err := h.svc.ListAccessGrants(r.Context(), envUID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, grants)
		return
	}
	switch r.Method {
	case http.MethodGet:
		env, err := h.svc.GetEnvironment(r.Context(), envUID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, env)
	case http.MethodPatch:
		var req contracts.UpdateEnvironmentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		env, err := h.svc.UpdateEnvironment(r.Context(), envUID, req)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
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
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	preview, err := h.svc.CreatePreview(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, preview)
}

func (h *EnvironmentRegistryHandler) HandlePreviewByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointPreviewsPrefix)
	if strings.HasSuffix(path, ":extend") && r.Method == http.MethodPost {
		id := strings.TrimSuffix(path, ":extend")
		var req contracts.ExtendPreviewRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		preview, err := h.svc.ExtendPreview(r.Context(), id, req)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, preview)
		return
	}
	if r.Method == http.MethodDelete {
		preview, err := h.svc.DeletePreview(r.Context(), path)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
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
		envUID := r.URL.Query().Get("env")
		flows, err := h.svc.ListFlows(r.Context(), envUID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, flows)
	case http.MethodPost:
		var req contracts.CreateFlowRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		flow, err := h.svc.CreateFlow(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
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
		id := strings.TrimSuffix(path, ":approve")
		var req contracts.ApproveFlowRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		flow, err := h.svc.ApproveFlow(r.Context(), id, req)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, flow)
		return
	}
	if strings.HasSuffix(path, ":revoke") {
		id := strings.TrimSuffix(path, ":revoke")
		flow, err := h.svc.RevokeFlow(r.Context(), id)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, flow)
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

func (h *EnvironmentRegistryHandler) HandlePromotionByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointPromotionsPrefix)
	if strings.HasSuffix(path, ":approve") && r.Method == http.MethodPost {
		id := strings.TrimSuffix(path, ":approve")
		var req contracts.ApprovePromotionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		promo, err := h.svc.ApprovePromotion(r.Context(), id, req)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, promo)
		return
	}
	if r.Method == http.MethodGet {
		promo, err := h.svc.GetPromotion(r.Context(), path)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, promo)
		return
	}
	w.WriteHeader(http.StatusMethodNotAllowed)
}
