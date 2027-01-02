/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ON-CALL HANDLER (V.3 role 02, BR-ONC-01..05)

 1. Role:
    - GET oncall/current, GET and PUT oncall/settings, GET, POST and DELETE oncall/shifts.
 2. Invariants:
    - Tenant and actor come from the credential; the PagerDuty token is never echoed; no phone number is served. Zero inline comments below this header.
*/
package restv1

import (
	stderrors "errors"
	"fmt"
	"net/http"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const (
	ruleOncallField    = "BR-ONC-01"
	ruleMemberField    = "BR-INC-04"
	RouteOncallCurrent = "/api/v1/incidents/oncall/current"

	RouteOncallSettings  = "/api/v1/incidents/oncall/settings"
	RouteOncallShifts    = "/api/v1/incidents/oncall/shifts"
	RouteOncallShiftByID = "/api/v1/incidents/oncall/shifts/{shiftId}"
)

func fieldProblem(field, detail, rule string) *sharedErrors.ApplicationError {
	return sharedErrors.NewValidationError(detail, sharedErrors.ProblemFieldError{Pointer: "#/" + field, Detail: detail, Rule: rule})
}

func oncallProblem(err error) *sharedErrors.ApplicationError {
	var port *kernel.PortError
	switch {
	case stderrors.Is(err, contracts.ErrShiftNotFound):
		return sharedErrors.NewNotFoundError("shift not found")
	case stderrors.Is(err, contracts.ErrOncallSettingsStale):
		return sharedErrors.NewPreconditionFailedError("on-call settings changed since they were read")
	case stderrors.Is(err, contracts.ErrDirectoryMissing), stderrors.Is(err, contracts.ErrSecretsMissing), stderrors.Is(err, contracts.ErrAuditMissing):
		return sharedErrors.NewDownstreamUnavailableError("a required platform service is not available")
	case stderrors.As(err, &port) && port.Kind == kernel.PortErrorCredential:
		return sharedErrors.NewDownstreamUnavailableError("the on-call provider rejected the stored token")
	case stderrors.As(err, &port) && (port.Kind == kernel.PortErrorUnavailable || port.Kind == kernel.PortErrorThrottled):
		return sharedErrors.NewDownstreamUnavailableError("a dependency of on-call is not available")
	case stderrors.As(err, &port) && port.Kind == kernel.PortErrorConflict:
		return sharedErrors.NewConflictError("the request conflicts with the current state")
	case stderrors.As(err, &port) && port.Kind == kernel.PortErrorRejected:
		return sharedErrors.NewRuleViolationError(ruleOncallField, "the request was refused")
	}
	return sharedErrors.NewInternalError("internal server error")
}

type oncallSettingsView struct {
	Provider              string `json:"provider"`
	QuietStart            string `json:"quietStart"`
	QuietEnd              string `json:"quietEnd"`
	TimeZone              string `json:"timeZone"`
	SecondaryDelayMinutes *int   `json:"secondaryDelayMinutes"`
	PagerDutyPolicyID     string `json:"pagerDutyPolicyId"`
	HasPagerDutyToken     bool   `json:"hasPagerDutyToken"`
	PagerDutyAPIURL       string `json:"pagerDutyApiUrl"`
	Version               int    `json:"version"`
}

func writeOncallSettings(w http.ResponseWriter, r *http.Request, s contracts.OncallSettings) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, s.Version))
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, oncallSettingsView{
		Provider: s.Provider, QuietStart: s.QuietStart, QuietEnd: s.QuietEnd, TimeZone: s.TimeZone,
		SecondaryDelayMinutes: s.SecondaryDelayMinutes, PagerDutyPolicyID: s.PagerDutyPolicyID,
		HasPagerDutyToken: s.PagerDutyTokenRef != "", PagerDutyAPIURL: s.PagerDutyAPIURL, Version: s.Version,
	})
}

func oncallCommand(r *http.Request) (contracts.Command, error) {
	subject, err := caller(r)
	if err != nil {
		return contracts.Command{}, err
	}
	return contracts.Command{TenantID: subject.TenantID, Actor: subject.ID}, onlyParams(r)
}

func (h *IncidentHandler) oncallNow(w http.ResponseWriter, r *http.Request) error {
	cmd, err := oncallCommand(r)
	if err != nil {
		return err
	}
	now, err := h.svc.OncallNow(r.Context(), cmd.TenantID)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, now)
	return nil
}

func (h *IncidentHandler) getOncallSettings(w http.ResponseWriter, r *http.Request) error {
	cmd, err := oncallCommand(r)
	if err != nil {
		return err
	}
	out, err := h.svc.OncallSettings(r.Context(), cmd.TenantID)
	if err != nil {
		return err
	}
	writeOncallSettings(w, r, out)
	return nil
}

func (h *IncidentHandler) putOncallSettings(w http.ResponseWriter, r *http.Request) error {
	cmd, err := oncallCommand(r)
	if err != nil {
		return err
	}
	var body contracts.SaveOncallSettings
	if err = decodeBody(r, &body); err != nil {
		return err
	}
	previous, err := h.svc.OncallSettings(r.Context(), cmd.TenantID)
	if err != nil {
		return err
	}
	if !middleware.RequireIfMatch(w, r, int64(previous.Version)) {
		return nil
	}
	cmd.ExpectedVersion = previous.Version
	out, err := h.svc.SaveOncallSettings(r.Context(), cmd, body)
	if err != nil {
		return err
	}
	writeOncallSettings(w, r, out)
	return nil
}

func (h *IncidentHandler) listShifts(w http.ResponseWriter, r *http.Request) error {
	cmd, err := oncallCommand(r)
	if err != nil {
		return err
	}
	page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(RouteOncallShifts))
	if err != nil {
		return err
	}
	found, err := h.svc.ShiftPage(r.Context(), cmd.TenantID, page.LastID, page.Limit+1)
	if err != nil {
		return err
	}
	items, paged := middleware.FinalizeCursorPage(r, page, found, func(s contracts.OncallShift) string { return s.ID })
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, paged, http.StatusOK, items)
	return nil
}

func (h *IncidentHandler) addShift(w http.ResponseWriter, r *http.Request) error {
	cmd, err := oncallCommand(r)
	if err != nil {
		return err
	}
	var body contracts.NewOncallShift
	if err = decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.AddShift(r.Context(), cmd, body)
	if stderrors.Is(err, contracts.ErrUnknownMember) {
		return fieldProblem("userId", "choose an active member of this tenant", ruleMemberField)
	}
	if err != nil {
		return err
	}
	w.Header().Set(constants.HeaderLocation, RouteOncallShifts+"/"+out.ID)
	middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, out)
	return nil
}

func (h *IncidentHandler) removeShift(w http.ResponseWriter, r *http.Request) error {
	cmd, err := oncallCommand(r)
	if err != nil {
		return err
	}
	if err = h.svc.RemoveShift(r.Context(), cmd, r.PathValue("shiftId")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *IncidentHandler) HandleOncallNow(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "oncall_now", func(req *http.Request) error { return h.oncallNow(w, req) })
}

func (h *IncidentHandler) HandleOncallSettingsGet(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "oncall_settings_get", func(req *http.Request) error { return h.getOncallSettings(w, req) })
}

func (h *IncidentHandler) HandleOncallSettingsPut(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "oncall_settings_put", func(req *http.Request) error { return h.putOncallSettings(w, req) })
}

func (h *IncidentHandler) HandleShiftList(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "shift_list", func(req *http.Request) error { return h.listShifts(w, req) })
}

func (h *IncidentHandler) HandleShiftCreate(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "shift_create", func(req *http.Request) error { return h.addShift(w, req) })
}

func (h *IncidentHandler) HandleShiftDelete(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "shift_delete", func(req *http.Request) error { return h.removeShift(w, req) })
}
