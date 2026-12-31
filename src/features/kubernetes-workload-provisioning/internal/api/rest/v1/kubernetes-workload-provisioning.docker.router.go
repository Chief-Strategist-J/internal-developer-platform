/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER HOST ROUTER (V.3 role 15)

 1. Role:
    - Registers the 27 /api/v1/docker/hosts paths (34 operations) plus /api/v1/docker/settings (3 operations); reads need infrastructure:read, writes need infrastructure:write.
    - Reuses the cluster router guard, tracing and idempotency wrappers so both route families behave identically.
 2. Invariants:
    - POST and PATCH require an Idempotency-Key; DELETE accepts one. Paths come from system constants. Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type DockerRouter struct {
	base    *ClusterInfoRouter
	handler *DockerHandler
}

func NewDockerRouter(h *DockerHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *DockerRouter {
	return &DockerRouter{base: NewClusterInfoRouter(nil, rbac, idemp), handler: h}
}

type dockerRoute struct {
	method string
	write  bool
	idem   bool
	fn     http.HandlerFunc
}

func dockerGet(fn http.HandlerFunc) dockerRoute  { return dockerRoute{method: http.MethodGet, fn: fn} }
func dockerPost(fn http.HandlerFunc) dockerRoute { return dockerRoute{http.MethodPost, true, true, fn} }
func dockerPut(fn http.HandlerFunc) dockerRoute {
	return dockerRoute{http.MethodPut, true, true, dockerRequireKey(fn)}
}

// The contract requires a key on PUT and DELETE; the shared idempotency wrapper only insists on POST and PATCH.
func dockerRequireKey(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if middleware.ExtractIngressMetadata(req).IdempotencyKey == "" {
			middleware.WriteDomainError(w, req, sharedErrors.NewIdempotencyKeyMissingError("Idempotency-Key header is required"), http.StatusBadRequest)
			return
		}
		fn(w, req)
	}
}
func dockerPatch(fn http.HandlerFunc) dockerRoute {
	return dockerRoute{http.MethodPatch, true, true, fn}
}
func dockerDel(fn http.HandlerFunc) dockerRoute {
	return dockerRoute{http.MethodDelete, true, true, dockerRequireKey(fn)}
}

func (r *DockerRouter) handle(mux *http.ServeMux, path string, routes ...dockerRoute) {
	byMethod := make(map[string]http.HandlerFunc, len(routes))
	allowed := make([]string, 0, len(routes))
	for _, rt := range routes {
		action := authz.ActionRead
		if rt.write {
			action = authz.ActionWrite
		}
		fn := r.base.traced(path, rt.fn)
		if rt.idem {
			fn = r.base.idem(path, fn)
		}
		byMethod[rt.method] = r.base.guard(action, fn)
		allowed = append(allowed, rt.method)
	}
	mux.HandleFunc(path, func(w http.ResponseWriter, req *http.Request) {
		if fn, ok := byMethod[req.Method]; ok {
			fn(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, allowed...)
	})
}

func (r *DockerRouter) RegisterRoutes(mux *http.ServeMux) {
	h := r.handler
	r.handle(mux, constants.EndpointDockerHosts, dockerGet(h.ListHosts), dockerPost(h.RegisterHost))
	r.handle(mux, constants.EndpointDockerHostByID, dockerGet(h.GetHost), dockerPatch(h.UpdateHost), dockerDel(h.DeleteHost))
	r.handle(mux, constants.EndpointDockerHostConnect, dockerPost(h.ConnectHost))
	r.handle(mux, constants.EndpointDockerHostInfo, dockerGet(h.HostInfo))
	r.handle(mux, constants.EndpointDockerHostVersion, dockerGet(h.HostVersion))
	r.handle(mux, constants.EndpointDockerHostStats, dockerGet(h.HostStats))
	r.handle(mux, constants.EndpointDockerHostPing, dockerGet(h.Ping))
	r.handle(mux, constants.EndpointDockerHostDiskUsage, dockerGet(h.DiskUsage))
	r.handle(mux, constants.EndpointDockerContainerChanges, dockerGet(h.ContainerChanges))
	r.handle(mux, constants.EndpointDockerHostEvents, dockerGet(h.HostEvents))
	r.handle(mux, constants.EndpointDockerSettings, dockerGet(h.GetSettings), dockerPut(h.PutSettings), dockerDel(h.ResetSettings))
	r.registerContainerRoutes(mux)
	r.registerResourceRoutes(mux)
}

func (r *DockerRouter) registerContainerRoutes(mux *http.ServeMux) {
	h := r.handler
	r.handle(mux, constants.EndpointDockerContainers, dockerGet(h.ListContainers), dockerPost(h.CreateContainer))
	r.handle(mux, constants.EndpointDockerContainerByID, dockerGet(h.GetContainer), dockerDel(h.DeleteContainer))
	r.handle(mux, constants.EndpointDockerContainerStart, dockerPost(h.StartContainer))
	r.handle(mux, constants.EndpointDockerContainerStop, dockerPost(h.StopContainer))
	r.handle(mux, constants.EndpointDockerContainerRestart, dockerPost(h.RestartContainer))
	r.handle(mux, constants.EndpointDockerContainerKill, dockerPost(h.KillContainer))
	r.handle(mux, constants.EndpointDockerContainerRename, dockerPost(h.RenameContainer))
	r.handle(mux, constants.EndpointDockerContainerLogs, dockerGet(h.ContainerLogs))
	r.handle(mux, constants.EndpointDockerContainerStats, dockerGet(h.ContainerStats))
	r.handle(mux, constants.EndpointDockerContainerTop, dockerGet(h.ContainerTop))
	r.handle(mux, constants.EndpointDockerContainerInspect, dockerGet(h.InspectContainer))
}

func (r *DockerRouter) registerResourceRoutes(mux *http.ServeMux) {
	h := r.handler
	r.handle(mux, constants.EndpointDockerNetworks, dockerGet(h.ListNetworks), dockerPost(h.CreateNetwork))
	r.handle(mux, constants.EndpointDockerNetworkByID, dockerGet(h.GetNetwork), dockerDel(h.DeleteNetwork))
	r.handle(mux, constants.EndpointDockerNetworkConnect, dockerPost(h.ConnectNetwork))
	r.handle(mux, constants.EndpointDockerNetworkDisconnect, dockerPost(h.DisconnectNetwork))
	r.handle(mux, constants.EndpointDockerVolumes, dockerGet(h.ListVolumes), dockerPost(h.CreateVolume))
	r.handle(mux, constants.EndpointDockerVolumeByID, dockerGet(h.GetVolume), dockerDel(h.DeleteVolume))
	r.handle(mux, constants.EndpointDockerImages, dockerGet(h.ListImages))
	r.handle(mux, constants.EndpointDockerImagePull, dockerPost(h.PullImage))
	r.handle(mux, constants.EndpointDockerImageByID, dockerGet(h.GetImage), dockerDel(h.DeleteImage))
}
