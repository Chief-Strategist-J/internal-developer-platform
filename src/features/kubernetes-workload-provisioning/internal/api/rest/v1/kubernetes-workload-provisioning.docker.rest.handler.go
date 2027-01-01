/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER HOST REST HANDLERS (V.3 role 15)

 1. Role:
    - HTTP handlers of the /api/v1/docker/hosts operations: host registry, engine views, containers, networks, volumes and images.
 2. Invariants:
    - Closed-schema JSON decoding, tenant from the verified principal only, Problem Details on every failure.
    - Host reads carry the version ETag; PATCH and DELETE of a host require If-Match; deletes answer 204; an image pull answers 202 with Location.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"path"
	"strconv"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type DockerHandler struct {
	svc *service.DockerService
}

func NewDockerHandler(svc *service.DockerService) *DockerHandler {
	return &DockerHandler{svc: svc}
}

func dockerFail(w http.ResponseWriter, r *http.Request, err error) {
	middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
}

func dockerNoContent(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	hdr := w.Header()
	hdr.Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	for name, value := range map[string]string{constants.HeaderXTraceID: meta.TraceID, constants.HeaderXRequestID: meta.RequestID, constants.HeaderXCorrelationID: meta.CorrelationID} {
		if value != "" {
			hdr.Set(name, value)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func dockerHostID(r *http.Request) string { return r.PathValue(contracts.PathHostID) }

func dockerRead[T any](w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, tenant, hostID string) (T, error)) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := fn(r.Context(), tenant, dockerHostID(r))
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	writeRead(w, r, out)
}

func dockerList[T any](w http.ResponseWriter, r *http.Request, filter string, id func(T) string, fn func(ctx context.Context, tenant, hostID string) (contracts.ListPage[T], error)) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	page, err := fn(r.Context(), tenant, dockerHostID(r))
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	writePage(w, r, page, id, middleware.BuildFilterHash(filter))
}

func dockerWrite[T any](w http.ResponseWriter, r *http.Request, status int, fn func(ctx context.Context, who service.CreateActor, hostID string) (T, error)) {
	who, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	out, err := fn(r.Context(), who, dockerHostID(r))
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, status, out)
}

func dockerBody[Req, T any](w http.ResponseWriter, r *http.Request, status int, required bool, fn func(ctx context.Context, who service.CreateActor, hostID string, req Req) (T, error)) {
	who, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req Req
	if required {
		if st, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, st, code, err.Error())
			return
		}
	} else if !decodeBodyOrEmpty(w, r, &req) {
		return
	}
	out, err := fn(r.Context(), who, dockerHostID(r), req)
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, status, out)
}

func dockerDelete(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, who service.CreateActor, hostID string) error) {
	who, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	if err := fn(r.Context(), who, dockerHostID(r)); err != nil {
		dockerFail(w, r, err)
		return
	}
	dockerNoContent(w, r)
}

func dockerQueryTime(w http.ResponseWriter, r *http.Request, key string) (*time.Time, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil, true
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewValidationError(key+" must be an RFC 3339 date-time").AtQuery(key))
		return nil, false
	}
	return &t, true
}

func dockerQueryBool(w http.ResponseWriter, r *http.Request, key string) (bool, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return false, true
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewValidationError(key+" must be a boolean").AtQuery(key))
		return false, false
	}
	return v, true
}

func dockerHostVersioned(w http.ResponseWriter, r *http.Request, status int, h contracts.DockerHost) {
	middleware.WriteVersionedSuccessEnvelope(w, r, status, h, h.Version)
}

func (h *DockerHandler) ListHosts(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	filter := contracts.DockerHostFilter{Status: q.Get(contracts.QueryDockerStatus), Label: q.Get(contracts.QueryDockerLabel)}
	page, err := h.svc.ListHosts(r.Context(), tenant, filter)
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	writePage(w, r, page, func(x contracts.DockerHost) string { return x.ID }, middleware.BuildFilterHash(filter.Status, filter.Label))
}

func (h *DockerHandler) RegisterHost(w http.ResponseWriter, r *http.Request) {
	who, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.RegisterDockerHostRequest
	if st, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, st, code, err.Error())
		return
	}
	out, err := h.svc.RegisterHost(r.Context(), who, req)
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	dockerHostVersioned(w, r, http.StatusCreated, out)
}

func (h *DockerHandler) GetHost(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetHost(r.Context(), tenant, dockerHostID(r))
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	dockerHostVersioned(w, r, http.StatusOK, out)
}

func (h *DockerHandler) UpdateHost(w http.ResponseWriter, r *http.Request) {
	who, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.UpdateDockerHostRequest
	if st, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
		middleware.WriteProblem(w, r, st, code, err.Error())
		return
	}
	out, err := h.svc.UpdateHost(r.Context(), who, dockerHostID(r), r.Header.Get(constants.HeaderIfMatch), req)
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	dockerHostVersioned(w, r, http.StatusOK, out)
}

func (h *DockerHandler) DeleteHost(w http.ResponseWriter, r *http.Request) {
	dockerDelete(w, r, func(ctx context.Context, who service.CreateActor, hostID string) error {
		return h.svc.DeleteHost(ctx, who, hostID, r.Header.Get(constants.HeaderIfMatch))
	})
}

func (h *DockerHandler) ConnectHost(w http.ResponseWriter, r *http.Request) {
	who, ok := clusterActorChecked(w, r)
	if !ok {
		return
	}
	var req contracts.ConnectDockerHostRequest
	if !decodeBodyOrEmpty(w, r, &req) {
		return
	}
	out, err := h.svc.ConnectHost(r.Context(), who, dockerHostID(r), req)
	if err != nil {
		dockerFail(w, r, err)
		return
	}
	dockerHostVersioned(w, r, http.StatusOK, out)
}

func (h *DockerHandler) HostInfo(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, h.svc.HostInfo)
}

func (h *DockerHandler) HostVersion(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, h.svc.HostVersion)
}

func (h *DockerHandler) HostStats(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, h.svc.HostStats)
}

func (h *DockerHandler) HostEvents(w http.ResponseWriter, r *http.Request) {
	since, ok := dockerQueryTime(w, r, contracts.QueryDockerSince)
	if !ok {
		return
	}
	until, ok := dockerQueryTime(w, r, contracts.QueryDockerUntil)
	if !ok {
		return
	}
	evtType := r.URL.Query().Get(contracts.QueryDockerType)
	dockerList(w, r, evtType+r.URL.Query().Get(contracts.QueryDockerSince)+r.URL.Query().Get(contracts.QueryDockerUntil),
		func(e contracts.DockerEvent) string { return e.ID },
		func(ctx context.Context, tenant, hostID string) (contracts.ListPage[contracts.DockerEvent], error) {
			return h.svc.HostEvents(ctx, tenant, hostID, service.DockerHostEventFilter{Since: since, Until: until, EvtType: evtType})
		})
}

func dockerImagesListPath(r *http.Request) string { return path.Dir(r.URL.Path) }
