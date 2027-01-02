/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT CHOICE LIST HANDLER

 1. Role:
    - Lists and replaces tenant choice lists; the tenant comes from the verified principal.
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

type ChoiceListHandler struct {
	svc *service.ChoiceListService
}

func NewChoiceListHandler(svc *service.ChoiceListService) *ChoiceListHandler {
	return &ChoiceListHandler{svc: svc}
}

func (h *ChoiceListHandler) List(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.List(r.Context(), tenantID)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.ChoiceList) string { return it.Key }, middleware.BuildFilterHash())
}

func (h *ChoiceListHandler) Put(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	var req contracts.ChoiceListRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	version, err := optionalIfMatch(r)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	out, err := h.svc.Put(r.Context(), tenantID, contracts.ChoiceList{Key: r.PathValue("key"), Values: req.Values, Version: version})
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}
