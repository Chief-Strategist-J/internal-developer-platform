/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING GCP CONNECTION HANDLER (V.3 role 02)

 1. Role:
    - Exposes PUT and GET for the tenant GCP connection; the tenant comes from the verified credential, never the body.
 2. Invariants:
    - The credential is accepted write-only and never appears in a response or log.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
)

func (h *SelfServiceProvisioningHandler) PutGCPConnection(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "self_service.gcp_connection.put", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		ctx = observability.WithTenantID(ctx, meta.TenantID)
		var req contracts.GCPConnectionRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		version, err := optionalIfMatch(r)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
			return err
		}
		conn, err := h.svc.PutGCPConnection(ctx, meta.TenantID, req, version)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, conn)
		return nil
	})
}

func (h *SelfServiceProvisioningHandler) GetGCPConnection(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "self_service.gcp_connection.get", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		ctx = observability.WithTenantID(ctx, meta.TenantID)
		conn, err := h.svc.GetGCPConnection(ctx, meta.TenantID)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusNotFound)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, conn)
		return nil
	})
}
