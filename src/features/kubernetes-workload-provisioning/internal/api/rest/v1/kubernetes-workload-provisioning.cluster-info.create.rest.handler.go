/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION CREATE HANDLERS (V.3 role 15)

 1. Role:
    - POST namespace and POST persistent volume claim; ?dryRun=true validates and dry-runs without applying.
 2. Invariants:
    - Closed JSON schema; Idempotency-Key is enforced by the router; the tenant is never read from the body.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
)

func clusterActor(r *http.Request, tenant string) service.CreateActor {
	actor := service.CreateActor{TenantID: tenant, DryRun: r.URL.Query().Get(contracts.QueryDryRun) == "true"}
	if sub := middleware.GetSubjectFromContext(r.Context()); sub != nil {
		actor.ActorID = sub.ID
	}
	return actor
}

func createStatus(result contracts.CreateResult) int {
	if result.Created {
		return http.StatusCreated
	}
	return http.StatusOK
}

func (h *ClusterInfoHandler) CreateNamespace(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "cluster_info.handler.create_namespace", func(ctx context.Context) error {
		tenant, ok := clusterTenant(w, r)
		if !ok {
			return nil
		}
		var req contracts.CreateNamespaceRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		result, err := h.svc.CreateNamespace(ctx, clusterActor(r, tenant), req)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, createStatus(result), result)
		return nil
	})
}

func (h *ClusterInfoHandler) CreateClaim(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "cluster_info.handler.create_claim", func(ctx context.Context) error {
		tenant, ok := clusterTenant(w, r)
		if !ok {
			return nil
		}
		var req contracts.CreateClaimRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		result, err := h.svc.CreateClaim(ctx, clusterActor(r, tenant), req)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, createStatus(result), result)
		return nil
	})
}
