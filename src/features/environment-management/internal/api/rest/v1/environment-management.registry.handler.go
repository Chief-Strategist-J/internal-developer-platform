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
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

type EnvironmentRegistryHandler struct {
	svc *service.EnvironmentRegistryService
}

func NewEnvironmentRegistryHandler(svc *service.EnvironmentRegistryService) *EnvironmentRegistryHandler {
	return &EnvironmentRegistryHandler{svc: svc}
}

func writeRegistryErr(w http.ResponseWriter, r *http.Request, err error, fallbackStatus int) {
	status, code := mapStatusAndCode(err, fallbackStatus)
	switch {
	case errors.Is(err, adapters.ErrRegistryNotFound):
		status, code = http.StatusNotFound, "NOT_FOUND"
	case errors.Is(err, rules.ErrRequesterForbidden) || errors.Is(err, rules.ErrPromotionTenantDeny) || errors.Is(err, rules.ErrPromotionFreeze):
		status, code = http.StatusForbidden, "FORBIDDEN"
	case errors.Is(err, rules.ErrRegionNotAllowed), errors.Is(err, rules.ErrInvalidFlowKind), errors.Is(err, rules.ErrTTLBeyondMax),
		errors.Is(err, rules.ErrPromotionSourceDeny), errors.Is(err, rules.ErrPromotionDigestOnly), errors.Is(err, rules.ErrApproverSameAsReq),
		errors.Is(err, rules.ErrPlanHashMismatch), errors.Is(err, rules.ErrAccessDurationBounds), errors.Is(err, rules.ErrUnresolvedTemplate),
		errors.Is(err, rules.ErrCrossEnvHardcoding), errors.Is(err, rules.ErrFlowExpiryRequired), errors.Is(err, rules.ErrFlowScopeRequired),
		errors.Is(err, rules.ErrDataClassRegionDeny), errors.Is(err, rules.ErrTerraformStateBucketMissing),
		errors.Is(err, rules.ErrRetentionRequired), errors.Is(err, rules.ErrBillingAccountRequired),
		errors.Is(err, rules.ErrAccessSelfApproval), errors.Is(err, rules.ErrAccessNotPending), errors.Is(err, rules.ErrPromotionAttestFail):
		status, code = http.StatusUnprocessableEntity, "RULE_VIOLATED"
	}
	writeProblem(w, r, status, code, safeDetail(status, code, err))
}

func (h *EnvironmentRegistryHandler) HandleEnvClasses(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.handleListEnvClasses(w, r)
	case http.MethodPost, http.MethodPatch:
		var req contracts.EnvironmentClass
		if st, code, err := decodeStrictJSON(r, &req); err != nil {
			writeProblem(w, r, st, code, err.Error())
			return
		}
		res, err := h.svc.UpsertEnvClass(r.Context(), req)
		if err != nil {
			writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
			return
		}
		writeVersionedEnvelope(w, r, http.StatusOK, res, res.Version)
	default:
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost, http.MethodPatch)
	}
}

func (h *EnvironmentRegistryHandler) handleListEnvClasses(w http.ResponseWriter, r *http.Request) {
	page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("env-classes"))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	classes, err := h.svc.PageEnvClasses(r.Context(), page.LastID, page.Limit+1)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pageReq := middleware.FinalizeCursorPage(r, page, classes, func(c contracts.EnvironmentClass) string { return c.ID })
	writeEnvelope(w, pageReq, http.StatusOK, paged)
}

func (h *EnvironmentRegistryHandler) HandleEnvTypes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.handleListEnvTypes(w, r)
	case http.MethodPost, http.MethodPatch:
		var req contracts.EnvironmentType
		if st, code, err := decodeStrictJSON(r, &req); err != nil {
			writeProblem(w, r, st, code, err.Error())
			return
		}
		res, err := h.svc.UpsertEnvType(r.Context(), req)
		if err != nil {
			writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
			return
		}
		writeVersionedEnvelope(w, r, http.StatusOK, res, res.Version)
	default:
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost, http.MethodPatch)
	}
}

func (h *EnvironmentRegistryHandler) handleListEnvTypes(w http.ResponseWriter, r *http.Request) {
	page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("env-types"))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	types, err := h.svc.PageEnvTypes(r.Context(), page.LastID, page.Limit+1)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pageReq := middleware.FinalizeCursorPage(r, page, types, func(t contracts.EnvironmentType) string { return t.ID })
	writeEnvelope(w, pageReq, http.StatusOK, paged)
}

func (h *EnvironmentRegistryHandler) HandlePlanEnvironment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteMethodNotAllowed(w, r, http.MethodPost)
		return
	}
	var req contracts.CreateEnvironmentRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if err := verifyPrincipalMatch(r, req.TenantRef); err != nil {
		writeProblem(w, r, http.StatusForbidden, "TENANT_MISMATCH", err.Error())
		return
	}
	plan, err := h.svc.PlanEnvironment(r.Context(), req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, plan)
}

func (h *EnvironmentRegistryHandler) HandleEnvironments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.handleListEnvironments(w, r)
	case http.MethodPost:
		h.handleCreateEnvironment(w, r)
	default:
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
	}
}

func (h *EnvironmentRegistryHandler) handleListEnvironments(w http.ResponseWriter, r *http.Request) {
	tenant, _ := middleware.PrincipalTenant(r)
	if err := verifyPrincipalMatch(r, r.URL.Query().Get("tenant")); err != nil {
		writeProblem(w, r, http.StatusForbidden, "TENANT_MISMATCH", err.Error())
		return
	}
	page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenant="+tenant))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	envs, err := h.svc.PageEnvironments(r.Context(), tenant, page.LastID, page.Limit+1)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pageReq := middleware.FinalizeCursorPage(r, page, envs, func(e contracts.Environment) string { return e.EnvUID })
	writeEnvelope(w, pageReq, http.StatusOK, paged)
}

func (h *EnvironmentRegistryHandler) handleCreateEnvironment(w http.ResponseWriter, r *http.Request) {
	var req contracts.CreateEnvironmentRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if err := verifyPrincipalMatch(r, req.TenantRef); err != nil {
		writeProblem(w, r, http.StatusForbidden, "TENANT_MISMATCH", err.Error())
		return
	}
	if sub := middleware.GetSubjectFromContext(r.Context()); sub != nil && req.Requester == "" {
		req.Requester = sub.ID
	}
	env, err := h.svc.CreateOrAdoptEnvironment(r.Context(), req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeVersionedEnvelope(w, r, http.StatusAccepted, env, env.Version)
}

func (h *EnvironmentRegistryHandler) HandleEnvironmentByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointEnvironmentsPrefix)
	if path == "" {
		writeProblem(w, r, http.StatusNotFound, "NOT_FOUND", "environment route not found")
		return
	}
	if h.dispatchEnvAction(w, r, path) {
		return
	}
	parts := strings.Split(path, "/")
	if h.dispatchEnvSubresource(w, r, parts) {
		return
	}
	h.handleEnvResourceMethod(w, r, parts[0])
}

func (h *EnvironmentRegistryHandler) dispatchEnvAction(w http.ResponseWriter, r *http.Request, path string) bool {
	if r.Method == http.MethodGet && strings.HasSuffix(path, constants.EndpointConfigDownloadSuffix) {
		h.handleDownloadConfig(w, r, strings.TrimSuffix(path, constants.EndpointConfigDownloadSuffix))
		return true
	}
	if r.Method != http.MethodPost {
		return false
	}
	actions := []struct {
		suffix string
		fn     func(http.ResponseWriter, *http.Request, string)
	}{
		{constants.EndpointEnvRetireSuffix, h.handleRetireEnv},
		{constants.EndpointEnvReAuditSuffix, h.handleReAuditEnv},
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
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, cfg)
}

func (h *EnvironmentRegistryHandler) handleScanDrift(w http.ResponseWriter, r *http.Request, envUID string) {
	res, err := h.svc.ScanEnvironmentDrift(r.Context(), envUID)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusBadGateway)
		return
	}
	writeEnvelope(w, r, http.StatusOK, res)
}

func (h *EnvironmentRegistryHandler) handlePlanCheck(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.TerraformPlanCheckRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if err := h.svc.CheckEnvironmentPlanPolicy(r.Context(), envUID, req); err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, map[string]string{"status": "passed"})
}

func (h *EnvironmentRegistryHandler) handleRetireEnv(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.RetireEnvironmentRequest
	if r.Body != nil && r.ContentLength > 0 {
		if st, code, err := decodeStrictJSON(r, &req); err != nil {
			writeProblem(w, r, st, code, err.Error())
			return
		}
	}
	env, err := h.svc.RetireEnvironment(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusNotFound)
		return
	}
	writeVersionedEnvelope(w, r, http.StatusAccepted, env, env.Version)
}

func (h *EnvironmentRegistryHandler) handleVerifyPosture(w http.ResponseWriter, r *http.Request, envUID string) {
	var in contracts.PostureCheckInput
	var inPtr *contracts.PostureCheckInput
	if r.Body != nil && r.ContentLength > 0 {
		if st, code, err := decodeStrictJSON(r, &in); err != nil {
			writeProblem(w, r, st, code, err.Error())
			return
		}
		inPtr = &in
	}
	rep, err := h.svc.VerifyEnvironmentPosture(r.Context(), envUID, inPtr)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, rep)
}

func (h *EnvironmentRegistryHandler) handleReAuditEnv(w http.ResponseWriter, r *http.Request, envUID string) {
	var in contracts.AdoptionAuditInput
	var inPtr *contracts.AdoptionAuditInput
	if r.Body != nil && r.ContentLength > 0 {
		if st, code, err := decodeStrictJSON(r, &in); err != nil {
			writeProblem(w, r, st, code, err.Error())
			return
		}
		inPtr = &in
	}
	env, err := h.svc.ReAuditEnvironment(r.Context(), envUID, inPtr)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeVersionedEnvelope(w, r, http.StatusOK, env, env.Version)
}

func (h *EnvironmentRegistryHandler) HandleBootstrapGCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteMethodNotAllowed(w, r, http.MethodPost)
		return
	}
	var req contracts.BootstrapGCPRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	res, err := h.svc.BootstrapGCPControlPlane(r.Context(), req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, res)
}

func (h *EnvironmentRegistryHandler) handleRenderConfig(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.ConfigRenderRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	res, err := h.svc.RenderEnvironmentConfig(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, res)
}

func (h *EnvironmentRegistryHandler) handleDownloadConfig(w http.ResponseWriter, r *http.Request, envUID string) {
	bundle, err := h.svc.BuildDownloadConfigBundle(r.Context(), envUID)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	if err := verifyPrincipalMatch(r, bundle.TenantRef); err != nil {
		writeProblem(w, r, http.StatusForbidden, constants.ErrCodeTenantMismatch, err.Error())
		return
	}
	w.Header().Set("X-Config-Digest-SHA256", bundle.ConfigDigestHash)
	w.Header().Set("Cache-Control", "no-store")
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "zip") {
		h.writeDownloadZip(w, r, bundle)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="env-%s-config.json"`, bundle.EnvUID))
	writeEnvelope(w, r, http.StatusOK, bundle)
}

func (h *EnvironmentRegistryHandler) writeDownloadZip(w http.ResponseWriter, r *http.Request, bundle contracts.DownloadConfigBundle) {
	rawZip, err := encodeBundleZip(bundle.Files)
	if err != nil {
		writeProblem(w, r, http.StatusInternalServerError, constants.ErrCodeInternalError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="env-%s-config.zip"`, bundle.EnvUID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(rawZip)
}

func encodeBundleZip(files map[string]string) ([]byte, error) {
	names := make([]string, 0, len(files))
	for k := range files {
		names = append(names, k)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		f, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write([]byte(files[name])); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (h *EnvironmentRegistryHandler) dispatchEnvSubresource(w http.ResponseWriter, r *http.Request, parts []string) bool {
	if len(parts) == 3 && parts[1] == constants.SubresourceEnvAccess && strings.HasSuffix(parts[2], constants.EndpointAccessApproveSuffix) && r.Method == http.MethodPost {
		grantID := strings.TrimSuffix(parts[2], constants.EndpointAccessApproveSuffix)
		h.handleApproveAccess(w, r, grantID)
		return true
	}
	if len(parts) != 2 {
		return false
	}
	envUID, sub := parts[0], parts[1]
	switch {
	case sub == constants.SubresourceEnvAudit && r.Method == http.MethodGet:
		h.handleGetAudit(w, r, envUID)
		return true
	case sub == constants.SubresourceEnvPromotions && r.Method == http.MethodPost:
		h.handleCreatePromo(w, r, envUID)
		return true
	case sub == constants.SubresourceEnvAccessRequests && r.Method == http.MethodPost:
		h.handleCreateAccess(w, r, envUID)
		return true
	case sub == constants.SubresourceEnvAccess && r.Method == http.MethodGet:
		h.handleListAccess(w, r, envUID)
		return true
	}
	return false
}

func (h *EnvironmentRegistryHandler) handleGetAudit(w http.ResponseWriter, r *http.Request, envUID string) {
	env, err := h.svc.GetEnvironment(r.Context(), envUID)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusNotFound)
		return
	}
	writeEnvelope(w, r, http.StatusOK, contracts.EnvironmentAuditResponse{
		EnvUID: env.EnvUID, State: env.State, PostureStatus: env.PostureStatus, Findings: env.AuditFindings,
	})
}

func (h *EnvironmentRegistryHandler) handleCreatePromo(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.CreatePromotionRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if !bindPrincipalActor(w, r, &req.Requester) {
		return
	}
	promo, err := h.svc.CreatePromotion(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusAccepted, promo)
}

func (h *EnvironmentRegistryHandler) handleCreateAccess(w http.ResponseWriter, r *http.Request, envUID string) {
	var req contracts.CreateAccessRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if !bindPrincipalActor(w, r, &req.Requester) {
		return
	}
	grant, err := h.svc.CreateAccessRequest(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusCreated, grant)
}

func (h *EnvironmentRegistryHandler) handleApproveAccess(w http.ResponseWriter, r *http.Request, grantID string) {
	var req contracts.ApproveAccessRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if !bindPrincipalActor(w, r, &req.Approver) {
		return
	}
	grant, err := h.svc.ApproveAccessRequest(r.Context(), grantID, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, grant)
}

func (h *EnvironmentRegistryHandler) handleListAccess(w http.ResponseWriter, r *http.Request, envUID string) {
	page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("env_uid="+envUID))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	grants, err := h.svc.PageAccessRequestsByEnv(r.Context(), envUID, page.LastID, page.Limit+1)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pageReq := middleware.FinalizeCursorPage(r, page, grants, func(g contracts.AccessRequest) string { return g.ID })
	writeEnvelope(w, pageReq, http.StatusOK, paged)
}

func (h *EnvironmentRegistryHandler) handleEnvResourceMethod(w http.ResponseWriter, r *http.Request, envUID string) {
	switch r.Method {
	case http.MethodGet:
		env, err := h.svc.GetEnvironment(r.Context(), envUID)
		if err != nil {
			writeRegistryErr(w, r, err, http.StatusNotFound)
			return
		}
		writeVersionedEnvelope(w, r, http.StatusOK, env, env.Version)
	case http.MethodPatch:
		h.handlePatchEnv(w, r, envUID)
	default:
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPatch)
	}
}

func (h *EnvironmentRegistryHandler) handlePatchEnv(w http.ResponseWriter, r *http.Request, envUID string) {
	ifMatch := strings.TrimSpace(r.Header.Get("If-Match"))
	if ifMatch == "" {
		writeProblem(w, r, http.StatusPreconditionRequired, "PRECONDITION_REQUIRED", "If-Match header is required")
		return
	}
	cur, err := h.svc.GetEnvironment(r.Context(), envUID)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusNotFound)
		return
	}
	if ifMatch != fmt.Sprintf(`"%d"`, cur.Version) {
		writeProblem(w, r, http.StatusPreconditionFailed, "PRECONDITION_FAILED", "If-Match ETag does not match current version")
		return
	}
	var req contracts.UpdateEnvironmentRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	env, err := h.svc.UpdateEnvironment(r.Context(), envUID, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeVersionedEnvelope(w, r, http.StatusOK, env, env.Version)
}

func (h *EnvironmentRegistryHandler) HandlePreviews(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		middleware.WriteMethodNotAllowed(w, r, http.MethodPost)
		return
	}
	var req contracts.CreatePreviewRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if err := verifyPrincipalMatch(r, req.TenantRef); err != nil {
		writeProblem(w, r, http.StatusForbidden, "TENANT_MISMATCH", err.Error())
		return
	}
	preview, err := h.svc.CreatePreview(r.Context(), req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusAccepted, preview)
}

func (h *EnvironmentRegistryHandler) HandlePreviewByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointPreviewsPrefix)
	if r.Method == http.MethodGet {
		h.handleGetPreview(w, r, path)
		return
	}
	if strings.HasSuffix(path, constants.EndpointPreviewExtendSuffix) && r.Method == http.MethodPost {
		h.handleExtendPreview(w, r, strings.TrimSuffix(path, constants.EndpointPreviewExtendSuffix))
		return
	}
	if r.Method == http.MethodDelete {
		h.handleDeletePreview(w, r, path)
		return
	}
	middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost, http.MethodDelete)
}

func (h *EnvironmentRegistryHandler) handleGetPreview(w http.ResponseWriter, r *http.Request, id string) {
	preview, err := h.svc.GetPreview(r.Context(), id)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusNotFound)
		return
	}
	writeEnvelope(w, r, http.StatusOK, preview)
}

func (h *EnvironmentRegistryHandler) handleExtendPreview(w http.ResponseWriter, r *http.Request, id string) {
	var req contracts.ExtendPreviewRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	preview, err := h.svc.ExtendPreview(r.Context(), id, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, preview)
}

func (h *EnvironmentRegistryHandler) handleDeletePreview(w http.ResponseWriter, r *http.Request, id string) {
	preview, err := h.svc.DeletePreview(r.Context(), id)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusNotFound)
		return
	}
	writeEnvelope(w, r, http.StatusAccepted, preview)
}

func (h *EnvironmentRegistryHandler) HandleFlows(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.handleListFlows(w, r)
	case http.MethodPost:
		var req contracts.CreateFlowRequest
		if st, code, err := decodeStrictJSON(r, &req); err != nil {
			writeProblem(w, r, st, code, err.Error())
			return
		}
		flow, err := h.svc.CreateFlow(r.Context(), req)
		if err != nil {
			writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
			return
		}
		writeEnvelope(w, r, http.StatusAccepted, flow)
	default:
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
	}
}

func (h *EnvironmentRegistryHandler) handleListFlows(w http.ResponseWriter, r *http.Request) {
	env := r.URL.Query().Get("env")
	page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("env="+env))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return
	}
	flows, err := h.svc.PageFlowsByEnv(r.Context(), env, page.LastID, page.Limit+1)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pageReq := middleware.FinalizeCursorPage(r, page, flows, func(f contracts.CrossEnvFlow) string { return f.ID })
	writeEnvelope(w, pageReq, http.StatusOK, paged)
}

func (h *EnvironmentRegistryHandler) HandleFlowByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, constants.EndpointFlowsPrefix)
	if r.Method == http.MethodGet {
		flow, err := h.svc.GetFlow(r.Context(), path)
		if err != nil {
			writeRegistryErr(w, r, err, http.StatusNotFound)
			return
		}
		writeEnvelope(w, r, http.StatusOK, flow)
		return
	}
	if r.Method != http.MethodPost {
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
		return
	}
	if strings.HasSuffix(path, constants.EndpointFlowApproveSuffix) {
		h.handleApproveFlow(w, r, strings.TrimSuffix(path, constants.EndpointFlowApproveSuffix))
		return
	}
	if strings.HasSuffix(path, constants.EndpointFlowRevokeSuffix) {
		flow, err := h.svc.RevokeFlow(r.Context(), strings.TrimSuffix(path, constants.EndpointFlowRevokeSuffix))
		if err != nil {
			writeRegistryErr(w, r, err, http.StatusNotFound)
			return
		}
		writeEnvelope(w, r, http.StatusOK, flow)
		return
	}
	writeProblem(w, r, http.StatusNotFound, constants.ErrCodeNotFound, "flow action not found")
}

func (h *EnvironmentRegistryHandler) handleApproveFlow(w http.ResponseWriter, r *http.Request, id string) {
	var req contracts.ApproveFlowRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if !bindPrincipalActor(w, r, &req.Approver) {
		return
	}
	flow, err := h.svc.ApproveFlow(r.Context(), id, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusNotFound)
		return
	}
	writeEnvelope(w, r, http.StatusOK, flow)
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
			writeRegistryErr(w, r, err, http.StatusNotFound)
			return
		}
		writeEnvelope(w, r, http.StatusOK, promo)
		return
	}
	middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
}

func (h *EnvironmentRegistryHandler) handleApprovePromotion(w http.ResponseWriter, r *http.Request, id string) {
	var req contracts.ApprovePromotionRequest
	if st, code, err := decodeStrictJSON(r, &req); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if !bindPrincipalActor(w, r, &req.Approver) {
		return
	}
	promo, err := h.svc.ApprovePromotion(r.Context(), id, req)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, promo)
}

func (h *EnvironmentRegistryHandler) handlePromotionRollout(w http.ResponseWriter, r *http.Request, id string) {
	var req contracts.RolloutTriggerRequest
	if r.Body != nil && r.ContentLength > 0 {
		if st, code, err := decodeStrictJSON(r, &req); err != nil {
			writeProblem(w, r, st, code, err.Error())
			return
		}
	}
	promo, err := h.svc.ExecutePromotionRollout(r.Context(), id, req.Failed)
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusUnprocessableEntity)
		return
	}
	writeEnvelope(w, r, http.StatusOK, promo)
}

func (h *EnvironmentRegistryHandler) HandlePreviewEdgeSettings(w http.ResponseWriter, r *http.Request) {
	subject := middleware.GetSubjectFromContext(r.Context())
	var out contracts.EdgeSettings
	var err error
	switch r.Method {
	case http.MethodGet:
		out, err = h.svc.PreviewEdgeSettings(r.Context(), subject.TenantID)
	case http.MethodPut:
		var in contracts.EdgeSettings
		if st, code, decodeErr := decodeStrictJSON(r, &in); decodeErr != nil {
			writeProblem(w, r, st, code, decodeErr.Error())
			return
		}
		out, err = h.svc.SavePreviewEdgeSettings(r.Context(), subject.TenantID, subject.ID, in)
	default:
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPut)
		return
	}
	if err != nil {
		writeRegistryErr(w, r, err, http.StatusInternalServerError)
		return
	}
	writeEnvelope(w, r, http.StatusOK, out)
}
