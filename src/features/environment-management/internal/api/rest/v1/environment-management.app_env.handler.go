/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ENVIRONMENT VARIABLES & CONFIG HANDLER (V.3 role 02)

 1. Role:
    - Exposes HTTP handlers for /api/v1/apps/{appId}/environments/{environment}/variables*
    and /config endpoints.
 2. Invariants:
    - Every function <= 28 lines; <= 5 parameters; zero inline comments below header.
*/
package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

func writeAppEnvErr(w http.ResponseWriter, r *http.Request, err error) {
	middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
}

func resolveAppEnvPrincipal(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		writeAppEnvErr(w, r, err)
		return "", "", false
	}
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.TenantID) == "" {
		writeAppEnvErr(w, r, errors.NewUnauthorizedError("authenticated tenant context is required"))
		return "", "", false
	}
	return sub.TenantID, sub.ID, true
}

func decodeClosedEnvJSON[T any](w http.ResponseWriter, r *http.Request, dst *T) bool {
	if status, code, err := middleware.DecodeStrictJSON(r, dst); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return false
	}
	return true
}

func (h *EnvironmentRegistryHandler) HandleListAppEnvVariables(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolveAppEnvPrincipal(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ListEnvVariables(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("environment"))
	if err != nil {
		writeAppEnvErr(w, r, err)
		return
	}
	if out.Revision == 0 {
		w.Header().Set(constants.HeaderETag, `"0"`)
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Revision)
}

func (h *EnvironmentRegistryHandler) HandlePutAppEnvVariables(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolveAppEnvPrincipal(w, r)
	if !ok {
		return
	}
	var req contracts.PutEnvVariablesRequest
	if !decodeClosedEnvJSON(w, r, &req) {
		return
	}
	cur, err := h.svc.ListEnvVariables(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("environment"))
	if err != nil {
		writeAppEnvErr(w, r, err)
		return
	}
	tgt := contracts.AppEnvTarget{TenantID: tenantID, ActorID: actorID, AppID: r.PathValue("appId"), Environment: r.PathValue("environment")}
	out, err := h.svc.PutVariablesChecked(r.Context(), tgt, cur, r.Header.Get(constants.HeaderIfMatch), req)
	if err != nil {
		writeAppEnvErr(w, r, err)
		return
	}
	if out.Revision == 0 {
		w.Header().Set(constants.HeaderETag, `"0"`)
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Revision)
}

func (h *EnvironmentRegistryHandler) HandleDeleteAppEnvVariable(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolveAppEnvPrincipal(w, r)
	if !ok {
		return
	}
	out, err := h.svc.DeleteEnvVariable(r.Context(), contracts.DeleteEnvVarCmd{
		Target:  contracts.AppEnvTarget{TenantID: tenantID, AppID: r.PathValue("appId"), Environment: r.PathValue("environment")},
		Key:     r.PathValue("key"),
		IfMatch: r.Header.Get(constants.HeaderIfMatch),
	})
	if err != nil {
		writeAppEnvErr(w, r, err)
		return
	}
	if out.Revision == 0 {
		w.Header().Set(constants.HeaderETag, `"0"`)
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Revision)
}

func (h *EnvironmentRegistryHandler) HandleRotateAppEnvSecrets(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolveAppEnvPrincipal(w, r)
	if !ok {
		return
	}
	var req contracts.RotateSecretsRequest
	if !decodeClosedEnvJSON(w, r, &req) {
		return
	}
	op, err := h.svc.RotateEnvSecrets(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("environment"), req)
	if err != nil {
		writeAppEnvErr(w, r, err)
		return
	}
	w.Header().Set(constants.HeaderLocation, op.StatusURL)
	middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, op)
}

func (h *EnvironmentRegistryHandler) HandleGetAppEnvConfig(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolveAppEnvPrincipal(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetAppEnvConfig(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("environment"))
	if err != nil {
		writeAppEnvErr(w, r, err)
		return
	}
	if out.Revision == 0 {
		w.Header().Set(constants.HeaderETag, `"0"`)
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Revision)
}

func (h *EnvironmentRegistryHandler) HandlePatchAppEnvConfig(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolveAppEnvPrincipal(w, r)
	if !ok {
		return
	}
	var req contracts.PatchEnvironmentConfigRequest
	if !decodeClosedEnvJSON(w, r, &req) {
		return
	}
	in := service.AppEnvConfigPatchInput{Environment: r.PathValue("environment"), IfMatch: r.Header.Get(constants.HeaderIfMatch), Request: req}
	out, err := h.svc.PatchAppEnvConfigIfMatch(r.Context(), tenantID, actorID, r.PathValue("appId"), in)
	if err != nil {
		writeAppEnvErr(w, r, err)
		return
	}
	if out.Revision == 0 {
		w.Header().Set(constants.HeaderETag, `"0"`)
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, out, out.Revision)
}
