/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG APP DOMAINS & SSL HANDLER (V.3 role 02)

 1. Role:
    - Exposes HTTP handlers for /api/v1/apps/{appId}/domains* and SSL endpoints.
 2. Invariants:
    - Zero inline comments below this header; every function <= 30 non-blank lines; <= 5 parameters.
*/
package restv1

import (
	"context"
	"net/http"
	"strings"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

func checkPrincipal(r *http.Request, bodyTenant string) error {
	return instrument.SpanWithDepth(r.Context(), catalogContracts.SpanSchemaPrefix+"principal", instrument.D2, func(context.Context) error {
		return middleware.VerifyPrincipalMatch(r, bodyTenant)
	})
}

func resolveDomainTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
	if err := checkPrincipal(r, ""); err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusForbidden)
		return "", false
	}
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || strings.TrimSpace(sub.TenantID) == "" {
		middleware.WriteDomainError(w, r, errors.NewUnauthorizedError("authenticated tenant context is required"), http.StatusUnauthorized)
		return "", false
	}
	return sub.TenantID, true
}

func decodeClosedDomainJSON[T any](w http.ResponseWriter, r *http.Request, dst *T) bool {
	var status int
	var code string
	var decodeErr error
	if err := instrument.SpanWithDepth(r.Context(), catalogContracts.SpanSchemaPrefix+"decode", instrument.D2, func(context.Context) error {
		status, code, decodeErr = middleware.DecodeStrictJSON(r, dst)
		return instrument.FromExternal(decodeErr)
	}); err != nil {
		w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
		middleware.WriteProblem(w, r, status, code, decodeErr.Error())
		return false
	}
	return true
}

func writeDomainErr(w http.ResponseWriter, r *http.Request, err error) {
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
}

func (h *ServiceCatalogHandler) ListAppDomains(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	env, status := strings.TrimSpace(q.Get("environment")), strings.TrimSpace(q.Get("status"))
	pageReq, err := parseTracedPage(r, middleware.BuildFilterHash("app="+r.PathValue("appId"), "env="+env, "s="+status))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	items, err := h.service.ListAppDomains(r.Context(), catalogContracts.DomainListFilter{
		TenantID: tenantID, AppID: r.PathValue("appId"), Environment: env, Status: status, LastID: pageReq.LastID, Limit: pageReq.Limit,
	})
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, func(d catalogContracts.AppDomain) string { return d.ID })
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, catalogContracts.AppDomainPage{Items: paged})
}

func (h *ServiceCatalogHandler) CreateAppDomain(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	var req catalogContracts.CreateDomainRequest
	if !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	dom, err := h.service.CreateAppDomain(r.Context(), tenantID, r.PathValue("appId"), req)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusCreated, dom, dom.Version)
}

func (h *ServiceCatalogHandler) UpdateAppDomain(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	var req catalogContracts.UpdateDomainRequest
	if !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	dom, err := h.service.UpdateAppDomain(r.Context(), catalogContracts.UpdateDomainInput{
		TenantID: tenantID, AppID: r.PathValue("appId"), DomainID: r.PathValue("domainId"),
		IfMatch: r.Header.Get(constants.HeaderIfMatch), Req: req,
	})
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, dom, dom.Version)
}

func (h *ServiceCatalogHandler) DeleteAppDomain(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	if err := h.service.DeleteAppDomain(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("domainId"), r.Header.Get(constants.HeaderIfMatch)); err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	w.WriteHeader(http.StatusNoContent)
}

func (h *ServiceCatalogHandler) VerifyAppDomain(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	dom, err := h.service.VerifyAppDomain(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("domainId"))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, dom, dom.Version)
}

func (h *ServiceCatalogHandler) IssueDomainCertificate(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	var req catalogContracts.IssueCertificateRequest
	if !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	op, err := h.service.IssueDomainCertificate(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("domainId"), req)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, op)
}

func (h *ServiceCatalogHandler) GetDomainCertificate(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	cert, err := h.service.GetDomainCertificate(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("domainId"))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, cert)
}

func (h *ServiceCatalogHandler) RenewDomainCertificate(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	var req catalogContracts.RenewCertificateRequest
	if r.ContentLength > 0 && !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	force := req.Force != nil && *req.Force
	op, err := h.service.RenewDomainCertificate(r.Context(), tenantID, r.PathValue("appId"), r.PathValue("domainId"), force)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, op)
}
