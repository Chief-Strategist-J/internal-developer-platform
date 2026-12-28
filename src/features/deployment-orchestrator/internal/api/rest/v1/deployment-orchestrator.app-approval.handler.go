/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION DEPLOYMENT APPROVAL HANDLERS (V.3 role 07)

 1. Role:
    - Parse, call the service, map the envelope; approve and reject require If-Match of the pending deployment.
 2. Invariants:
    - No business rules; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
)

func (h *DeploymentOrchestratorHandler) HandleListDeploymentApprovals(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("approvals"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListAwaitingApproval(r.Context(), tenantID, pageReq.LastID, pageReq.Limit)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(d contracts.ApplicationDeployment) string { return d.ID })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.ApplicationDeployment]{Items: paged})
}

func (h *DeploymentOrchestratorHandler) HandleApproveAppDeployment(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, contracts.ApprovalDecision{Approve: true})
}

func (h *DeploymentOrchestratorHandler) HandleRejectAppDeployment(w http.ResponseWriter, r *http.Request) {
	var req contracts.RejectDeploymentRequest
	if !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	h.decide(w, r, contracts.ApprovalDecision{Reason: req.Reason})
}

func (h *DeploymentOrchestratorHandler) decide(w http.ResponseWriter, r *http.Request, decision contracts.ApprovalDecision) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	dep, err := h.svc.GetAppDeployment(r.Context(), tenantID, r.PathValue("id"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if !middleware.RequireIfMatch(w, r, dep.Version) {
		return
	}
	decision.ActorID, decision.PlatformAdmin = actorID, middleware.IsPlatformPrincipal(r)
	out, err := h.svc.DecideAppDeployment(r.Context(), dep, decision)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondJSON(w, r, http.StatusOK, out)
}
