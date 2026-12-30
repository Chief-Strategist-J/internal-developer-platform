/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING REST HANDLER (V.3 role 02)

 1. Role:
    - Exposes GKE Cluster and Cloud Resource HTTP endpoints inside self-service-provisioning.
 2. Invariants:
    - Opens OTel child spans and enforces strict ACL decoding + envelope responses.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"slices"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/service"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

type SelfServiceProvisioningHandler struct {
	svc      *service.SelfServiceProvisioningService
	platform PlatformCluster
}

type PlatformCluster struct {
	IDs    []string
	Record func(context.Context) contracts.ClusterRecord
}

func (h *SelfServiceProvisioningHandler) SetPlatformCluster(c PlatformCluster) { h.platform = c }

func NewSelfServiceProvisioningHandler(svc *service.SelfServiceProvisioningService) *SelfServiceProvisioningHandler {
	return &SelfServiceProvisioningHandler{svc: svc}
}

func withTenantCtx(ctx context.Context, tenantID string) context.Context {
	ctx = observability.WithTenantID(ctx, tenantID)
	if tenantID != "" {
		return infradb.WithTenantScope(ctx, tenantID)
	}
	return ctx
}

func (h *SelfServiceProvisioningHandler) ProvisionCluster(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "self_service.cluster.provision", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		ctx = withTenantCtx(ctx, meta.TenantID)
		var spec contracts.ClusterSpec
		if status, code, err := middleware.DecodeStrictJSON(r, &spec); err != nil {
			observability.GetLogger().Warn(ctx, "invalid cluster provision payload",
				observability.String("error.type", code),
				observability.Int("http.status_code", status),
				observability.String("error", err.Error()),
			)
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		ctx = contracts.WithEventMeta(ctx, clusterEventMeta(r, meta))
		rec, err := h.svc.ProvisionCluster(ctx, spec)
		if err != nil {
			status, code := mapProvisionError(err)
			observability.GetLogger().Warn(ctx, "cluster provision rejected",
				observability.String("error.type", code),
				observability.Int("http.status_code", status),
				observability.String("error", err.Error()),
			)
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, rec)
		return nil
	})
}

func (h *SelfServiceProvisioningHandler) GetCluster(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "self_service.cluster.get", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		ctx = withTenantCtx(ctx, meta.TenantID)
		clusterID := r.URL.Query().Get("clusterId")
		if clusterID == "" {
			return h.listClusters(w, r, ctx, meta.TenantID)
		}
		rec, err := h.svc.GetCluster(ctx, clusterID)
		if err != nil {
			observability.GetLogger().Warn(ctx, "cluster not found", observability.String("error.type", constants.ErrCodeNotFound), observability.Int("http.status_code", http.StatusNotFound), observability.String("cluster_id", clusterID), observability.String("error", err.Error()))
			middleware.WriteProblem(w, r, http.StatusNotFound, constants.ErrCodeNotFound, err.Error())
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, rec)
		return nil
	})
}

func (h *SelfServiceProvisioningHandler) listClusters(w http.ResponseWriter, r *http.Request, ctx context.Context, tenantID string) error {
	clusters, listErr := h.svc.ListClusters(ctx, tenantID)
	if listErr != nil {
		middleware.WriteProblem(w, r, http.StatusInternalServerError, constants.ErrCodeInternalError, "failed to list provisioned clusters")
		return listErr
	}
	paged, pageReq, pErr := middleware.PaginateSlice(r.WithContext(ctx), h.clusterItems(r.WithContext(ctx), clusters), func(c contracts.ClusterListItem) string { return c.ID }, middleware.BuildFilterHash("tenantId="+tenantID))
	if pErr != nil {
		middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
		return pErr
	}
	middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
	return nil
}

func (h *SelfServiceProvisioningHandler) clusterItems(r *http.Request, registered []contracts.ClusterRecord) []contracts.ClusterListItem {
	records, own := registered, false
	if _, ok := middleware.PrincipalTenant(r); ok && h.platform.Record != nil {
		records, own = []contracts.ClusterRecord{h.platform.Record(r.Context())}, true
		for _, rec := range registered {
			if !slices.Contains(h.platform.IDs, rec.Spec.ClusterID) {
				records = append(records, rec)
			}
		}
	}
	items := make([]contracts.ClusterListItem, 0, len(records))
	for i, rec := range records {
		items = append(items, contracts.ClusterListItem{ClusterRecord: rec, ID: rec.Spec.ClusterID, Name: rec.Spec.ClusterID, Platform: own && i == 0})
	}
	return items
}

func (h *SelfServiceProvisioningHandler) ValidatePosture(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "self_service.cluster.validate_posture", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		ctx = withTenantCtx(ctx, meta.TenantID)
		clusterID := r.URL.Query().Get("clusterId")
		report, err := h.svc.ValidateClusterPosture(ctx, clusterID)
		if err != nil {
			observability.GetLogger().Warn(ctx, "cluster posture target not found",
				observability.String("error.type", constants.ErrCodeNotFound),
				observability.Int("http.status_code", http.StatusNotFound),
				observability.String("cluster_id", clusterID),
				observability.String("error", err.Error()),
			)
			middleware.WriteProblem(w, r, http.StatusNotFound, constants.ErrCodeNotFound, err.Error())
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, report)
		return nil
	})
}

func (h *SelfServiceProvisioningHandler) ProvisionResource(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "self_service.cloudresource.provision", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		ctx = withTenantCtx(ctx, meta.TenantID)
		var spec contracts.WorkloadIdentitySpec
		if status, code, err := middleware.DecodeStrictJSON(r, &spec); err != nil {
			observability.GetLogger().Warn(ctx, "invalid cloud resource payload",
				observability.String("error.type", code),
				observability.Int("http.status_code", status),
				observability.String("error", err.Error()),
			)
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		res, err := h.svc.ProvisionWorkloadIdentity(ctx, spec)
		if err != nil {
			status, code := mapProvisionError(err)
			observability.GetLogger().Warn(ctx, "cloud resource provision rejected",
				observability.String("error.type", code),
				observability.Int("http.status_code", status),
				observability.String("error", err.Error()),
			)
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, res)
		return nil
	})
}

func (h *SelfServiceProvisioningHandler) ReconcileLedger(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "self_service.cloudresource.reconcile", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		ctx = withTenantCtx(ctx, meta.TenantID)
		var req contracts.ReconcileLedgerRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			observability.GetLogger().Warn(ctx, "invalid reconcile ledger payload",
				observability.String("error.type", code),
				observability.Int("http.status_code", status),
				observability.String("error", err.Error()),
			)
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		report, err := h.svc.ReconcileLedger(ctx, req.ActiveWorkloadIDs)
		if err != nil {
			observability.GetLogger().Error(ctx, "reconcile ledger failed",
				observability.String("error.type", constants.ErrCodeInternalError),
				observability.Int("http.status_code", http.StatusInternalServerError),
				observability.String("error", err.Error()),
			)
			middleware.WriteProblem(w, r, http.StatusInternalServerError, constants.ErrCodeInternalError, err.Error())
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, report)
		return nil
	})
}

func mapProvisionError(err error) (int, string) {
	if errors.IsConflictError(err) {
		return http.StatusConflict, constants.ErrCodeConflict
	}
	if errors.IsDownstreamUnavailableError(err) {
		return http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable
	}
	return http.StatusBadRequest, constants.ErrCodeValidationFailed
}

func clusterEventMeta(r *http.Request, meta utils.IngressMetadata) contracts.EventMeta {
	out := contracts.EventMeta{
		TenantID: meta.TenantID, TraceID: meta.TraceID, RequestID: meta.RequestID,
		CorrelationID: meta.CorrelationID, CausationID: meta.CausationID,
	}
	if sub := middleware.GetSubjectFromContext(r.Context()); sub != nil {
		out.ActorID = sub.ID
		if out.TenantID == "" {
			out.TenantID = sub.TenantID
		}
	}
	return out
}
