/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT HANDLERS

  - Tenant and actor come from the verified principal only; the path app scopes every lookup.
*/
package restv1

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-strategies/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

const (
	pathAppID     = "appId"
	pathRolloutID = "id"
)

type AppRolloutHandler struct {
	svc *service.AppRolloutService
}

func NewAppRolloutHandler(svc *service.AppRolloutService) *AppRolloutHandler {
	return &AppRolloutHandler{svc: svc}
}

func rolloutKey(r *http.Request) ports.RolloutKey {
	return ports.RolloutKey{
		TenantID:  middleware.GetSubjectFromContext(r.Context()).TenantID,
		AppID:     r.PathValue(pathAppID),
		RolloutID: r.PathValue(pathRolloutID),
	}
}

func actorContext(r *http.Request) context.Context {
	return contracts.WithActor(r.Context(), middleware.GetSubjectFromContext(r.Context()).ID)
}

func (h *AppRolloutHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req contracts.CreateAppRolloutRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	key := rolloutKey(r)
	opID := constants.OperationIDPrefix + rand.Text()
	middleware.SetOperationID(r.Context(), opID)
	view, err := h.svc.Create(actorContext(r), service.CreateCommand{
		TenantID: key.TenantID, AppID: key.AppID, Request: req,
		CorrelationID: middleware.ExtractIngressMetadata(r).CorrelationID,
	})
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	writeAccepted(w, r, opID, view)
}

func writeAccepted(w http.ResponseWriter, r *http.Request, opID string, view contracts.RolloutView) {
	href := strings.Replace(constants.EndpointNetAppRolloutByID, "{appId}", view.AppID, 1)
	href = strings.Replace(href, "{id}", view.ID, 1)
	statusURL := strings.Replace(constants.EndpointOperationByID, "{operationId}", opID, 1)
	w.Header().Set(constants.HeaderLocation, statusURL)
	middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, contracts.AcceptedOperation{
		ID: opID, Kind: contracts.RolloutOpKind, Status: contracts.OpStatusAccepted, StatusURL: statusURL,
		Resource:  contracts.ResourceRef{Type: contracts.RolloutResourceType, ID: view.ID, Href: href},
		CreatedAt: view.CreatedAt.UTC().Format(time.RFC3339Nano),
	})
}

func (h *AppRolloutHandler) Get(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.Get(r.Context(), rolloutKey(r))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, view, view.Version)
}

func (h *AppRolloutHandler) Status(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.Status(r.Context(), rolloutKey(r))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, view)
}

func writePage[T any](w http.ResponseWriter, r *http.Request, load func(ports.RolloutKey, ports.RolloutPage) ([]T, error), id func(T) string) {
	key := rolloutKey(r)
	page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash("app="+key.AppID, "rollout="+key.RolloutID))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	items, err := load(key, ports.RolloutPage{Limit: page.Limit + 1, Cursor: page.LastID})
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	paged, next := middleware.FinalizeCursorPage(r, page, items, id)
	middleware.WriteSuccessEnvelope(w, next, http.StatusOK, paged)
}

func (h *AppRolloutHandler) List(w http.ResponseWriter, r *http.Request) {
	writePage(w, r, func(k ports.RolloutKey, p ports.RolloutPage) ([]contracts.RolloutView, error) {
		return h.svc.List(r.Context(), k, p)
	}, func(v contracts.RolloutView) string { return v.ID })
}

func (h *AppRolloutHandler) Metrics(w http.ResponseWriter, r *http.Request) {
	writePage(w, r, func(k ports.RolloutKey, p ports.RolloutPage) ([]contracts.RolloutMetric, error) {
		return h.svc.Metrics(r.Context(), k, p)
	}, func(m contracts.RolloutMetric) string { return m.ID })
}

func (h *AppRolloutHandler) Events(w http.ResponseWriter, r *http.Request) {
	writePage(w, r, func(k ports.RolloutKey, p ports.RolloutPage) ([]contracts.RolloutEvent, error) {
		return h.svc.Events(r.Context(), k, p)
	}, func(e contracts.RolloutEvent) string { return e.ID })
}

func (h *AppRolloutHandler) SetTraffic(w http.ResponseWriter, r *http.Request) {
	var req contracts.SetRolloutTrafficRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	key := rolloutKey(r)
	current, err := h.svc.Get(r.Context(), key)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	if !middleware.RequireIfMatch(w, r, current.Version) {
		return
	}
	view, err := h.svc.SetTraffic(actorContext(r), service.TrafficCommand{Key: key, Version: current.Version, Destinations: req.Destinations})
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, view)
}

func readReason(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req contracts.RolloutReasonRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return "", false
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" || len(reason) > contracts.MaxReasonLength {
		middleware.WriteError(w, r, errors.NewValidationError(fmt.Sprintf("reason is required and at most %d characters", contracts.MaxReasonLength)).At("reason"))
		return "", false
	}
	return reason, true
}

func (h *AppRolloutHandler) action(action rules.RolloutAction, needsReason bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reason := ""
		if needsReason {
			var ok bool
			if reason, ok = readReason(w, r); !ok {
				return
			}
		}
		view, err := h.svc.Act(actorContext(r), service.ActionCommand{Key: rolloutKey(r), Action: action, Reason: reason})
		if err != nil {
			middleware.WriteError(w, r, err)
			return
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, view, view.Version)
	}
}
