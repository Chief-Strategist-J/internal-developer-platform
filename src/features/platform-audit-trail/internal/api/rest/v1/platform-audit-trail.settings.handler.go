/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL SUMMARY AND RETENTION HANDLER (V.3 role 02)

 1. Role:
    - Serves the ledger counts with the tenant's retention setting, and saves that setting.
 2. Invariants:
    - Counts hide sensitive events from a caller without the read-sensitive permission.
    - A save requires If-Match with the version from the summary ETag; an unset setting is version 0.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"fmt"
	"net/http"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type summaryView struct {
	contracts.Summary
	RetentionDays    *int  `json:"retentionDays"`
	RetentionVersion int64 `json:"retentionVersion"`
}

type retentionBody struct {
	RetentionDays int `json:"retentionDays"`
}

func (h *AuditHandler) HandleSummary(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), contracts.SpanAPISummary, func(ctx context.Context) error {
		return h.summary(w, r.WithContext(ctx))
	})
}

func (h *AuditHandler) HandleSetRetention(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), contracts.SpanAPIRetention, func(ctx context.Context) error {
		return h.setRetention(w, r.WithContext(ctx))
	})
}

func caller(r *http.Request) (*authz.SubjectContext, error) {
	if subject := middleware.GetSubjectFromContext(r.Context()); subject != nil {
		return subject, nil
	}
	return nil, instrument.Originate("rejected", sharedErrors.NewUnauthorizedError("missing subject"))
}

func (h *AuditHandler) summary(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller(r)
	if err != nil {
		return fail(w, r, err)
	}
	if err = closedSummaryQuery(r); err != nil {
		return fail(w, r, instrument.Originate("validation", err))
	}
	counts, err := h.svc.Summarize(r.Context(), subject.TenantID, h.hidesSensitive(r.Context(), subject))
	if err != nil {
		return fail(w, r, err)
	}
	setting, err := h.svc.Retention(r.Context(), subject.TenantID)
	if err != nil {
		return fail(w, r, err)
	}
	writeSummary(w, r, counts, setting)
	return nil
}

func closedSummaryQuery(r *http.Request) error {
	for name := range r.URL.Query() {
		return queryError(name, contracts.MsgUnknownParam)
	}
	return nil
}

func writeSummary(w http.ResponseWriter, r *http.Request, counts contracts.Summary, setting contracts.RetentionSetting) {
	view := summaryView{Summary: counts, RetentionVersion: setting.Version}
	if setting.Version > 0 {
		view.RetentionDays = &setting.Days
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, setting.Version))
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, view)
}

func decodeRetention(w http.ResponseWriter, r *http.Request) (retentionBody, bool) {
	var body retentionBody
	if status, code, err := middleware.DecodeStrictJSON(r, &body); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return body, false
	}
	if body.RetentionDays < 1 {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewValidationError(contracts.MsgRetentionDays,
			sharedErrors.ProblemFieldError{Pointer: contracts.PointerRetentionDays, Detail: contracts.MsgRetentionDays, Rule: contracts.RuleClosedSchema}))
		return body, false
	}
	return body, true
}

func (h *AuditHandler) setRetention(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller(r)
	if err != nil {
		return fail(w, r, err)
	}
	body, ok := decodeRetention(w, r)
	if !ok {
		return nil
	}
	previous, err := h.svc.Retention(r.Context(), subject.TenantID)
	if err != nil {
		return fail(w, r, err)
	}
	if !middleware.RequireIfMatch(w, r, previous.Version) {
		return nil
	}
	next := contracts.RetentionSetting{TenantID: subject.TenantID, Days: body.RetentionDays, Version: previous.Version}
	if err = h.svc.SetRetention(r.Context(), subject.ID, previous, next); err != nil {
		return fail(w, r, err)
	}
	w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, previous.Version+1))
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, body)
	return nil
}
