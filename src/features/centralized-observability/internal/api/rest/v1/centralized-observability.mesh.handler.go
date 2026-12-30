/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH HANDLER (V.3 role 02)

  - /clusters/{clusterId}/mesh telemetry reads. Closed query, from and to required, tenant from the token.
  - Success is Cache-Control: no-store.
*/
package restv1

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/types"
)

const (
	paramNamespace = "namespace"
	paramStep      = "stepSeconds"
	paramQuery     = "q"
	paramLevel     = "level"
	paramService   = "service"
)

var (
	seriesParams   = []string{contracts.QueryParamFrom, contracts.QueryParamTo, paramNamespace, paramStep, paramService}
	topologyParams = []string{contracts.QueryParamFrom, contracts.QueryParamTo, paramNamespace}
	listParams     = []string{contracts.QueryParamFrom, contracts.QueryParamTo, paramNamespace, contracts.QueryParamLimit, contracts.QueryParamCursor}
	logListParams  = append([]string{paramQuery, paramLevel}, listParams...)
	traceParams    = append([]string{paramService}, listParams...)
)

type MeshObservabilityHandler struct {
	svc  *service.MeshObservabilityService
	base *ObservabilityHandler
}

func NewMeshObservabilityHandler(svc *service.MeshObservabilityService, base *ObservabilityHandler) *MeshObservabilityHandler {
	return &MeshObservabilityHandler{svc: svc, base: base}
}

func rfc3339(values url.Values, name string) (time.Time, error) {
	at, err := time.Parse(time.RFC3339Nano, values.Get(name))
	if err != nil {
		return at, contracts.QueryIssue(name, "a RFC 3339 time is required", contracts.RuleValidation)
	}
	return at.UTC(), nil
}

func meshService(r *http.Request, q *contracts.MeshQuery) error {
	id := r.PathValue("id")
	if id == "" {
		return nil
	}
	namespace, name, ok := contracts.ParseMeshServiceID(id)
	if !ok || (q.Namespace != "" && q.Namespace != namespace) {
		return contracts.ErrMeshService()
	}
	q.Namespace, q.Service = namespace, name
	return nil
}

func meshIdentity(r *http.Request, allowed []string) (contracts.MeshQuery, error) {
	tenant, err := tenantOf(r)
	if err != nil {
		return contracts.MeshQuery{}, err
	}
	if bad := contracts.ClosedQuery(r.URL.Query(), allowed); bad != nil {
		return contracts.MeshQuery{}, bad
	}
	return contracts.MeshQuery{TenantID: tenant, Platform: middleware.IsPlatformPrincipal(r), ClusterID: r.PathValue("clusterId")}, nil
}

func (h *MeshObservabilityHandler) query(r *http.Request, allowed []string) (contracts.MeshQuery, error) {
	q, err := meshIdentity(r, allowed)
	if err != nil {
		return q, err
	}
	values := r.URL.Query()
	q.Namespace, q.StepSeconds = values.Get(paramNamespace), h.base.limits.DefaultStepSeconds
	if q.Namespace != "" && !contracts.ValidMeshName(q.Namespace) {
		return q, contracts.QueryIssue(paramNamespace, "namespace must be a DNS label", contracts.RuleValidation)
	}
	if q.Service = values.Get(paramService); q.Service != "" && (q.Namespace == "" || !contracts.ValidMeshName(q.Service)) {
		return q, contracts.QueryIssue(paramService, "service must be a DNS label and needs namespace", contracts.RuleValidation)
	}
	if q.From, err = rfc3339(values, contracts.QueryParamFrom); err != nil {
		return q, err
	}
	if q.To, err = rfc3339(values, contracts.QueryParamTo); err != nil {
		return q, err
	}
	if raw := values.Get(paramStep); raw != "" {
		if q.StepSeconds, err = strconv.Atoi(raw); err != nil {
			return q, contracts.QueryIssue(paramStep, "stepSeconds must be an integer", contracts.RuleValidation)
		}
	}
	return q, meshService(r, &q)
}

func meshServe(h *MeshObservabilityHandler, allowed []string, load func(context.Context, *http.Request, contracts.MeshQuery) (any, *http.Request, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q contracts.MeshQuery
		err := fromAPI(r.Context(), func() (e error) {
			q, e = h.query(r, allowed)
			return
		})
		if err != nil {
			_ = fail(w, r, err)
			return
		}
		data, paged, err := load(r.Context(), r, q)
		if err != nil {
			_ = fail(w, r, pageError(err))
			return
		}
		w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
		middleware.WriteSuccessEnvelope(w, paged, http.StatusOK, data)
	}
}

func meshHash(r *http.Request) string {
	values := r.URL.Query()
	values.Del(contracts.QueryParamCursor)
	values.Del(contracts.QueryParamLimit)
	return middleware.BuildFilterHash("path="+r.URL.Path, values.Encode())
}

func (h *MeshObservabilityHandler) Series(signal string) http.HandlerFunc {
	return meshServe(h, seriesParams, func(ctx context.Context, r *http.Request, q contracts.MeshQuery) (any, *http.Request, error) {
		out, err := h.svc.Series(ctx, q, signal)
		return out, r, err
	})
}

func (h *MeshObservabilityHandler) Topology() http.HandlerFunc {
	return meshServe(h, topologyParams, func(ctx context.Context, r *http.Request, q contracts.MeshQuery) (any, *http.Request, error) {
		out, err := h.svc.Topology(ctx, q)
		return out, r, err
	})
}

func (h *MeshObservabilityHandler) Versions() http.HandlerFunc {
	return meshServe(h, listParams, func(ctx context.Context, r *http.Request, q contracts.MeshQuery) (any, *http.Request, error) {
		all, err := h.svc.Versions(ctx, q)
		if err != nil {
			return nil, r, err
		}
		return paginatedMesh(r, all, func(v contracts.MeshServiceVersion) string { return v.Version })
	})
}

func (h *MeshObservabilityHandler) Traces() http.HandlerFunc {
	return meshServe(h, traceParams, func(ctx context.Context, r *http.Request, q contracts.MeshQuery) (any, *http.Request, error) {
		all, err := h.svc.Traces(ctx, q)
		if err != nil {
			return nil, r, err
		}
		return paginatedMesh(r, all, func(v contracts.MeshTraceSummary) string { return v.TraceID })
	})
}

func paginatedMesh[T any](r *http.Request, all []T, key func(T) string) (any, *http.Request, error) {
	items, paged, err := paginate(r, all, key, meshHash(r))
	if err != nil {
		return nil, r, err
	}
	return items, paged, nil
}

func (h *MeshObservabilityHandler) logFilter(r *http.Request) (contracts.LogQuery, middleware.PageRequest, error) {
	values := r.URL.Query()
	out := contracts.LogQuery{Contains: values.Get(paramQuery), Level: values.Get(paramLevel)}
	if len(out.Contains) > h.base.limits.MaxSearchLength {
		return out, middleware.PageRequest{}, contracts.QueryIssue(paramQuery, "filter is longer than the maximum search length", contracts.RuleValidation)
	}
	if !slices.Contains(contracts.LogLevels(), out.Level) {
		return out, middleware.PageRequest{}, contracts.QueryIssue(paramLevel, "unknown level", contracts.RuleValidation)
	}
	page, err := middleware.ParsePageRequest(r, meshHash(r))
	if err != nil || page.LastID == "" {
		out.Limit = page.Limit
		return out, page, err
	}
	position, err := contracts.ParseLogPosition(page.LastID)
	if err != nil || page.SortKey != contracts.ListSortKey {
		return out, page, contracts.ErrCursor
	}
	out.Limit, out.After = page.Limit, &position
	return out, page, nil
}

func (h *MeshObservabilityHandler) Logs() http.HandlerFunc {
	return meshServe(h, logListParams, func(ctx context.Context, r *http.Request, q contracts.MeshQuery) (any, *http.Request, error) {
		filter, page, err := h.logFilter(r)
		if err != nil {
			return nil, r, err
		}
		found, err := h.svc.Logs(ctx, q, filter)
		if err != nil {
			return nil, r, err
		}
		meta := &types.PageMeta{HasMore: found.Next != nil}
		if meta.HasMore {
			meta.NextCursor = middleware.EncodeCursor(page.Tenant, page.FilterHash, contracts.ListSortKey, found.Next.Encode())
		}
		return contracts.ToMeshLogLines(found.Records), middleware.WithPageMeta(r, meta), nil
	})
}

func (h *MeshObservabilityHandler) Trace() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h.svc.CheckCluster(r.Context(), r.PathValue("clusterId")); err != nil {
			_ = fail(w, r, err)
			return
		}
		h.base.HandleGetTrace(w, r)
	}
}
