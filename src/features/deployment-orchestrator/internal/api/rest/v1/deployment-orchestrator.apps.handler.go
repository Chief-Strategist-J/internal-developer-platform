/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APPS, BUILDS & DEPLOYMENTS REST HANDLER (V.3 role 02)

 1. Role:
    - Handles HTTP requests for /api/v1/apps*, /api/v1/builds*, and /api/v1/deployments/{id}/*.
 2. Invariants:
    - Tenant & actor extracted from verified principal; closed JSON decoding; cursor pagination with 400 on limit > max.
    - Zero inline comments below this header; every function <= 30 non-blank lines; <= 5 parameters.
*/
package restv1

import (
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

func resolvePrincipalIdentity(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		writeDomainError(w, r, err)
		return "", "", false
	}
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.TenantID) == "" {
		writeDomainError(w, r, errors.NewUnauthorizedError("authenticated tenant context is required"))
		return "", "", false
	}
	return sub.TenantID, sub.ID, true
}

func decodeStrictClosedJSON[T any](w http.ResponseWriter, r *http.Request, dst *T) bool {
	if status, code, err := middleware.DecodeStrictJSON(r, dst); err != nil {
		setSpanHeader(w, r.Context())
		writeDecodeProblem(w, r, status, code, err)
		return false
	}
	return true
}

func respondJSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	setSpanHeader(w, r.Context())
	middleware.WriteSuccessEnvelope(w, r, status, data)
}

func respondVersionedJSON(w http.ResponseWriter, r *http.Request, status int, data any, ver int64) {
	setSpanHeader(w, r.Context())
	middleware.WriteVersionedSuccessEnvelope(w, r, status, data, ver)
}

func (h *DeploymentOrchestratorHandler) HandleRegisterApplication(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	var req contracts.RegisterApplicationRequest
	if !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	out, err := h.svc.RegisterApplication(r.Context(), tenantID, actorID, req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusCreated, out, out.Version)
}

func (h *DeploymentOrchestratorHandler) HandleListApplications(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	status, owner := strings.TrimSpace(q.Get("status")), strings.TrimSpace(q.Get("ownerTeam"))
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("status="+status, "owner="+owner))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListApplications(r.Context(), contracts.AppListFilter{
		TenantID: tenantID, Status: status, OwnerTeam: owner, LastID: pageReq.LastID, Limit: pageReq.Limit,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(x contracts.Application) string { return x.ID })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.Application]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleGetApplication(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	app, err := h.svc.GetApplication(r.Context(), tenantID, r.PathValue("appId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusOK, app, app.Version)
}

func (h *DeploymentOrchestratorHandler) HandleUpdateApplication(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	var req contracts.UpdateApplicationRequest
	if !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	out, err := h.svc.UpdateApplication(r.Context(), tenantID, r.PathValue("appId"), r.Header.Get(constants.HeaderIfMatch), req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusOK, out, out.Version)
}

func (h *DeploymentOrchestratorHandler) HandleDeleteApplication(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	op, err := h.svc.DeleteApplication(r.Context(), tenantID, r.PathValue("appId"), r.URL.Query().Get("confirmName"), r.Header.Get(constants.HeaderIfMatch))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusAccepted, op)
}

func (h *DeploymentOrchestratorHandler) HandleGetApplicationOverview(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	ov, err := h.svc.GetApplicationOverview(r.Context(), tenantID, r.PathValue("appId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusOK, ov)
}

func (h *DeploymentOrchestratorHandler) HandleListApplicationActivity(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	actType, env := strings.TrimSpace(q.Get("type")), strings.TrimSpace(q.Get("environment"))
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("t="+actType, "e="+env))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListApplicationActivity(r.Context(), contracts.AppActivityFilter{
		TenantID: tenantID, AppID: r.PathValue("appId"), ActType: actType, Env: env, Limit: pageReq.Limit, LastID: pageReq.LastID,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(x contracts.ApplicationActivityEntry) string { return x.ID })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.ApplicationActivityEntry]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleGetApplicationConfiguration(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetApplicationConfiguration(r.Context(), tenantID, r.PathValue("appId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusOK, out)
}

func (h *DeploymentOrchestratorHandler) HandleGetApplicationStorage(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetApplicationStorage(r.Context(), tenantID, r.PathValue("appId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusOK, out)
}

func (h *DeploymentOrchestratorHandler) HandleListAppEnvironments(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("app="+r.PathValue("appId")))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListAppEnvironments(r.Context(), tenantID, r.PathValue("appId"), pageReq.Limit, pageReq.LastID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(x contracts.AppEnvironment) string { return x.Name })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.AppEnvironment]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleCreateAppEnvironment(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	var req contracts.CreateAppEnvironmentRequest
	if !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	out, err := h.svc.CreateAppEnvironment(r.Context(), tenantID, r.PathValue("appId"), req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusCreated, out, out.Version)
}

func (h *DeploymentOrchestratorHandler) HandleTriggerAppBuild(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	var req contracts.TriggerBuildRequest
	if !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	out, err := h.svc.TriggerAppBuild(r.Context(), tenantID, r.PathValue("appId"), actorID, req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusAccepted, out, out.Version)
}

func (h *DeploymentOrchestratorHandler) HandleListAppBuilds(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("status="+status))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListAppBuilds(r.Context(), contracts.BuildListFilter{
		TenantID: tenantID, AppID: r.PathValue("appId"), Status: status, LastID: pageReq.LastID, Limit: pageReq.Limit,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(x contracts.Build) string { return x.ID })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.Build]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleGetBuild(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetBuild(r.Context(), tenantID, r.PathValue("buildId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusOK, out, out.Version)
}

func (h *DeploymentOrchestratorHandler) HandleGetBuildLogs(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	stage := strings.TrimSpace(r.URL.Query().Get("stage"))
	afterSeq, err := parseAfterSeq(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("stage="+stage))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	lines, err := h.svc.ListBuildLogs(r.Context(), contracts.ResourceLogFilter{
		TenantID: tenantID, ResID: r.PathValue("buildId"), Stage: stage, AfterSeq: logPosition(pageReq, afterSeq), Limit: pageReq.Limit + 1,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondLogResult(w, r, pageReq, lines)
}

func parseAfterSeq(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("afterSequence"))
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, errors.NewValidationError("afterSequence must be a non-negative integer").AtQuery("afterSequence")
	}
	return v, nil
}

func logPosition(pageReq middleware.PageRequest, afterSeq int64) int64 {
	if cursor, err := strconv.ParseInt(pageReq.LastID, 10, 64); err == nil && cursor > afterSeq {
		return cursor
	}
	return afterSeq
}

func respondLogResult(w http.ResponseWriter, r *http.Request, pageReq middleware.PageRequest, lines []contracts.LogLine) {
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, lines, func(l contracts.LogLine) string { return strconv.FormatInt(l.Sequence, 10) })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.LogLine]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleCancelBuild(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	op, err := h.svc.CancelBuild(r.Context(), tenantID, r.PathValue("buildId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusAccepted, op)
}

func (h *DeploymentOrchestratorHandler) HandleRetryBuild(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	out, err := h.svc.RetryBuild(r.Context(), tenantID, r.PathValue("buildId"), actorID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusAccepted, out, out.Version)
}

func (h *DeploymentOrchestratorHandler) HandleListBuildArtifacts(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("b="+r.PathValue("buildId")))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListBuildArtifacts(r.Context(), tenantID, r.PathValue("buildId"), pageReq.LastID, pageReq.Limit)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(a contracts.BuildArtifact) string { return a.ID })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.BuildArtifact]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleCreateAppDeployment(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	var req contracts.CreateDeploymentRequest
	if !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	op, err := h.svc.CreateAppDeployment(r.Context(), tenantID, r.PathValue("appId"), actorID, req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusAccepted, op)
}

func (h *DeploymentOrchestratorHandler) HandleListAppDeployments(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	env, status := strings.TrimSpace(q.Get("environment")), strings.TrimSpace(q.Get("status"))
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("env="+env, "status="+status))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListAppDeployments(r.Context(), contracts.AppDeployFilter{
		TenantID: tenantID, AppID: r.PathValue("appId"), Environment: env, Status: status, LastID: pageReq.LastID, Limit: pageReq.Limit,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(d contracts.ApplicationDeployment) string { return d.ID })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.ApplicationDeployment]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleGetDeploymentStatus(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetDeploymentStatus(r.Context(), tenantID, r.PathValue("id"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusOK, out)
}

func (h *DeploymentOrchestratorHandler) HandleGetDeploymentLogs(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	afterSeq, err := parseAfterSeq(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("dep="+r.PathValue("id")))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	lines, err := h.svc.ListDeploymentLogs(r.Context(), tenantID, r.PathValue("id"), logPosition(pageReq, afterSeq), pageReq.Limit+1)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondLogResult(w, r, pageReq, lines)
}

func (h *DeploymentOrchestratorHandler) HandleListDeploymentEvents(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("dep="+r.PathValue("id")))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	after, _ := strconv.ParseInt(pageReq.LastID, 10, 64)
	items, err := h.svc.ListDeploymentEvents(r.Context(), tenantID, r.PathValue("id"), after, pageReq.Limit)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(e contracts.DeploymentEvent) string { return strconv.FormatInt(e.Sequence, 10) })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.DeploymentEvent]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleGetDeploymentDiff(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	diff, err := h.svc.GetDeploymentDiff(r.Context(), tenantID, r.PathValue("id"), r.URL.Query().Get("against"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusOK, diff)
}

func (h *DeploymentOrchestratorHandler) HandleCancelAppDeployment(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	op, err := h.svc.CancelAppDeployment(r.Context(), tenantID, r.PathValue("id"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusAccepted, op)
}
