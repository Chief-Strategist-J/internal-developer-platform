/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR COMPOSE REST HANDLER (V.3 role 02)

 1. Role:
    - Exposes HTTP handlers for /api/v1/compose/projects* CRUD and lifecycle actions.
 2. Invariants:
    - Zero inline comments below this header; every function <= 30 non-blank lines; <= 5 parameters.
*/
package restv1

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/errors"
)

func (h *DeploymentOrchestratorHandler) HandleCreateComposeProject(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	var req contracts.CreateComposeProjectRequest
	if !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	out, err := h.svc.CreateComposeProject(r.Context(), tenantID, req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusCreated, rules.RedactComposeProject(out), out.Version)
}

func (h *DeploymentOrchestratorHandler) HandleListComposeProjects(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	hostID, appID, status := strings.TrimSpace(q.Get("hostId")), strings.TrimSpace(q.Get("appId")), strings.TrimSpace(q.Get("status"))
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("h="+hostID, "a="+appID, "s="+status))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListComposeProjects(r.Context(), contracts.ComposeListFilter{
		TenantID: tenantID, HostID: hostID, AppID: appID, Status: status, LastID: pageReq.LastID, Limit: pageReq.Limit,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	for i := range items {
		items[i] = rules.RedactComposeProject(items[i])
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(x contracts.ComposeProject) string { return x.ID })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.ComposeProject]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleGetComposeProject(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetComposeProject(r.Context(), tenantID, r.PathValue("projectId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusOK, rules.RedactComposeProject(out), out.Version)
}

func (h *DeploymentOrchestratorHandler) HandleDeployComposeProject(w http.ResponseWriter, r *http.Request) {
	runComposeAction(h, w, r, "deploy", func(req *contracts.ComposeDeployRequest) []string { return req.Services })
}

func (h *DeploymentOrchestratorHandler) HandleComposeProjectUp(w http.ResponseWriter, r *http.Request) {
	runComposeAction(h, w, r, "up", func(req *contracts.ComposeUpRequest) []string { return req.Services })
}

func (h *DeploymentOrchestratorHandler) HandleComposeProjectDown(w http.ResponseWriter, r *http.Request) {
	runComposeAction(h, w, r, "down", func(_ *contracts.ComposeDownRequest) []string { return nil })
}

func (h *DeploymentOrchestratorHandler) HandleRestartComposeProject(w http.ResponseWriter, r *http.Request) {
	runComposeAction(h, w, r, "restart", func(req *contracts.ComposeRestartRequest) []string { return req.Services })
}

func runComposeAction[T any](h *DeploymentOrchestratorHandler, w http.ResponseWriter, r *http.Request, action string, svcs func(*T) []string) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	var dst T
	if r.ContentLength > 0 && !decodeStrictClosedJSON(w, r, &dst) {
		return
	}
	op, err := h.svc.ExecuteComposeAction(r.Context(), tenantID, r.PathValue("projectId"), action, svcs(&dst))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusAccepted, op)
}

func (h *DeploymentOrchestratorHandler) HandleValidateComposeProject(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	res, err := h.svc.ValidateComposeProject(r.Context(), tenantID, r.PathValue("projectId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusOK, res)
}

func (h *DeploymentOrchestratorHandler) HandleListComposeServices(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("cmp="+r.PathValue("projectId")))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListComposeServices(r.Context(), tenantID, r.PathValue("projectId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq, pErr := middleware.PaginateSlice(r, items, func(x contracts.ComposeService) string { return x.Name }, pageReq.FilterHash)
	if pErr != nil {
		writeDomainError(w, r, pErr)
		return
	}
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.ComposeService]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleGetComposeProjectLogs(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	svcFilter := strings.TrimSpace(r.URL.Query().Get("service"))
	tail, err := parseTailParam(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("svc="+svcFilter))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	lines, err := h.svc.ListComposeLogs(r.Context(), tenantID, r.PathValue("projectId"), svcFilter, tail)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	after := logPosition(pageReq, 0)
	respondLogResult(w, r, pageReq, slices.DeleteFunc(lines, func(l contracts.LogLine) bool { return l.Sequence <= after }))
}

func parseTailParam(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("tail"))
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return 0, errors.NewValidationError("tail must be a positive integer").AtQuery("tail")
	}
	return v, nil
}

func (h *DeploymentOrchestratorHandler) HandleGetComposeProjectConfig(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	cfg, err := h.svc.GetComposeConfig(r.Context(), tenantID, r.PathValue("projectId"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusOK, cfg)
}
