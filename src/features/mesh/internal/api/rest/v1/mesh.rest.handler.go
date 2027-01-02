/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh REST HANDLER

  - Parses path, query and the closed enrollment body, then maps results to the success envelope.
  - Lists use the shared signed cursor; a single service carries an ETag from its resourceVersion.
*/
package restv1

import (
	"context"
	"net/http"
	"strconv"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type MeshHandler struct {
	service *service.MeshService
}

func NewMeshHandler(s *service.MeshService) *MeshHandler {
	return &MeshHandler{service: s}
}

func scopeOf(r *http.Request) contracts.Scope {
	out := contracts.Scope{ClusterID: r.PathValue(contracts.PathClusterID), Platform: middleware.IsPlatformPrincipal(r)}
	if subject := middleware.GetSubjectFromContext(r.Context()); subject != nil {
		out.TenantID, out.ActorID = subject.TenantID, subject.ID
	}
	return out
}

func respond(w http.ResponseWriter, r *http.Request, data any, err error) {
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, data)
}

func one[T any](load func(context.Context, contracts.Scope) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := load(r.Context(), scopeOf(r))
		respond(w, r, data, err)
	}
}

func list[T any](load func(*http.Request, contracts.Scope) ([]T, error), id func(T) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := load(r, scopeOf(r))
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		filter := middleware.BuildFilterHash(r.URL.Path, r.URL.Query().Get(contracts.QueryNamespace))
		page, paged, err := middleware.PaginateSlice(r, items, id, filter)
		respond(w, paged, page, err)
	}
}

func windowed[T any](load func(context.Context, contracts.Scope, string, int) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		window, err := windowOf(r)
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		data, err := load(r.Context(), scopeOf(r), r.PathValue(contracts.PathID), window)
		respond(w, r, data, err)
	}
}

func windowOf(r *http.Request) (int, error) {
	raw := r.URL.Query().Get(contracts.QueryWindow)
	if raw == "" {
		return 0, nil
	}
	window, err := strconv.Atoi(raw)
	if err != nil || window <= 0 {
		return 0, sharedErrors.NewValidationError("window must be a positive number of seconds").AtQuery("window")
	}
	return window, nil
}

func peerPage(load func(context.Context, contracts.Scope, string, int) (contracts.PeerList, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		window, err := windowOf(r)
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		data, err := load(r.Context(), scopeOf(r), r.PathValue(contracts.PathID), window)
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		filter := middleware.BuildFilterHash(r.URL.Path, r.URL.Query().Get(contracts.QueryWindow))
		items, paged, err := middleware.PaginateSlice(r, data.Items, peerKey, filter)
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		data.Items = items
		respond(w, paged, data, nil)
	}
}

func peerKey(p contracts.Peer) string { return p.Namespace + "/" + p.Name }

func ofService[T any](load func(context.Context, contracts.Scope, string) ([]T, error), id func(T) string) http.HandlerFunc {
	return list(func(r *http.Request, scope contracts.Scope) ([]T, error) {
		return load(r.Context(), scope, r.PathValue(contracts.PathID))
	}, id)
}

func (h *MeshHandler) Service(w http.ResponseWriter, r *http.Request) {
	data, err := h.service.Service(r.Context(), scopeOf(r), r.PathValue(contracts.PathID))
	if err == nil {
		w.Header().Set(constants.HeaderETag, strconv.Quote(data.ResourceVersion))
	}
	respond(w, r, data, err)
}

func (h *MeshHandler) Topology(w http.ResponseWriter, r *http.Request) {
	windowed(func(ctx context.Context, scope contracts.Scope, _ string, window int) (contracts.Topology, error) {
		return h.service.Topology(ctx, scope, window)
	})(w, r)
}

func (h *MeshHandler) Validate(w http.ResponseWriter, r *http.Request) {
	data, err := h.service.Validate(r.Context(), scopeOf(r), r.PathValue(contracts.PathNamespace))
	respond(w, r, data, err)
}

func (h *MeshHandler) Enroll(w http.ResponseWriter, r *http.Request) {
	var cmd contracts.EnrollCommand
	if status, code, err := middleware.DecodeStrictJSON(r, &cmd); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	data, err := h.service.Enroll(r.Context(), scopeOf(r), r.PathValue(contracts.PathNamespace), cmd)
	respond(w, r, data, err)
}

func (h *MeshHandler) SaveSettings(w http.ResponseWriter, r *http.Request) {
	var cmd contracts.SettingsCommand
	if status, code, err := middleware.DecodeStrictJSON(r, &cmd); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	data, err := h.service.SaveSettings(r.Context(), scopeOf(r), cmd)
	respond(w, r, data, err)
}

func (h *MeshHandler) Unenroll(w http.ResponseWriter, r *http.Request) {
	data, err := h.service.Unenroll(r.Context(), scopeOf(r), r.PathValue(contracts.PathNamespace))
	respond(w, r, data, err)
}
