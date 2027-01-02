/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER DIAGNOSTICS HANDLER (V.3 role 02)

 1. Role:
    - HTTP reads of ping, container changes, image detail and disk usage.
 2. Invariants:
    - Same tenant and error handling as the other Docker reads. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (h *DockerHandler) Ping(w http.ResponseWriter, r *http.Request) {
	if !noQuery(w, r) {
		return
	}
	dockerRead(w, r, h.svc.Ping)
}

func (h *DockerHandler) DiskUsage(w http.ResponseWriter, r *http.Request) {
	if !noQuery(w, r) {
		return
	}
	dockerRead(w, r, h.svc.DiskUsage)
}

func (h *DockerHandler) ContainerChanges(w http.ResponseWriter, r *http.Request) {
	if !noQuery(w, r) {
		return
	}
	dockerRead(w, r, func(ctx context.Context, tenant, hostID string) (contracts.ContainerChanges, error) {
		return h.svc.ContainerChanges(ctx, tenant, hostID, dockerObjectID(r, contracts.PathContainerID))
	})
}

func (h *DockerHandler) GetImage(w http.ResponseWriter, r *http.Request) {
	if !noQuery(w, r) {
		return
	}
	dockerRead(w, r, func(ctx context.Context, tenant, hostID string) (contracts.DockerImageDetail, error) {
		return h.svc.InspectImage(ctx, tenant, hostID, dockerObjectID(r, contracts.PathImageID))
	})
}

func noQuery(w http.ResponseWriter, r *http.Request) bool {
	if len(r.URL.Query()) == 0 {
		return true
	}
	middleware.WriteApplicationProblem(w, r, sharedErrors.NewValidationError("this route takes no query parameters"))
	return false
}
