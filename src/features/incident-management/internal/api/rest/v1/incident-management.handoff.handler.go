/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HANDOFF HANDLER (V.3 role 02)

 1. Role:
    - On-call handoff list, create, read, read-back, confirm and accept.
 2. Invariants:
    - Tenant and actor come from the verified credential. Changes require If-Match and return the new ETag.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	stderrors "errors"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"internal-developer-platform/src/shared/types"
)

const (
	RouteHandoffs        = "/api/v1/oncall-handoffs"
	RouteHandoffByID     = "/api/v1/oncall-handoffs/{handoffId}"
	RouteHandoffReadBack = "/api/v1/oncall-handoffs:read-back"
	RouteHandoffConfirm  = "/api/v1/oncall-handoffs:confirm"
	RouteHandoffAccept   = "/api/v1/oncall-handoffs:accept"
	RouteHandoffSettings = "/api/v1/oncall-handoff-settings"
)

type handoffNoteView struct {
	Position          int        `json:"position"`
	IncidentID        string     `json:"incidentId,omitempty"`
	Text              string     `json:"text"`
	Severity          string     `json:"severity,omitempty"`
	StateAtSnapshot   string     `json:"stateAtSnapshot,omitempty"`
	CurrentState      string     `json:"currentState,omitempty"`
	NeedsConfirmation bool       `json:"needsConfirmation"`
	DueAt             *time.Time `json:"dueAt,omitempty"`
	ReadBackAt        *time.Time `json:"readBackAt,omitempty"`
	OwnerUserID       string     `json:"ownerUserId,omitempty"`
	ConfirmedAt       *time.Time `json:"confirmedAt,omitempty"`
}

type handoffView struct {
	HandoffID   string            `json:"handoffId"`
	FromUserID  string            `json:"fromUserId"`
	ToUserID    string            `json:"toUserId"`
	State       string            `json:"state"`
	Version     int               `json:"version"`
	CreatedAt   time.Time         `json:"createdAt"`
	AcceptedAt  *time.Time        `json:"acceptedAt,omitempty"`
	EscalatedAt *time.Time        `json:"escalatedAt,omitempty"`
	Notes       []handoffNoteView `json:"notes,omitempty"`
}

type acceptBody struct {
	HandoffID string `json:"handoffId"`
}

type readBackBody struct {
	HandoffID string `json:"handoffId"`
	Position  int    `json:"position"`
}

type confirmBody struct {
	HandoffID   string `json:"handoffId"`
	Position    int    `json:"position"`
	OwnerUserID string `json:"ownerUserId"`
}

type handoffRequest interface {
	command() contracts.HandoffCommand
}

func (b *acceptBody) command() contracts.HandoffCommand {
	return contracts.HandoffCommand{HandoffID: b.HandoffID}
}

func (b *readBackBody) command() contracts.HandoffCommand {
	return contracts.HandoffCommand{HandoffID: b.HandoffID, Position: b.Position}
}

func (b *confirmBody) command() contracts.HandoffCommand {
	return contracts.HandoffCommand{HandoffID: b.HandoffID, Position: b.Position, OwnerUserID: b.OwnerUserID}
}

func handoffProblem(err error) *sharedErrors.ApplicationError {
	var de *contracts.DomainError
	if !stderrors.As(err, &de) {
		return nil
	}
	switch {
	case stderrors.Is(err, contracts.ErrHandoffNotFound), stderrors.Is(err, contracts.ErrHandoffNoteNotFound):
		return sharedErrors.NewNotFoundError(de.Message)
	case stderrors.Is(err, contracts.ErrHandoffNotRecipient):
		return sharedErrors.NewForbiddenError(de.Message)
	case stderrors.Is(err, contracts.ErrHandoffStale), stderrors.Is(err, contracts.ErrHandoffSettingsStale):
		return sharedErrors.NewPreconditionFailedError(de.Message)
	case stderrors.Is(err, contracts.ErrHandoffUnknownTarget):
		return sharedErrors.NewRuleViolationError(de.Code, de.Message)
	case stderrors.Is(err, contracts.ErrHandoffClosed):
		return sharedErrors.NewConflictError(de.Message)
	case stderrors.Is(err, contracts.ErrHandoffSameUser), stderrors.Is(err, contracts.ErrHandoffTooLarge),
		stderrors.Is(err, contracts.ErrHandoffNotReadBack), stderrors.Is(err, contracts.ErrHandoffUnconfirmed),
		stderrors.Is(err, contracts.ErrHandoffNotFlagged):
		return sharedErrors.NewRuleViolationError(de.Code, de.Message)
	}
	return nil
}

func viewHandoff(h contracts.Handoff) handoffView {
	out := handoffView{HandoffID: h.ID, FromUserID: h.FromUserID, ToUserID: h.ToUserID, State: h.State,
		Version: h.Version, CreatedAt: h.CreatedAt.UTC(), AcceptedAt: h.AcceptedAt, EscalatedAt: h.EscalatedAt}
	for _, n := range h.Notes {
		out.Notes = append(out.Notes, handoffNoteView(n))
	}
	return out
}

func writeHandoff(w http.ResponseWriter, r *http.Request, status int, h contracts.Handoff) {
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteVersionedSuccessEnvelope(w, r, status, viewHandoff(h), int64(h.Version))
}

func caller(r *http.Request) (*authz.SubjectContext, error) {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return nil, sharedErrors.NewUnauthorizedError("missing subject")
	}
	return subject, nil
}

func (h *IncidentHandler) createHandoff(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller(r)
	if err != nil {
		return err
	}
	if err := onlyParams(r); err != nil {
		return err
	}
	var req contracts.CreateHandoff
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	out, err := h.svc.CreateHandoff(r.Context(), subject.TenantID, subject.ID, req)
	if err != nil {
		return err
	}
	w.Header().Set("Location", RouteHandoffs+"/"+out.ID)
	writeHandoff(w, r, http.StatusCreated, out)
	return nil
}

func (h *IncidentHandler) getHandoff(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller(r)
	if err != nil {
		return err
	}
	if err := onlyParams(r); err != nil {
		return err
	}
	out, err := h.svc.GetHandoff(r.Context(), subject.TenantID, r.PathValue("handoffId"))
	if err != nil {
		return err
	}
	writeHandoff(w, r, http.StatusOK, out)
	return nil
}

func handoffCursor(lastID string) (contracts.HandoffQuery, error) {
	var q contracts.HandoffQuery
	if lastID == "" {
		return q, nil
	}
	at, id, _ := strings.Cut(lastID, cursorSeparator)
	parsed, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return q, sharedErrors.NewCursorInvalidError("restart the listing without a cursor")
	}
	q.BeforeAt, q.BeforeID = &parsed, id
	return q, nil
}

func handoffPage(r *http.Request, maxPage int) (middleware.PageRequest, contracts.HandoffQuery, error) {
	if err := onlyParams(r, "limit", "cursor"); err != nil {
		return middleware.PageRequest{}, contracts.HandoffQuery{}, err
	}
	req, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(RouteHandoffs))
	if err != nil {
		return req, contracts.HandoffQuery{}, pageLimitError(err, maxPage)
	}
	if maxPage > 0 && req.Limit > maxPage {
		if r.URL.Query().Get("limit") != "" {
			return req, contracts.HandoffQuery{}, limitExceedsMaxError(maxPage)
		}
		req.Limit = maxPage
	}
	q, err := handoffCursor(req.LastID)
	q.Limit = req.Limit + 1
	return req, q, err
}

func (h *IncidentHandler) listHandoffs(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller(r)
	if err != nil {
		return err
	}
	req, query, err := handoffPage(r, h.maxPage)
	if err != nil {
		return err
	}
	query.TenantID = subject.TenantID
	found, err := h.svc.ListHandoffs(r.Context(), query)
	if err != nil {
		return err
	}
	page := &types.PageMeta{HasMore: len(found) > req.Limit}
	if page.HasMore {
		found = found[:req.Limit]
		last := found[len(found)-1]
		page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, req.SortKey, last.CreatedAt.UTC().Format(time.RFC3339Nano)+cursorSeparator+last.ID)
	}
	views := make([]handoffView, 0, len(found))
	for _, item := range found {
		views = append(views, viewHandoff(item))
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, middleware.WithPageMeta(r, page), http.StatusOK, views)
	return nil
}

type handoffApply func(context.Context, contracts.HandoffCommand) (contracts.Handoff, error)

func (h *IncidentHandler) changeHandoff(w http.ResponseWriter, r *http.Request, body handoffRequest, apply handoffApply) error {
	subject, err := caller(r)
	if err != nil {
		return err
	}
	if err := decodeBody(r, body); err != nil {
		return err
	}
	version, err := ifMatch(r)
	if err != nil {
		return err
	}
	cmd := body.command()
	cmd.TenantID, cmd.Actor, cmd.ExpectedVersion = subject.TenantID, subject.ID, version
	out, err := apply(r.Context(), cmd)
	if err != nil {
		return err
	}
	writeHandoff(w, r, http.StatusOK, out)
	return nil
}

func (h *IncidentHandler) HandleHandoffList(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "handoff_list", func(req *http.Request) error { return h.listHandoffs(w, req) })
}

func (h *IncidentHandler) HandleHandoffCreate(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "handoff_create", func(req *http.Request) error { return h.createHandoff(w, req) })
}

func (h *IncidentHandler) HandleHandoffGet(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "handoff_get", func(req *http.Request) error { return h.getHandoff(w, req) })
}

func (h *IncidentHandler) HandleHandoffReadBack(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "handoff_read_back", func(req *http.Request) error {
		return h.changeHandoff(w, req, &readBackBody{}, h.svc.ReadBackHandoff)
	})
}

func (h *IncidentHandler) HandleHandoffConfirm(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "handoff_confirm", func(req *http.Request) error {
		return h.changeHandoff(w, req, &confirmBody{}, h.svc.ConfirmHandoff)
	})
}

func (h *IncidentHandler) HandleHandoffAccept(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "handoff_accept", func(req *http.Request) error {
		return h.changeHandoff(w, req, &acceptBody{}, h.svc.AcceptHandoff)
	})
}
