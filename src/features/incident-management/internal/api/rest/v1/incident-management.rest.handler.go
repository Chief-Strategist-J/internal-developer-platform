/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT REST HANDLER (V.3 role 02, I-51, AP-07)

 1. Role:
    - Alertmanager webhook (bearer credential, separate from user auth) and incident list, acknowledge, resolve.
 2. Invariants:
    - The webhook answers 2xx only after durable storage. Changes require If-Match.
    - Tenant and actor come from the verified credential, never from the body.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

const (
	spanPrefix      = contracts.FeatureName + ".api."
	bearerScheme    = "Bearer "
	listFilter      = "incidents"
	ruleState       = "INC-STATE"
	ruleLimitBounds = "API-EC-28"
)

type IncidentPort interface {
	Overview(ctx context.Context, tenantID string, limit int) (contracts.Overview, error)
	PostUpdate(ctx context.Context, cmd contracts.Command, message string) error
	Authenticate(credential string) (string, error)
	AuthenticateWebhook(ctx context.Context, in contracts.WebhookAuthInput) (string, error)
	Receive(ctx context.Context, tenantID string, body []byte) error
	Acknowledge(ctx context.Context, cmd contracts.Command) (contracts.Incident, error)
	Resolve(ctx context.Context, cmd contracts.Command) (contracts.Incident, error)
	List(ctx context.Context, q contracts.ListQuery) ([]contracts.Incident, error)
	Create(ctx context.Context, tenantID, actor string, req contracts.CreateIncident) (contracts.Incident, error)
	Patch(ctx context.Context, cmd contracts.Command, req contracts.PatchIncident) (contracts.Incident, error)
	Get(ctx context.Context, tenantID, id string) (contracts.Incident, error)
	Timeline(ctx context.Context, q contracts.TimelineQuery) ([]contracts.TimelineEntry, error)
	CreateHandoff(ctx context.Context, tenantID, actor string, req contracts.CreateHandoff) (contracts.Handoff, error)
	GetHandoff(ctx context.Context, tenantID, id string) (contracts.Handoff, error)
	ListHandoffs(ctx context.Context, q contracts.HandoffQuery) ([]contracts.Handoff, error)
	ReadBackHandoff(ctx context.Context, cmd contracts.HandoffCommand) (contracts.Handoff, error)
	ConfirmHandoff(ctx context.Context, cmd contracts.HandoffCommand) (contracts.Handoff, error)
	AcceptHandoff(ctx context.Context, cmd contracts.HandoffCommand) (contracts.Handoff, error)
	PagerTargetNames(tenantID string) []string
	OncallNow(ctx context.Context, tenantID string) (contracts.OncallNow, error)
	OncallSettings(ctx context.Context, tenantID string) (contracts.OncallSettings, error)
	SaveOncallSettings(ctx context.Context, cmd contracts.Command, in contracts.SaveOncallSettings) (contracts.OncallSettings, error)
	ShiftPage(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.OncallShift, error)
	AddShift(ctx context.Context, cmd contracts.Command, in contracts.NewOncallShift) (contracts.OncallShift, error)
	RemoveShift(ctx context.Context, cmd contracts.Command, id string) error
	HandoffSettings(ctx context.Context, tenantID string) (contracts.HandoffSettings, error)
	SaveHandoffSettings(ctx context.Context, actor string, next contracts.HandoffSettings) (contracts.HandoffSettings, error)
}

type IncidentHandler struct {
	svc     IncidentPort
	maxBody int64
	maxPage int
}

func NewIncidentHandler(svc IncidentPort, cfg contracts.Config) *IncidentHandler {
	return &IncidentHandler{svc: svc, maxBody: cfg.MaxWebhookBytes, maxPage: cfg.MaxListLimit}
}

type commandBody struct {
	IncidentID string `json:"incidentId"`
}

type incidentView struct {
	IncidentID             string     `json:"incidentId"`
	Title                  string     `json:"title"`
	Service                string     `json:"service"`
	Cluster                string     `json:"cluster"`
	Environment            string     `json:"environment"`
	Severity               string     `json:"severity"`
	State                  string     `json:"state"`
	Source                 string     `json:"source"`
	Version                int        `json:"version"`
	OpenedAt               time.Time  `json:"openedAt"`
	LastAlertAt            time.Time  `json:"lastAlertAt"`
	AcknowledgedBy         string     `json:"acknowledgedBy,omitempty"`
	PostMortemReviewDueAt  *time.Time `json:"postMortemReviewDueAt,omitempty"`
	PostMortemActionsDueAt *time.Time `json:"postMortemActionsDueAt,omitempty"`
	CommanderUserID        *string    `json:"commanderUserId"`
}

func view(i contracts.Incident) incidentView {
	return incidentView{
		IncidentID: i.ID, Title: i.Title, Service: i.Service, Cluster: i.Cluster, Environment: i.Environment,
		Severity: i.Severity, State: i.State, Source: i.Source, Version: i.Version, OpenedAt: i.OpenedAt, LastAlertAt: i.LastAlertAt,
		AcknowledgedBy: i.AcknowledgedBy, PostMortemReviewDueAt: i.PostMortemReviewDueAt, PostMortemActionsDueAt: i.PostMortemActionsDueAt,
		CommanderUserID: i.CommanderUserID,
	}
}

func problem(err error) *sharedErrors.ApplicationError {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		return appErr
	}
	if handoff := handoffProblem(err); handoff != nil {
		return handoff
	}
	var field *contracts.FieldError
	if stderrors.As(err, &field) {
		return fieldProblem(field.Field, field.Error(), ruleOncallField)
	}
	switch {
	case stderrors.Is(err, context.DeadlineExceeded):
		return sharedErrors.NewDeadlineExceededError("request deadline exceeded before any effect started")
	case stderrors.Is(err, contracts.ErrPayloadTooLarge):
		return &sharedErrors.ApplicationError{StatusCode: http.StatusRequestEntityTooLarge, CanonicalCode: "PAYLOAD_TOO_LARGE", Message: "body exceeds the size limit"}
	case stderrors.Is(err, contracts.ErrInvalid):
		return sharedErrors.NewValidationError("incident request is invalid")
	case stderrors.Is(err, contracts.ErrUnauthenticated):
		return sharedErrors.NewUnauthorizedError("webhook credential is not valid")
	case stderrors.Is(err, contracts.ErrNotFound):
		return sharedErrors.NewNotFoundError("incident not found")
	case stderrors.Is(err, contracts.ErrVersionConflict):
		return sharedErrors.NewPreconditionFailedError("incident changed since it was read")
	case stderrors.Is(err, contracts.ErrTransition):
		return sharedErrors.NewRuleViolationError(ruleState, "incident state does not allow this")
	}
	return oncallProblem(err)
}

func fail(w http.ResponseWriter, r *http.Request, err error) error {
	appErr := problem(err)
	level := observability.LogLevelWarn
	if appErr.StatusCode >= http.StatusInternalServerError {
		level = observability.LogLevelError
	}
	instrument.Log(r.Context(), level, "incident request failed", observability.Field{Key: "code", Value: appErr.CanonicalCode})
	middleware.WriteApplicationProblem(w, r, appErr)
	return err
}

func traced(w http.ResponseWriter, r *http.Request, name string, fn func(*http.Request) error) {
	instrument.RecordRoute(r)
	_ = instrument.Span(r.Context(), spanPrefix+name+".handler", func(ctx context.Context) error {
		req := r.WithContext(ctx)
		if err := fn(req); err != nil {
			return fail(w, req, instrument.Originate(contracts.ErrorType(err), err))
		}
		return nil
	})
}

func firstWebhookHeader(r *http.Request, names ...string) string {
	for _, n := range names {
		if v := strings.TrimSpace(r.Header.Get(n)); v != "" {
			return v
		}
	}
	return ""
}

func (h *IncidentHandler) receive(w http.ResponseWriter, r *http.Request) error {
	credential, ok := strings.CutPrefix(r.Header.Get("Authorization"), bearerScheme)
	if !ok {
		return contracts.ErrUnauthenticated
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxBody))
	var tooLarge *http.MaxBytesError
	if stderrors.As(err, &tooLarge) {
		return instrument.Originate("validation", stderrors.Join(contracts.ErrPayloadTooLarge, err))
	}
	if err != nil {
		return instrument.Originate("validation", stderrors.Join(contracts.ErrInvalid, err))
	}
	tenant, err := h.svc.AuthenticateWebhook(r.Context(), contracts.WebhookAuthInput{
		Credential: credential,
		Signature:  firstWebhookHeader(r, "X-Hub-Signature-256", "X-Webhook-Signature", "X-Alertmanager-Signature-256"),
		Timestamp:  firstWebhookHeader(r, "X-Webhook-Timestamp", "X-Hub-Timestamp", "X-Alertmanager-Timestamp"),
		Body:       body,
	})
	if err != nil {
		return err
	}
	if err := h.svc.Receive(r.Context(), tenant, body); err != nil {
		return err
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, map[string]bool{"accepted": true})
	return nil
}

func (h *IncidentHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "alertmanager_webhook", func(req *http.Request) error { return h.receive(w, req) })
}

func ifMatch(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" {
		return 0, sharedErrors.NewPreconditionRequiredError("If-Match is required")
	}
	version, err := strconv.Atoi(strings.Trim(raw, `"`))
	if err != nil || version < 1 {
		return 0, stderrors.Join(sharedErrors.NewPreconditionFailedError("If-Match does not match"), err)
	}
	return version, nil
}

func commandFromAPI(r *http.Request, cmd *contracts.Command) error {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: "schema", Op: "command_from_api", MinDepth: instrument.D2}
	return instrument.WrapRole(r.Context(), spec, func(context.Context) error {
		var body commandBody
		if status, code, err := middleware.DecodeStrictJSON(r, &body); err != nil {
			appErr := &sharedErrors.ApplicationError{StatusCode: status, CanonicalCode: code, Message: "request body is invalid"}
			return instrument.Originate("validation", stderrors.Join(appErr, err))
		}
		version, err := ifMatch(r)
		if err != nil {
			return instrument.Originate(contracts.ErrorType(err), err)
		}
		cmd.IncidentID, cmd.ExpectedVersion = body.IncidentID, version
		return nil
	})
}

func (h *IncidentHandler) change(w http.ResponseWriter, r *http.Request, apply func(context.Context, contracts.Command) (contracts.Incident, error)) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	cmd := contracts.Command{TenantID: subject.TenantID, Actor: subject.ID}
	if err := commandFromAPI(r, &cmd); err != nil {
		return err
	}
	inc, err := apply(r.Context(), cmd)
	if err != nil {
		return err
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, view(inc), int64(inc.Version))
	return nil
}

func (h *IncidentHandler) HandleAcknowledge(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "acknowledge", func(req *http.Request) error { return h.change(w, req, h.svc.Acknowledge) })
}

func (h *IncidentHandler) HandleResolve(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "resolve", func(req *http.Request) error { return h.change(w, req, h.svc.Resolve) })
}

func limitExceedsMaxError(maxPage int) error {
	detail := fmt.Sprintf("limit must be at most %d", maxPage)
	return sharedErrors.NewValidationError(detail, sharedErrors.ProblemFieldError{
		Pointer: "#/limit",
		Detail:  detail,
		Rule:    ruleLimitBounds,
	})
}

func pageLimitError(err error, maxPage int) error {
	appErr, ok := sharedErrors.AsApplicationError(err)
	if !ok || appErr.CanonicalCode != "VALIDATION_FAILED" || len(appErr.Fields) > 0 {
		return err
	}
	detail := appErr.Message
	if maxPage > 0 {
		detail = fmt.Sprintf("limit must be an integer between 1 and %d", maxPage)
	}
	return sharedErrors.NewValidationError(detail, sharedErrors.ProblemFieldError{
		Pointer: "#/limit",
		Detail:  detail,
		Rule:    ruleLimitBounds,
	})
}

func parsePage(r *http.Request, maxPage int) (middleware.PageRequest, error) {
	req, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(listFilter))
	if err != nil {
		return middleware.PageRequest{}, instrument.Originate("validation", pageLimitError(err, maxPage))
	}
	if maxPage > 0 && req.Limit > maxPage {
		if strings.TrimSpace(r.URL.Query().Get("limit")) != "" {
			return middleware.PageRequest{}, instrument.Originate("validation", limitExceedsMaxError(maxPage))
		}
		req.Limit = maxPage
	}
	return req, nil
}

func (h *IncidentHandler) list(w http.ResponseWriter, r *http.Request) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	req, err := parsePage(r, h.maxPage)
	if err != nil {
		return err
	}
	limit := req.Limit
	found, err := h.svc.List(r.Context(), contracts.ListQuery{TenantID: subject.TenantID, AfterID: req.LastID, Limit: limit + 1})
	if err != nil {
		return err
	}
	page := &types.PageMeta{HasMore: len(found) > limit}
	if page.HasMore {
		found = found[:limit]
		page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, req.SortKey, found[len(found)-1].ID)
	}
	views := make([]incidentView, 0, len(found))
	for _, inc := range found {
		views = append(views, view(inc))
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, middleware.WithPageMeta(r, page), http.StatusOK, views)
	return nil
}

func (h *IncidentHandler) HandleList(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list", func(req *http.Request) error { return h.list(w, req) })
}

func decodeBody(r *http.Request, into any) error {
	if status, code, err := middleware.DecodeStrictJSON(r, into); err != nil {
		appErr := &sharedErrors.ApplicationError{StatusCode: status, CanonicalCode: code, Message: "request body is invalid"}
		return instrument.Originate("validation", stderrors.Join(appErr, err))
	}
	return nil
}

func (h *IncidentHandler) create(w http.ResponseWriter, r *http.Request) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	if err := onlyParams(r); err != nil {
		return err
	}
	var req contracts.CreateIncident
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	inc, err := h.svc.Create(r.Context(), subject.TenantID, subject.ID, req)
	if err != nil {
		return err
	}
	w.Header().Set("Location", r.URL.Path+"/"+inc.ID)
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusCreated, view(inc), int64(inc.Version))
	return nil
}

func (h *IncidentHandler) patch(w http.ResponseWriter, r *http.Request) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	if err := onlyParams(r); err != nil {
		return err
	}
	var req contracts.PatchIncident
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	version, err := ifMatch(r)
	if err != nil {
		return err
	}
	cmd := contracts.Command{TenantID: subject.TenantID, Actor: subject.ID, IncidentID: r.PathValue("incidentId"), ExpectedVersion: version}
	inc, err := h.svc.Patch(r.Context(), cmd, req)
	if stderrors.Is(err, contracts.ErrUnknownMember) {
		return fieldProblem("commanderUserId", "choose an active member of this tenant", ruleMemberField)
	}
	if err != nil {
		return err
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, view(inc), int64(inc.Version))
	return nil
}

func (h *IncidentHandler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "create", func(req *http.Request) error { return h.create(w, req) })
}

func (h *IncidentHandler) HandlePatch(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "patch", func(req *http.Request) error { return h.patch(w, req) })
}
