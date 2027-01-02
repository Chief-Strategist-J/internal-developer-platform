/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER HOST PORTS (V.3 role 08)

 1. Role:
    - DockerHostStorePort persists the per-tenant Docker host registry; DockerEnginePort talks to a registered host's Docker Engine HTTP API;
    DockerSecretPort resolves secrets-management references; the two guards are optional cross-feature checks.
 2. Invariants:
    - Store writes are optimistic (expected version) and commit the domain event in the same transaction.
    - Engine calls are always addressed by an explicit DockerTarget; no connection state is shared between tenants.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

type DockerHostStorePort interface {
	Get(ctx context.Context, tenantID, hostID string) (*contracts.DockerHost, error)
	List(ctx context.Context, tenantID string, filter contracts.DockerHostFilter, limit int) ([]contracts.DockerHost, bool, error)
	Create(ctx context.Context, host contracts.DockerHost, evt *contracts.ClusterEvent) error
	Save(ctx context.Context, host contracts.DockerHost, expectedVersion int64, evt *contracts.ClusterEvent) (contracts.DockerHost, error)
	Delete(ctx context.Context, tenantID, hostID string, expectedVersion int64, evt *contracts.ClusterEvent) error
}

type DockerSettingsStorePort interface {
	Get(ctx context.Context, tenantID string) (*contracts.DockerSettingsRow, error)
	Create(ctx context.Context, row contracts.DockerSettingsRow) (contracts.DockerSettingsRow, error)
	Save(ctx context.Context, row contracts.DockerSettingsRow, expectedVersion int64) (contracts.DockerSettingsRow, error)
	Delete(ctx context.Context, tenantID string, expectedVersion int64) error
}

type DockerSecretPort interface {
	Resolve(ctx context.Context, tenantID string, ref contracts.SecretRef) (string, error)
}

type DockerImageAdmissionPort interface {
	CheckImageAdmission(ctx context.Context, tenantID, namespace, repo, digest string) (bool, string, error)
}

type DockerVolumeApprovalPort interface {
	IsVolumeDeletionApproved(ctx context.Context, tenantID, approvalID, hostID, volumeName string) (bool, error)
}

type DockerEnginePort interface {
	Info(ctx context.Context, t contracts.DockerTarget) (contracts.DockerHostInfo, error)
	Version(ctx context.Context, t contracts.DockerTarget) (contracts.DockerHostVersion, error)
	Events(ctx context.Context, t contracts.DockerTarget, q contracts.DockerEventQuery) ([]contracts.DockerEvent, bool, error)

	ListContainers(ctx context.Context, t contracts.DockerTarget) ([]contracts.DockerContainer, error)
	InspectContainer(ctx context.Context, t contracts.DockerTarget, id string) (contracts.ContainerInspect, error)
	CreateContainer(ctx context.Context, t contracts.DockerTarget, spec contracts.DockerContainerSpec) (string, error)
	StartContainer(ctx context.Context, t contracts.DockerTarget, id string) error
	StopContainer(ctx context.Context, t contracts.DockerTarget, id string, timeoutSeconds int) error
	RestartContainer(ctx context.Context, t contracts.DockerTarget, id string, timeoutSeconds int) error
	KillContainer(ctx context.Context, t contracts.DockerTarget, id, signal string) error
	RenameContainer(ctx context.Context, t contracts.DockerTarget, id, name string) error
	RemoveContainer(ctx context.Context, t contracts.DockerTarget, id string, force bool) error
	ContainerLogs(ctx context.Context, t contracts.DockerTarget, id string, q contracts.DockerLogQuery) ([]contracts.LogLine, bool, error)
	ContainerStats(ctx context.Context, t contracts.DockerTarget, id string) (contracts.ContainerStats, error)
	ContainerTop(ctx context.Context, t contracts.DockerTarget, id string) (contracts.ContainerTop, error)

	ListNetworks(ctx context.Context, t contracts.DockerTarget) ([]contracts.DockerNetwork, error)
	InspectNetwork(ctx context.Context, t contracts.DockerTarget, id string) (contracts.DockerNetwork, error)
	CreateNetwork(ctx context.Context, t contracts.DockerTarget, spec contracts.DockerNetworkSpec) (string, error)
	RemoveNetwork(ctx context.Context, t contracts.DockerTarget, id string) error
	ConnectNetwork(ctx context.Context, t contracts.DockerTarget, id, containerID string, aliases []string) error
	DisconnectNetwork(ctx context.Context, t contracts.DockerTarget, id, containerID string, force bool) error

	ListVolumes(ctx context.Context, t contracts.DockerTarget) ([]contracts.DockerVolume, error)
	InspectVolume(ctx context.Context, t contracts.DockerTarget, name string) (contracts.DockerVolume, error)
	CreateVolume(ctx context.Context, t contracts.DockerTarget, spec contracts.DockerVolumeSpec) (contracts.DockerVolume, error)
	RemoveVolume(ctx context.Context, t contracts.DockerTarget, name string) error

	ListImages(ctx context.Context, t contracts.DockerTarget) ([]contracts.HostImage, error)
	PullImage(ctx context.Context, t contracts.DockerTarget, reference, platform string) error
	RemoveImage(ctx context.Context, t contracts.DockerTarget, id string, force bool) error

	Ping(ctx context.Context, t contracts.DockerTarget) (contracts.DockerPing, error)
	DiskUsage(ctx context.Context, t contracts.DockerTarget) (contracts.DockerDiskUsage, error)
	ContainerChanges(ctx context.Context, t contracts.DockerTarget, id string) (contracts.ContainerChanges, error)
	InspectImage(ctx context.Context, t contracts.DockerTarget, id string) (contracts.DockerImageDetail, error)
}
