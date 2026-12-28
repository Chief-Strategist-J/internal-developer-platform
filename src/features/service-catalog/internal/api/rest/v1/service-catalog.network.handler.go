package restv1

import (
	"net/http"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/features/service-catalog/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

type NetworkDomainHandler struct {
	service *service.NetworkService
}

func NewNetworkDomainHandler(s *service.NetworkService) *NetworkDomainHandler {
	return &NetworkDomainHandler{service: s}
}

func domainKey(w http.ResponseWriter, r *http.Request) (ports.DomainKey, bool) {
	tenantID, ok := resolveDomainTenant(w, r)
	return ports.DomainKey{TenantID: tenantID, DomainID: r.PathValue("id")}, ok
}

func versioned(key ports.DomainKey, r *http.Request) service.VersionedDomain {
	return service.VersionedDomain{Key: key, IfMatch: r.Header.Get(constants.HeaderIfMatch)}
}

func recordRef(key ports.DomainKey, r *http.Request) service.RecordRef {
	return service.RecordRef{Key: key, RecordID: r.PathValue("recordId"), IfMatch: r.Header.Get(constants.HeaderIfMatch)}
}

func writeDomain(w http.ResponseWriter, r *http.Request, status int, d contracts.NetworkDomain, err error) {
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, status, d, d.Version)
}

func writeOperation(w http.ResponseWriter, r *http.Request, op contracts.DomainAsyncOperation, err error) {
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	middleware.SetOperationID(r.Context(), op.ID)
	w.Header().Set("Location", op.StatusURL)
	middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, op)
}

func (h *NetworkDomainHandler) List(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	if !ok {
		return
	}
	page, err := parseTracedPage(r, middleware.BuildFilterHash("domains"))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	items, err := h.service.List(r.Context(), key.TenantID, ports.PageQuery{Limit: page.Limit, LastID: page.LastID})
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, page, items, func(d contracts.NetworkDomain) string { return d.ID })
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
}

func (h *NetworkDomainHandler) Create(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	var req contracts.CreateNetworkDomainRequest
	if !ok || !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	d, err := h.service.Create(r.Context(), key.TenantID, req)
	if err == nil {
		w.Header().Set("Location", constants.EndpointNetDomains+"/"+d.ID)
	}
	writeDomain(w, r, http.StatusCreated, d, err)
}

func (h *NetworkDomainHandler) Get(w http.ResponseWriter, r *http.Request) {
	if key, ok := domainKey(w, r); ok {
		d, err := h.service.Get(r.Context(), key)
		writeDomain(w, r, http.StatusOK, d, err)
	}
}

func (h *NetworkDomainHandler) Update(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	var req contracts.UpdateNetworkDomainRequest
	if !ok || !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	d, err := h.service.Update(r.Context(), versioned(key, r), req)
	writeDomain(w, r, http.StatusOK, d, err)
}

func (h *NetworkDomainHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if key, ok := domainKey(w, r); ok {
		op, err := h.service.Delete(r.Context(), versioned(key, r))
		writeOperation(w, r, op, err)
	}
}

func (h *NetworkDomainHandler) Verify(w http.ResponseWriter, r *http.Request) {
	if key, ok := domainKey(w, r); ok {
		d, err := h.service.Verify(r.Context(), key)
		writeDomain(w, r, http.StatusOK, d, err)
	}
}

func (h *NetworkDomainHandler) ListRecords(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	if !ok {
		return
	}
	page, err := parseTracedPage(r, middleware.BuildFilterHash("records="+key.DomainID))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	items, err := h.service.ListRecords(r.Context(), key, ports.PageQuery{Limit: page.Limit, LastID: page.LastID})
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, page, items, func(rec contracts.DNSRecord) string { return rec.ID })
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
}

func (h *NetworkDomainHandler) CreateRecord(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	var req contracts.CreateDNSRecordRequest
	if !ok || !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	op, err := h.service.CreateRecord(r.Context(), key, req)
	writeOperation(w, r, op, err)
}

func (h *NetworkDomainHandler) UpdateRecord(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	var req contracts.UpdateDNSRecordRequest
	if !ok || !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	op, err := h.service.UpdateRecord(r.Context(), recordRef(key, r), req)
	writeOperation(w, r, op, err)
}

func (h *NetworkDomainHandler) DeleteRecord(w http.ResponseWriter, r *http.Request) {
	if key, ok := domainKey(w, r); ok {
		op, err := h.service.DeleteRecord(r.Context(), recordRef(key, r))
		writeOperation(w, r, op, err)
	}
}

func (h *NetworkDomainHandler) AttachGateway(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	var req contracts.AttachDomainGatewayRequest
	if !ok || !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	op, err := h.service.AttachGateway(r.Context(), key, req.GatewayID)
	writeOperation(w, r, op, err)
}

func (h *NetworkDomainHandler) DetachGateway(w http.ResponseWriter, r *http.Request) {
	if key, ok := domainKey(w, r); ok {
		op, err := h.service.DetachGateway(r.Context(), versioned(key, r))
		writeOperation(w, r, op, err)
	}
}

func (h *NetworkDomainHandler) CertificateStatus(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	if !ok {
		return
	}
	view, err := h.service.CertificateStatus(r.Context(), key)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, view)
}
