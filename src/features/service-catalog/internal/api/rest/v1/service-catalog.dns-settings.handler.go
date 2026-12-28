package restv1

import (
	"net/http"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/domain/rules"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

func (h *NetworkDomainHandler) GetDNSSettings(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	if !ok {
		return
	}
	out, err := h.service.DNSSettings(r.Context(), key.TenantID)
	writeSettings(w, r, out, err)
}

func (h *NetworkDomainHandler) PutDNSSettings(w http.ResponseWriter, r *http.Request) {
	key, ok := domainKey(w, r)
	if !ok {
		return
	}
	if err := rules.RequireSettingsAdmin(middleware.GetSubjectFromContext(r.Context()).Roles); err != nil {
		writeDomainErr(w, r, err)
		return
	}
	var req contracts.DNSSettings
	if !decodeClosedDomainJSON(w, r, &req) {
		return
	}
	req.Version = 0
	if match := r.Header.Get(constants.HeaderIfMatch); match != "" {
		version, err := rules.ParseIfMatchVersion(match)
		if err != nil {
			writeDomainErr(w, r, err)
			return
		}
		req.Version = version
	}
	out, err := h.service.SaveDNSSettings(r.Context(), key.TenantID, req)
	writeSettings(w, r, out, err)
}

func writeSettings(w http.ResponseWriter, r *http.Request, s contracts.DNSSettings, err error) {
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, s, s.Version)
}
