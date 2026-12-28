/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing REST HANDLER

  - Resource CRUD for the five mesh kinds; writes answer 202 with the operation of the planned change.
*/
package restv1

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	"internal-developer-platform/src/features/routing/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/ids"
)

const (
	pathCluster     = "clusterId"
	pathID          = "id"
	pathRoute       = "routeId"
	pathApp         = "appId"
	queryEnv        = "environment"
	operationPrefix = "op_"
	operationBytes  = 13
)

type RoutingHandler struct {
	service *service.RoutingService
}

func NewRoutingHandler(s *service.RoutingService) *RoutingHandler {
	return &RoutingHandler{service: s}
}

func scopeOf(r *http.Request) contracts.Scope {
	out := contracts.Scope{Platform: middleware.IsPlatformPrincipal(r)}
	if subject := middleware.GetSubjectFromContext(r.Context()); subject != nil {
		out.TenantID, out.ActorID = subject.TenantID, subject.ID
	}
	return out
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
}

func respond(w http.ResponseWriter, r *http.Request, data any, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, data)
}

func accept(w http.ResponseWriter, r *http.Request, accepted contracts.Accepted, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	op := contracts.Operation{
		ID: operationPrefix + ids.Hex(operationBytes), Kind: contracts.OperationKind, Status: contracts.OperationQueued,
		Resource:  contracts.OperationResource{Type: strings.ToLower(accepted.Kind), ID: accepted.ResourceID},
		StatusURL: strings.Replace(constants.EndpointRoutingNetworkChangeStatus, "{id}", accepted.ChangeID, 1),
		CreatedAt: accepted.CreatedAt,
	}
	middleware.SetOperationID(r.Context(), op.ID)
	w.Header().Set("Location", constants.EndpointOperationPrefix+op.ID)
	middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, op)
}

func page[T any](w http.ResponseWriter, r *http.Request, items []T, id func(T) string, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	paged, request, err := middleware.PaginateSlice(r, items, id, middleware.BuildFilterHash(r.URL.Path, r.URL.Query().Get("state"), r.URL.Query().Get("cluster"), r.URL.Query().Get("resource")))
	respond(w, request, paged, err)
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	status, code, err := middleware.DecodeStrictJSON(r, target)
	if err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
	}
	return err == nil
}

func merge(request any, target any) error {
	raw, err := json.Marshal(request)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

func resourceQuery(r *http.Request, kind string) ports.ResourceQuery {
	return ports.ResourceQuery{TenantID: scopeOf(r).TenantID, ClusterID: r.PathValue(pathCluster), Kind: kind, ID: r.PathValue(pathID)}
}

func resourceID(resource contracts.Resource) string { return resource.Base().ID }

func (h *RoutingHandler) create(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := contracts.NewCreateRequest(kind)
		if !decode(w, r, request) {
			return
		}
		body, err := json.Marshal(request)
		if err != nil {
			fail(w, r, err)
			return
		}
		accepted, err := h.service.Create(r.Context(), scopeOf(r), kind, r.PathValue(pathCluster), body)
		accept(w, r, accepted, err)
	}
}

func (h *RoutingHandler) list(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := h.service.List(r.Context(), resourceQuery(r, kind))
		page(w, r, items, resourceID, err)
	}
}

func (h *RoutingHandler) read(kind string, view func(*http.Request, contracts.Resource) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resource, err := h.service.Get(r.Context(), resourceQuery(r, kind))
		if err != nil {
			fail(w, r, err)
			return
		}
		data, err := view(r, resource)
		if err != nil {
			fail(w, r, err)
			return
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, data, resource.Base().Version)
	}
}

type action func(context.Context, contracts.Scope, contracts.Resource) (contracts.Accepted, error)

func (h *RoutingHandler) conditional(kind string, prepare func(http.ResponseWriter, *http.Request) (action, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resource, err := h.service.Get(r.Context(), resourceQuery(r, kind))
		if err != nil {
			fail(w, r, err)
			return
		}
		if !middleware.RequireIfMatch(w, r, resource.Base().Version) {
			return
		}
		run, ok := prepare(w, r)
		if !ok {
			return
		}
		accepted, err := run(r.Context(), scopeOf(r), resource)
		accept(w, r, accepted, err)
	}
}

func (h *RoutingHandler) mutation(change func(contracts.Resource) error) action {
	return func(ctx context.Context, scope contracts.Scope, resource contracts.Resource) (contracts.Accepted, error) {
		return h.service.Mutate(ctx, scope, resource, change)
	}
}

func (h *RoutingHandler) patch(kind string) http.HandlerFunc {
	return h.conditional(kind, func(w http.ResponseWriter, r *http.Request) (action, bool) {
		request := contracts.NewUpdateRequest(kind)
		ok := decode(w, r, request)
		return h.mutation(func(resource contracts.Resource) error { return merge(request, resource) }), ok
	})
}

func (h *RoutingHandler) remove(kind string) http.HandlerFunc {
	return h.conditional(kind, func(http.ResponseWriter, *http.Request) (action, bool) { return h.service.Delete, true })
}

func (h *RoutingHandler) validate(kind string) http.HandlerFunc {
	return h.read(kind, func(r *http.Request, resource contracts.Resource) (any, error) {
		return h.service.Validate(r.Context(), scopeOf(r), resource), nil
	})
}

func whole(_ *http.Request, resource contracts.Resource) (any, error) { return resource, nil }

func children[T any](h *RoutingHandler, kind string, load func(*http.Request, contracts.Resource) ([]T, error), id func(T) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resource, err := h.service.Get(r.Context(), resourceQuery(r, kind))
		if err != nil {
			fail(w, r, err)
			return
		}
		items, err := load(r, resource)
		page(w, r, items, id, err)
	}
}
