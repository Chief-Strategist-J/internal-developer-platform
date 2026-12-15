/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION HANDLER (V.3 role 15)

 1. Role:
    - Read endpoints (cluster, network, volumes, workloads, events, application footprint) and the
    namespace and claim create endpoints.
 2. Invariants:
    - Tenant is the verified principal's; a missing principal is 401. Responses carry an ETag, Cache-Control no-store,
    cursor pagination and Problem Details. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type ClusterInfoHandler struct {
	svc *service.ClusterInfoService
}

func NewClusterInfoHandler(svc *service.ClusterInfoService) *ClusterInfoHandler {
	return &ClusterInfoHandler{svc: svc}
}

func clusterTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenant, ok := middleware.PrincipalTenant(r)
	if !ok {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewUnauthorizedError("authenticated tenant principal is required"))
	}
	return tenant, ok
}

func writeRead(w http.ResponseWriter, r *http.Request, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewInternalError("response could not be encoded"))
		return
	}
	sum := sha256.Sum256(raw)
	etag := `"` + hex.EncodeToString(sum[:])[:contracts.ETagHexLen] + `"`
	w.Header().Set(constants.HeaderETag, etag)
	if r.Header.Get(contracts.HeaderIfNoneMatch) == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, data)
}

func serveScoped[T any](h *ClusterInfoHandler, w http.ResponseWriter, r *http.Request, load func(context.Context, string, string) (contracts.ListPage[T], error), id func(T) string) {
	_ = observability.WithSpan(r.Context(), "cluster_info.handler.list", func(ctx context.Context) error {
		tenant, ok := clusterTenant(w, r)
		if !ok {
			return nil
		}
		ns := r.URL.Query().Get(contracts.QueryNamespace)
		page, err := load(ctx, tenant, ns)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}
		writePage(w, r.WithContext(ctx), page, id, middleware.BuildFilterHash("namespace="+ns))
		return nil
	})
}

func writePage[T any](w http.ResponseWriter, r *http.Request, page contracts.ListPage[T], id func(T) string, filterHash string) {
	items, pageReq, err := middleware.PaginateSlice(r, page.Items, id, filterHash)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	writeRead(w, pageReq, contracts.ListPage[T]{Items: items, Truncated: page.Truncated, Partial: page.Partial})
}

func nsID[T any](ns, name func(T) string) func(T) string {
	return func(v T) string { return ns(v) + "/" + name(v) }
}

func (h *ClusterInfoHandler) Overview(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Overview(r.Context(), tenant, isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func isPlatformScope(r *http.Request) bool {
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil {
		return false
	}
	for _, p := range sub.Permissions {
		if p.Resource == authz.ResourceAll && p.Action == authz.ActionAll {
			return true
		}
	}
	return false
}

func (h *ClusterInfoHandler) Nodes(w http.ResponseWriter, r *http.Request) {
	if _, ok := clusterTenant(w, r); !ok {
		return
	}
	if !isPlatformScope(r) {
		agg, err := h.svc.NodeAggregate(r.Context())
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return
		}
		writeRead(w, r, agg)
		return
	}
	page, err := h.svc.Nodes(r.Context(), true)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(n contracts.NodeInfo) string { return n.Name }, middleware.BuildFilterHash("nodes"))
}

func (h *ClusterInfoHandler) StorageClasses(w http.ResponseWriter, r *http.Request) {
	if _, ok := clusterTenant(w, r); !ok {
		return
	}
	page, err := h.svc.StorageClasses(r.Context(), isPlatformScope(r))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(s contracts.StorageClassInfo) string { return s.Name }, middleware.BuildFilterHash("storage-classes"))
}

func (h *ClusterInfoHandler) ListNamespaces(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	page, err := h.svc.Namespaces(r.Context(), tenant)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writePage(w, r, page, func(n contracts.NamespaceInfo) string { return n.Name }, middleware.BuildFilterHash("namespaces"))
}

func (h *ClusterInfoHandler) Services(w http.ResponseWriter, r *http.Request) {
	serveScoped(h, w, r, h.svc.Services, nsID(func(s contracts.ServiceInfo) string { return s.Namespace }, func(s contracts.ServiceInfo) string { return s.Name }))
}

func (h *ClusterInfoHandler) Ingresses(w http.ResponseWriter, r *http.Request) {
	serveScoped(h, w, r, h.svc.Ingresses, nsID(func(s contracts.IngressInfo) string { return s.Namespace }, func(s contracts.IngressInfo) string { return s.Name }))
}

func (h *ClusterInfoHandler) Claims(w http.ResponseWriter, r *http.Request) {
	serveScoped(h, w, r, h.svc.Claims, nsID(func(s contracts.ClaimInfo) string { return s.Namespace }, func(s contracts.ClaimInfo) string { return s.Name }))
}

func (h *ClusterInfoHandler) PersistentVolumes(w http.ResponseWriter, r *http.Request) {
	serveScoped(h, w, r, h.svc.PersistentVolumes, func(v contracts.PersistentVolumeInfo) string { return v.Name })
}

func (h *ClusterInfoHandler) Pods(w http.ResponseWriter, r *http.Request) {
	serveScoped(h, w, r, h.svc.Pods, nsID(func(s contracts.PodInfo) string { return s.Namespace }, func(s contracts.PodInfo) string { return s.Name }))
}

func (h *ClusterInfoHandler) Autoscalers(w http.ResponseWriter, r *http.Request) {
	serveScoped(h, w, r, h.svc.Autoscalers, nsID(func(s contracts.AutoscalerInfo) string { return s.Namespace }, func(s contracts.AutoscalerInfo) string { return s.Name }))
}

func (h *ClusterInfoHandler) Events(w http.ResponseWriter, r *http.Request) {
	serveScoped(h, w, r, h.svc.Events, func(e contracts.EventInfo) string {
		return e.Namespace + "/" + e.ObjectKind + "/" + e.ObjectName + "/" + e.Reason
	})
}

func (h *ClusterInfoHandler) Workloads(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get(contracts.QueryKind)
	load := func(ctx context.Context, tenant, ns string) (contracts.ListPage[contracts.WorkloadInfo], error) {
		return h.svc.Workloads(ctx, tenant, contracts.ListQuery{Namespace: ns, Kind: kind})
	}
	serveScoped(h, w, r, load, func(v contracts.WorkloadInfo) string { return v.Namespace + "/" + v.Kind + "/" + v.Name })
}

func (h *ClusterInfoHandler) NetworkPolicies(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.NetworkPolicies(r.Context(), tenant, r.URL.Query().Get(contracts.QueryNamespace))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}

func (h *ClusterInfoHandler) Footprint(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	out, err := h.svc.Footprint(r.Context(), tenant, contracts.FootprintQuery{
		RunID: q.Get(contracts.QueryRunID), Service: q.Get(contracts.QueryService), Namespace: q.Get(contracts.QueryNamespace),
	})
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}
