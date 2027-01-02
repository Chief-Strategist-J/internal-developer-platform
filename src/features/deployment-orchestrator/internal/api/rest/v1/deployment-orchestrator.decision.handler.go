/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DECISION RECORD HANDLERS AND ROUTES (V.3 role 07)

 1. Role:
    - Parse, call the service, map the envelope; vote and adopt require If-Match of the record.
 2. Invariants:
    - No business rules; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type DecisionRecordHandler struct {
	svc *service.DecisionRecordService
}

func NewDecisionRecordHandler(svc *service.DecisionRecordService) *DecisionRecordHandler {
	return &DecisionRecordHandler{svc: svc}
}

func (h *DecisionRecordHandler) list(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("decision-records"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.List(r.Context(), tenantID, actorID, pageReq.LastID, pageReq.Limit)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(d contracts.DecisionRecord) string { return d.ID })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.DecisionRecord]{Items: paged})
}

func (h *DecisionRecordHandler) members(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	pageReq, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("decision-record-members"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.svc.ListMembers(r.Context(), tenantID, pageReq.LastID, pageReq.Limit+1)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(m contracts.Member) string { return m.Cursor })
	respondJSON(w, pagedReq, http.StatusOK, contracts.ListPage[contracts.Member]{Items: paged})
}

func (h *DecisionRecordHandler) get(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return
	}
	rec, err := h.svc.Get(r.Context(), tenantID, actorID, r.PathValue("id"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusOK, rec, rec.Version)
}

func (h *DecisionRecordHandler) create(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	var req contracts.CreateDecisionRecordRequest
	if !ok || !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	rec, err := h.svc.Create(r.Context(), tenantID, actorID, req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	w.Header().Set("Location", constants.EndpointDecisionRecords+"/"+rec.ID)
	respondVersionedJSON(w, r, http.StatusCreated, rec, rec.Version)
}

func (h *DecisionRecordHandler) matched(w http.ResponseWriter, r *http.Request) (contracts.DecisionRecord, string, bool) {
	tenantID, actorID, ok := resolvePrincipalIdentity(w, r)
	if !ok {
		return contracts.DecisionRecord{}, "", false
	}
	rec, err := h.svc.Get(r.Context(), tenantID, actorID, r.PathValue("id"))
	if err != nil {
		writeDomainError(w, r, err)
		return rec, "", false
	}
	return rec, actorID, middleware.RequireIfMatch(w, r, rec.Version)
}

func (h *DecisionRecordHandler) vote(w http.ResponseWriter, r *http.Request) {
	var req contracts.CastVoteRequest
	rec, actorID, ok := h.matched(w, r)
	if !ok || !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	out, err := h.svc.Vote(r.Context(), rec, actorID, req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusOK, out, out.Version)
}

func (h *DecisionRecordHandler) adopt(w http.ResponseWriter, r *http.Request) {
	var req contracts.AdoptDecisionRequest
	rec, actorID, ok := h.matched(w, r)
	if !ok || !decodeStrictClosedJSON(w, r, &req) {
		return
	}
	out, err := h.svc.Adopt(r.Context(), rec, actorID, req)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	respondVersionedJSON(w, r, http.StatusOK, out, out.Version)
}

func (r *DeploymentOrchestratorRouter) WithDecisions(h *DecisionRecordHandler) *DeploymentOrchestratorRouter {
	r.decisions = h
	return r
}

func (r *DeploymentOrchestratorRouter) registerDecisionRoutes(mux *http.ServeMux) {
	if r.decisions == nil {
		return
	}
	h, span := r.decisions, func(name string, fn http.HandlerFunc) http.HandlerFunc {
		return instrument.TracedHandler(contracts.SpanHandlerPrefix+name+".handler", fn)
	}
	mux.HandleFunc(constants.EndpointDecisionRecords, r.readWriteHandler(constants.EndpointDecisionRecords, span("list_decision_records", h.list), span("create_decision_record", h.create)))
	mux.HandleFunc(constants.EndpointDecisionRecordByID, onlyGet(r.guard(authz.ActionRead, span("get_decision_record", h.get))))
	mux.HandleFunc(constants.EndpointDecisionRecordMembers, onlyGet(r.guard(authz.ActionRead, span("list_decision_record_members", h.members))))
	mux.HandleFunc(constants.EndpointDecisionRecordVotes, allowMethod(http.MethodPost, r.guard(authz.ActionRead, r.wrapRoute(constants.EndpointDecisionRecordVotes, span("vote_decision_record", h.vote)))))
	mux.HandleFunc(constants.EndpointDecisionRecordAdopt, allowMethod(http.MethodPost, r.guard(authz.ActionExecute, r.wrapRoute(constants.EndpointDecisionRecordAdopt, span("adopt_decision_record", h.adopt)))))
}
