/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HANDOFF SETTINGS HANDLER (V.3 role 02, BR-INC-05)

 1. Role:
    - Reads and saves the tenant's handoff escalation setting.
 2. Invariants:
    - A save requires If-Match with the version from the read ETag; an unset setting is version 0.
    - Zero inline comments below this header.
*/
package restv1

import (
	"fmt"
	"net/http"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

type handoffSettingsView struct {
	GraceMinutes *int     `json:"graceMinutes"`
	NotifyTarget string   `json:"notifyTarget"`
	Version      int      `json:"version"`
	Targets      []string `json:"targets"`
}

type handoffSettingsBody struct {
	GraceMinutes int    `json:"graceMinutes"`
	NotifyTarget string `json:"notifyTarget"`
}

func (h *IncidentHandler) writeHandoffSettings(w http.ResponseWriter, r *http.Request, s contracts.HandoffSettings) {
	view := handoffSettingsView{NotifyTarget: s.NotifyTarget, Version: s.Version, Targets: h.svc.PagerTargetNames(s.TenantID)}
	if s.Version > 0 {
		view.GraceMinutes = &s.GraceMinutes
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, s.Version))
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, view)
}

func (h *IncidentHandler) getHandoffSettings(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller(r)
	if err != nil {
		return err
	}
	if err := onlyParams(r); err != nil {
		return err
	}
	out, err := h.svc.HandoffSettings(r.Context(), subject.TenantID)
	if err != nil {
		return err
	}
	h.writeHandoffSettings(w, r, out)
	return nil
}

func (h *IncidentHandler) putHandoffSettings(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller(r)
	if err != nil {
		return err
	}
	var body handoffSettingsBody
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	previous, err := h.svc.HandoffSettings(r.Context(), subject.TenantID)
	if err != nil {
		return err
	}
	if !middleware.RequireIfMatch(w, r, int64(previous.Version)) {
		return nil
	}
	out, err := h.svc.SaveHandoffSettings(r.Context(), subject.ID, contracts.HandoffSettings{
		TenantID: subject.TenantID, GraceMinutes: body.GraceMinutes, NotifyTarget: body.NotifyTarget, Version: previous.Version,
	})
	if err != nil {
		return err
	}
	h.writeHandoffSettings(w, r, out)
	return nil
}

func (h *IncidentHandler) HandleHandoffSettingsGet(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "handoff_settings_get", func(req *http.Request) error { return h.getHandoffSettings(w, req) })
}

func (h *IncidentHandler) HandleHandoffSettingsPut(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "handoff_settings_put", func(req *http.Request) error { return h.putHandoffSettings(w, req) })
}
