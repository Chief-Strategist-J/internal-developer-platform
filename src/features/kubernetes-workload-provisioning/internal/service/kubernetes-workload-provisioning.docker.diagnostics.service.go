/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER DIAGNOSTICS SERVICE (V.3 role 06)

 1. Role:
    - Tenant-scoped reads of ping, container changes, image detail and disk usage.
 2. Invariants:
    - Object ids are validated before any engine call. Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
)

func (s *DockerService) Ping(ctx context.Context, tenant, hostID string) (contracts.DockerPing, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "Ping"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerPing, error) {
		return s.engine.Ping(c, t)
	})
}

func (s *DockerService) DiskUsage(ctx context.Context, tenant, hostID string) (contracts.DockerDiskUsage, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "DiskUsage"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerDiskUsage, error) {
		return s.engine.DiskUsage(c, t)
	})
}

func (s *DockerService) ContainerChanges(ctx context.Context, tenant, hostID, containerID string) (contracts.ContainerChanges, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ContainerChanges"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.ContainerChanges, error) {
		if err := rules.DockerValidateObjectID(containerID); err != nil {
			return contracts.ContainerChanges{}, err
		}
		return s.engine.ContainerChanges(c, t, containerID)
	})
}

func (s *DockerService) InspectImage(ctx context.Context, tenant, hostID, imageID string) (contracts.DockerImageDetail, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "InspectImage"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerImageDetail, error) {
		if err := rules.DockerValidateObjectID(imageID); err != nil {
			return contracts.DockerImageDetail{}, err
		}
		return s.engine.InspectImage(c, t, imageID)
	})
}
