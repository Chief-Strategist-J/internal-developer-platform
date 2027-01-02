package restv1

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

// accessCall writes the result of one authenticated call in the shared envelope.
func (h *RBACHandler) accessCall(w http.ResponseWriter, r *http.Request, status int, body any, call func(ctx context.Context, caller rbacContracts.Subject) (any, error)) {
	caller, ok := h.roleCaller(w, r)
	if !ok {
		return
	}
	if body != nil {
		if err := h.decodeClosedJSON(r, body); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), time.Now())
			return
		}
	}
	result, err := call(r.Context(), caller)
	if err != nil {
		h.emitFailure(w, r, err, time.Now())
		return
	}
	middleware.WriteSuccessEnvelope(w, r, status, result)
}

func (h *RBACHandler) FileAccessRequest(w http.ResponseWriter, r *http.Request) {
	var req rbacContracts.FileAccessRequest
	h.accessCall(w, r, http.StatusCreated, &req, func(ctx context.Context, caller rbacContracts.Subject) (any, error) {
		return h.rbacSvc.FileAccessRequest(ctx, caller, req)
	})
}

func (h *RBACHandler) ListAccessRequests(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.roleCaller(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+caller.TenantID, "status="+status))
	if err != nil {
		h.emitFailure(w, r, err, time.Now())
		return
	}
	items, err := h.rbacSvc.ListAccessRequests(r.Context(), caller, status, page.LastID, page.Limit+1)
	if err != nil {
		h.emitFailure(w, r, err, time.Now())
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, page, items, func(a rbacContracts.AccessRequest) string { return a.ID })
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
}

// DecideAccessRequest serves {id}/approve, {id}/decline and {id}/cancel.
func (h *RBACHandler) DecideAccessRequest(w http.ResponseWriter, r *http.Request) {
	id, verb, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, constants.EndpointAuthAccessRequestsPrefix), "/")
	status, ok := map[string]string{
		"approve": rbacContracts.RequestApproved, "decline": rbacContracts.RequestDeclined, "cancel": rbacContracts.RequestCancelled,
	}[verb]
	if !ok || id == "" {
		h.emitFailure(w, r, sharedErrors.NewNotFoundError("access request not found"), time.Now())
		return
	}
	version, ok := h.roleVersion(w, r)
	if !ok {
		return
	}
	var req rbacContracts.DecideAccessRequest
	h.accessCall(w, r, http.StatusOK, &req, func(ctx context.Context, caller rbacContracts.Subject) (any, error) {
		return h.rbacSvc.DecideAccessRequest(ctx, caller, id, status, req.Reason, version)
	})
}

func (h *RBACHandler) AccessSummary(w http.ResponseWriter, r *http.Request) {
	h.accessCall(w, r, http.StatusOK, nil, func(ctx context.Context, caller rbacContracts.Subject) (any, error) {
		return h.rbacSvc.AccessSummary(ctx, caller)
	})
}

func (h *RBACHandler) SaveAccessSettings(w http.ResponseWriter, r *http.Request) {
	version, ok := h.roleVersion(w, r)
	if !ok {
		return
	}
	var req rbacContracts.AccessSettings
	h.accessCall(w, r, http.StatusOK, &req, func(ctx context.Context, caller rbacContracts.Subject) (any, error) {
		req.Version = version
		saved, err := h.rbacSvc.SaveAccessSettings(ctx, caller, req)
		if err == nil {
			w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, saved.Version))
		}
		return saved, err
	})
}

func (h *RBACHandler) ListGuestGrants(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.roleCaller(w, r)
	if !ok {
		return
	}
	page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+caller.TenantID))
	if err != nil {
		h.emitFailure(w, r, err, time.Now())
		return
	}
	items, err := h.rbacSvc.ListGuestGrants(r.Context(), caller, page.LastID, page.Limit+1)
	if err != nil {
		h.emitFailure(w, r, err, time.Now())
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, page, items, func(g rbacContracts.GuestGrant) string { return g.ID })
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
}

func (h *RBACHandler) extendGuests(w http.ResponseWriter, r *http.Request, apply bool) {
	var req rbacContracts.BulkGrantsRequest
	h.accessCall(w, r, http.StatusOK, &req, func(ctx context.Context, caller rbacContracts.Subject) (any, error) {
		return h.rbacSvc.ExtendGuests(ctx, caller, req, apply)
	})
}

func (h *RBACHandler) PreviewGuestExtension(w http.ResponseWriter, r *http.Request) {
	h.extendGuests(w, r, false)
}

func (h *RBACHandler) ExtendGuests(w http.ResponseWriter, r *http.Request) {
	h.extendGuests(w, r, true)
}

func (h *RBACHandler) RevokeGuests(w http.ResponseWriter, r *http.Request) {
	var req rbacContracts.BulkGrantsRequest
	h.accessCall(w, r, http.StatusOK, &req, func(ctx context.Context, caller rbacContracts.Subject) (any, error) {
		return h.rbacSvc.RevokeGuests(ctx, caller, req.GrantIDs)
	})
}

func (h *RBACHandler) UndoGuestExtension(w http.ResponseWriter, r *http.Request) {
	var req rbacContracts.UndoExtensionRequest
	h.accessCall(w, r, http.StatusOK, &req, func(ctx context.Context, caller rbacContracts.Subject) (any, error) {
		restored, err := h.rbacSvc.UndoExtension(ctx, caller, req.BatchID)
		return map[string]int64{"restored": restored}, err
	})
}
