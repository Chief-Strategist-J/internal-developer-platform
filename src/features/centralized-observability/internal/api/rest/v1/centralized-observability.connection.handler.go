/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONITORING CONNECTIONS REST HANDLER (V.3 role 02)

  - Tenant comes from the verified token only; the body is a closed schema and the token is never echoed or logged.
  - A saved entity carries its ETag; body and path errors are not reported as query errors.
  - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

type ConnectionPort interface {
	List(ctx context.Context, tenantID string) ([]contracts.ConnectionView, error)
	Save(ctx context.Context, w contracts.ConnectionWrite, req contracts.SaveConnectionRequest) (contracts.ConnectionView, error)
	Delete(ctx context.Context, w contracts.ConnectionWrite) error
}

type ConnectionHandler struct{ svc ConnectionPort }

func NewConnectionHandler(svc ConnectionPort) *ConnectionHandler { return &ConnectionHandler{svc: svc} }

func connectionReply(w http.ResponseWriter, r *http.Request, fn func(contracts.ConnectionWrite) (any, error)) {
	tenant, err := tenantOf(r)
	if err != nil {
		_ = fail(w, r, err)
		return
	}
	out, err := fn(contracts.ConnectionWrite{
		TenantID: tenant, ActorID: middleware.GetSubjectFromContext(r.Context()).ID,
		Source:  r.PathValue(contracts.PathConnectionSource),
		IfMatch: strings.TrimSpace(r.Header.Get(constants.HeaderIfMatch)),
	})
	var bad *contracts.InvalidError
	if errors.As(err, &bad) {
		err = invalidProblem(bad, contracts.MsgInvalidConnection)
	}
	if err != nil {
		_ = fail(w, r, err)
		return
	}
	if view, ok := out.(contracts.ConnectionView); ok {
		w.Header().Set(constants.HeaderETag, contracts.ConnectionETag(view.Version))
	}
	w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *ConnectionHandler) HandleList(w http.ResponseWriter, r *http.Request) {
	connectionReply(w, r, func(c contracts.ConnectionWrite) (any, error) { return h.svc.List(r.Context(), c.TenantID) })
}

func (h *ConnectionHandler) HandleSave(w http.ResponseWriter, r *http.Request) {
	var req contracts.SaveConnectionRequest
	if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, status, code, contracts.MsgInvalidConnection)
		return
	}
	connectionReply(w, r, func(c contracts.ConnectionWrite) (any, error) { return h.svc.Save(r.Context(), c, req) })
}

func (h *ConnectionHandler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	connectionReply(w, r, func(c contracts.ConnectionWrite) (any, error) {
		return contracts.DeletedConnection{Source: c.Source}, h.svc.Delete(r.Context(), c)
	})
}
