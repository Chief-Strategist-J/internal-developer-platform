/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER CONTAINER, NETWORK, VOLUME AND IMAGE REST HANDLERS (V.3 role 15)

 1. Role:
    - HTTP handlers of the per-host container, network, volume and image operations of the Docker host API.
 2. Invariants:
    - Object ids come from the path only; query flags are parsed strictly; every failure is Problem Details.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"strconv"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func dockerObjectID(r *http.Request, key string) string { return r.PathValue(key) }

func (h *DockerHandler) ListContainers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := service.DockerContainerFilter{State: q.Get(contracts.QueryDockerState), AppID: q.Get(contracts.QueryDockerAppID)}
	dockerList(w, r, f.State+"|"+f.AppID, func(c contracts.DockerContainer) string { return c.ID },
		func(ctx context.Context, tenant, hostID string) (contracts.ListPage[contracts.DockerContainer], error) {
			return h.svc.ListContainers(ctx, tenant, hostID, f)
		})
}

func (h *DockerHandler) CreateContainer(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusCreated, true, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.CreateContainerRequest) (contracts.DockerContainer, error) {
		return h.svc.CreateContainer(ctx, who, hostID, req)
	})
}

func (h *DockerHandler) GetContainer(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, func(ctx context.Context, tenant, hostID string) (contracts.DockerContainer, error) {
		return h.svc.GetContainer(ctx, tenant, hostID, dockerObjectID(r, contracts.PathContainerID))
	})
}

func (h *DockerHandler) InspectContainer(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, func(ctx context.Context, tenant, hostID string) (contracts.ContainerInspect, error) {
		return h.svc.InspectContainer(ctx, tenant, hostID, dockerObjectID(r, contracts.PathContainerID))
	})
}

func (h *DockerHandler) DeleteContainer(w http.ResponseWriter, r *http.Request) {
	force, ok := dockerQueryBool(w, r, contracts.QueryDockerForce)
	if !ok {
		return
	}
	dockerDelete(w, r, func(ctx context.Context, who service.CreateActor, hostID string) error {
		return h.svc.DeleteContainer(ctx, who.TenantID, hostID, dockerObjectID(r, contracts.PathContainerID), force)
	})
}

func (h *DockerHandler) StartContainer(w http.ResponseWriter, r *http.Request) {
	dockerWrite(w, r, http.StatusOK, func(ctx context.Context, who service.CreateActor, hostID string) (contracts.DockerContainer, error) {
		return h.svc.StartContainer(ctx, who, hostID, dockerObjectID(r, contracts.PathContainerID))
	})
}

func (h *DockerHandler) StopContainer(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusOK, false, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.StopContainerRequest) (contracts.DockerContainer, error) {
		return h.svc.StopContainer(ctx, who, hostID, dockerObjectID(r, contracts.PathContainerID), req)
	})
}

func (h *DockerHandler) RestartContainer(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusOK, false, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.StopContainerRequest) (contracts.DockerContainer, error) {
		return h.svc.RestartContainer(ctx, who, hostID, dockerObjectID(r, contracts.PathContainerID), req)
	})
}

func (h *DockerHandler) KillContainer(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusOK, false, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.KillContainerRequest) (contracts.DockerContainer, error) {
		return h.svc.KillContainer(ctx, who, hostID, dockerObjectID(r, contracts.PathContainerID), req)
	})
}

func (h *DockerHandler) RenameContainer(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusOK, true, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.RenameContainerRequest) (contracts.DockerContainer, error) {
		return h.svc.RenameContainer(ctx, who.TenantID, hostID, dockerObjectID(r, contracts.PathContainerID), req)
	})
}

func (h *DockerHandler) ContainerLogs(w http.ResponseWriter, r *http.Request) {
	since, ok := dockerQueryTime(w, r, contracts.QueryDockerSince)
	if !ok {
		return
	}
	follow, ok := dockerQueryBool(w, r, contracts.QueryDockerFollow)
	if !ok {
		return
	}
	q := r.URL.Query()
	req := service.DockerLogRequest{Since: since, Stream: q.Get(contracts.QueryDockerStream), Follow: follow}
	if raw := q.Get(contracts.QueryDockerTail); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			middleware.WriteApplicationProblem(w, r, sharedErrors.NewValidationError("tail must be an integer").AtQuery("tail"))
			return
		}
		req.Tail = &n
	}
	dockerList(w, r, q.Get(contracts.QueryDockerSince)+"|"+req.Stream+"|"+q.Get(contracts.QueryDockerTail),
		func(l contracts.LogLine) string { return strconv.FormatInt(l.Sequence, 10) },
		func(ctx context.Context, tenant, hostID string) (contracts.ListPage[contracts.LogLine], error) {
			return h.svc.ContainerLogs(ctx, tenant, hostID, dockerObjectID(r, contracts.PathContainerID), req)
		})
}

func (h *DockerHandler) ContainerStats(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, func(ctx context.Context, tenant, hostID string) (contracts.ContainerStats, error) {
		return h.svc.ContainerStats(ctx, tenant, hostID, dockerObjectID(r, contracts.PathContainerID))
	})
}

func (h *DockerHandler) ContainerTop(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, func(ctx context.Context, tenant, hostID string) (contracts.ContainerTop, error) {
		return h.svc.ContainerTop(ctx, tenant, hostID, dockerObjectID(r, contracts.PathContainerID))
	})
}

func (h *DockerHandler) ListNetworks(w http.ResponseWriter, r *http.Request) {
	dockerList(w, r, contracts.PathNetworkID, func(n contracts.DockerNetwork) string { return n.ID }, h.svc.ListNetworks)
}

func (h *DockerHandler) CreateNetwork(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusCreated, true, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.CreateNetworkRequest) (contracts.DockerNetwork, error) {
		return h.svc.CreateNetwork(ctx, who.TenantID, hostID, req)
	})
}

func (h *DockerHandler) GetNetwork(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, func(ctx context.Context, tenant, hostID string) (contracts.DockerNetwork, error) {
		return h.svc.GetNetwork(ctx, tenant, hostID, dockerObjectID(r, contracts.PathNetworkID))
	})
}

func (h *DockerHandler) DeleteNetwork(w http.ResponseWriter, r *http.Request) {
	dockerDelete(w, r, func(ctx context.Context, who service.CreateActor, hostID string) error {
		return h.svc.DeleteNetwork(ctx, who.TenantID, hostID, dockerObjectID(r, contracts.PathNetworkID))
	})
}

func (h *DockerHandler) ConnectNetwork(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusOK, true, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.ConnectNetworkRequest) (contracts.DockerNetwork, error) {
		return h.svc.ConnectNetwork(ctx, who.TenantID, hostID, dockerObjectID(r, contracts.PathNetworkID), req)
	})
}

func (h *DockerHandler) DisconnectNetwork(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusOK, true, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.DisconnectNetworkRequest) (contracts.DockerNetwork, error) {
		return h.svc.DisconnectNetwork(ctx, who.TenantID, hostID, dockerObjectID(r, contracts.PathNetworkID), req)
	})
}

func (h *DockerHandler) ListVolumes(w http.ResponseWriter, r *http.Request) {
	dockerList(w, r, contracts.PathVolumeID, func(v contracts.DockerVolume) string { return v.ID }, h.svc.ListVolumes)
}

func (h *DockerHandler) CreateVolume(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusCreated, true, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.CreateVolumeRequest) (contracts.DockerVolume, error) {
		return h.svc.CreateVolume(ctx, who.TenantID, hostID, req)
	})
}

func (h *DockerHandler) GetVolume(w http.ResponseWriter, r *http.Request) {
	dockerRead(w, r, func(ctx context.Context, tenant, hostID string) (contracts.DockerVolume, error) {
		return h.svc.GetVolume(ctx, tenant, hostID, dockerObjectID(r, contracts.PathVolumeID))
	})
}

func (h *DockerHandler) DeleteVolume(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dockerDelete(w, r, func(ctx context.Context, who service.CreateActor, hostID string) error {
		return h.svc.DeleteVolume(ctx, who.TenantID, hostID, service.DockerDeleteVolumeRequest{
			VolumeID:    dockerObjectID(r, contracts.PathVolumeID),
			ConfirmName: q.Get(contracts.QueryDockerConfirmName),
			ApprovalID:  q.Get(contracts.QueryDockerApprovalID),
		})
	})
}

func (h *DockerHandler) ListImages(w http.ResponseWriter, r *http.Request) {
	dockerList(w, r, contracts.PathImageID, func(i contracts.HostImage) string { return i.ID }, h.svc.ListImages)
}

func (h *DockerHandler) PullImage(w http.ResponseWriter, r *http.Request) {
	dockerBody(w, r, http.StatusAccepted, true, func(ctx context.Context, who service.CreateActor, hostID string, req contracts.PullImageRequest) (contracts.AsyncOperation, error) {
		op, err := h.svc.PullImage(ctx, who, hostID, req)
		if err == nil {
			w.Header().Set(constants.HeaderLocation, dockerImagesListPath(r))
		}
		return op, err
	})
}

func (h *DockerHandler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	force, ok := dockerQueryBool(w, r, contracts.QueryDockerForce)
	if !ok {
		return
	}
	dockerDelete(w, r, func(ctx context.Context, who service.CreateActor, hostID string) error {
		return h.svc.DeleteImage(ctx, who.TenantID, hostID, dockerObjectID(r, contracts.PathImageID), force)
	})
}
