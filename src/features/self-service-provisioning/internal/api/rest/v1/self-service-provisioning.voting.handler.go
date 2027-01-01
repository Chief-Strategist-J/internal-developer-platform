/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PRIORITY VOTING HANDLER

 1. Role:
    - Lists and creates rounds, places and takes back votes; tenant and voter come from the verified principal.
 2. Invariants:
    - Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
)

type VotingHandler struct {
	svc *service.VotingService
}

func NewVotingHandler(svc *service.VotingService) *VotingHandler {
	return &VotingHandler{svc: svc}
}

func (h *VotingHandler) List(w http.ResponseWriter, r *http.Request) {
	tenantID, voterID, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.List(r.Context(), tenantID, voterID)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.VotingRound) string { return it.ID }, middleware.BuildFilterHash())
}

func (h *VotingHandler) Create(w http.ResponseWriter, r *http.Request) {
	tenantID, userID, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	var req contracts.VotingRoundRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	out, err := h.svc.Create(r.Context(), tenantID, userID, req)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, out)
}

func (h *VotingHandler) Cast(w http.ResponseWriter, r *http.Request) {
	h.changeVote(w, r, 1)
}

func (h *VotingHandler) TakeBack(w http.ResponseWriter, r *http.Request) {
	h.changeVote(w, r, -1)
}

func (h *VotingHandler) changeVote(w http.ResponseWriter, r *http.Request, delta int) {
	tenantID, voterID, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	ref := contracts.VoteRef{TenantID: tenantID, VoterID: voterID, RoundID: r.PathValue("roundId"), ItemID: r.PathValue("itemId")}
	out, err := h.svc.ChangeVote(r.Context(), ref, delta)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}
