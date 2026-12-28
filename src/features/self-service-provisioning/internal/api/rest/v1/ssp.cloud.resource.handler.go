/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD RESOURCE & CLUSTER INFRA REST HANDLER (SSP-10)

 1. Role:
    - Handles cloud resource inventory, relationship/history/tag/metrics/terraform inspection,
    async operations, and cluster infrastructure link endpoints under self-service-provisioning.
 2. Invariants:
    - Tenant and actor come strictly from verified principal context; strict JSON & pagination enforced.
    - Functions <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package restv1

import (
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/errors"
)

type SSPCloudHandler struct {
	svc    *service.CloudDiscoveryService
	opPref string
}

func NewSSPCloudHandler(svc *service.CloudDiscoveryService, opPrefix string) *SSPCloudHandler {
	return &SSPCloudHandler{svc: svc, opPref: opPrefix}
}

func sspPrincipal(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		middleware.WriteError(w, r, err)
		return "", "", false
	}
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || sub.TenantID == "" {
		middleware.WriteError(w, r, errors.NewUnauthorizedError("a verified tenant principal is required"))
		return "", "", false
	}
	return sub.TenantID, sub.ID, true
}

func sspPaged[T any](w http.ResponseWriter, r *http.Request, items []T, idFn func(T) string, filterHash string) {
	paged, wrapped, err := middleware.PaginateSlice(r, items, idFn, filterHash)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, wrapped, http.StatusOK, contracts.CloudListEnvelope[T]{Items: paged})
}

func sspAcceptedOperation(w http.ResponseWriter, r *http.Request, opPref string, op contracts.CloudOperation, err error) {
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	if opPref != "" {
		w.Header().Set("Location", opPref+op.OperationID)
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, op)
}

func (h *SSPCloudHandler) HandleListCloudResources(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := contracts.CloudResourceFilter{
		Provider: q.Get("provider"), Region: q.Get("region"), ResourceType: q.Get("resourceType"),
		Environment: q.Get("environment"), Status: q.Get("status"),
	}
	items, err := h.svc.ListCloudResources(r.Context(), tenantID, f)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	hash := middleware.BuildFilterHash(f.Provider, f.Region, f.ResourceType, f.Environment, f.Status)
	sspPaged(w, r, items, func(it contracts.CloudResource) string { return it.ResourceID }, hash)
}

func (h *SSPCloudHandler) HandleGetCloudResource(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	res, err := h.svc.GetCloudResource(r.Context(), tenantID, r.PathValue("id"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, res, res.Version)
}

func optionalIfMatch(r *http.Request) (int64, error) {
	if r.Header.Get("If-Match") == "" {
		return 0, nil
	}
	return ifMatchVersion(r)
}

func ifMatchVersion(r *http.Request) (int64, error) {
	raw := strings.Trim(strings.TrimSpace(r.Header.Get("If-Match")), `"`)
	if raw == "" {
		return 0, errors.NewPreconditionRequiredError("If-Match header is required")
	}
	version, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || version <= 0 {
		return 0, errors.NewPreconditionFailedError("If-Match must be the resource version")
	}
	return version, nil
}

func (h *SSPCloudHandler) HandleDeleteCloudResource(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	version, err := ifMatchVersion(r)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	if err := h.svc.DeleteCloudResource(r.Context(), tenantID, r.PathValue("id"), version); err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *SSPCloudHandler) HandleListRelationships(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	rid := r.PathValue("resourceId")
	items, err := h.svc.ListRelationships(r.Context(), tenantID, rid)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.ResourceRelationship) string { return it.RelationID }, middleware.BuildFilterHash(rid))
}

func (h *SSPCloudHandler) HandleListHistory(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	rid := r.PathValue("resourceId")
	items, err := h.svc.ListHistory(r.Context(), tenantID, rid)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.ResourceHistoryEntry) string { return it.EntryID }, middleware.BuildFilterHash(rid))
}

func (h *SSPCloudHandler) HandleGetTags(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	res, err := h.svc.GetTags(r.Context(), tenantID, r.PathValue("resourceId"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, res)
}

func (h *SSPCloudHandler) HandleGetMetrics(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	res, err := h.svc.GetMetrics(r.Context(), tenantID, r.PathValue("resourceId"), r.URL.Query().Get("window"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, res)
}

func (h *SSPCloudHandler) HandleGetTerraform(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	res, err := h.svc.GetTerraformLink(r.Context(), tenantID, r.PathValue("resourceId"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, res)
}

func (h *SSPCloudHandler) HandleRefreshResource(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	op, err := h.svc.RefreshResource(r.Context(), tenantID, actorID, r.PathValue("resourceId"))
	sspAcceptedOperation(w, r, h.opPref, op, err)
}

func (h *SSPCloudHandler) HandleGetOperation(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	op, err := h.svc.GetOperation(r.Context(), tenantID, r.PathValue("operationId"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, op)
}

func (h *SSPCloudHandler) HandleRegisterClusterFromInfra(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	var req contracts.RegisterClusterFromInfrastructureRequest
	if status, code, dErr := middleware.DecodeStrictJSON(r, &req); dErr != nil {
		middleware.WriteProblem(w, r, status, code, dErr.Error())
		return
	}
	link, err := h.svc.RegisterClusterFromInfra(r.Context(), tenantID, actorID, req)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, link)
}

func (h *SSPCloudHandler) HandleGetClusterInfra(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	link, err := h.svc.GetClusterInfra(r.Context(), tenantID, r.PathValue("clusterId"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, link)
}

func (h *SSPCloudHandler) HandleReconnectCluster(w http.ResponseWriter, r *http.Request) {
	tenantID, actorID, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	op, err := h.svc.ReconnectCluster(r.Context(), tenantID, actorID, r.PathValue("clusterId"))
	sspAcceptedOperation(w, r, h.opPref, op, err)
}

func (h *SSPCloudHandler) HandleGetClusterConnStatus(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	st, err := h.svc.GetClusterConnectionStatus(r.Context(), tenantID, r.PathValue("clusterId"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, st)
}
