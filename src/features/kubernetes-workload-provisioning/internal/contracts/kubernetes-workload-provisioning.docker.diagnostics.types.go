/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER DIAGNOSTIC TYPES (V.3 role 04)

 1. Role:
    - Ping, container filesystem changes, image detail and disk usage of a registered Docker host.
 2. Invariants:
    - Image detail carries no environment or command: they may hold secrets. Zero inline comments below this header.
*/
package contracts

import "time"

const DockerPingOK = "OK"

type DockerPing struct {
	HostID string `json:"hostId"`
	Status string `json:"status"`
}

type ContainerChange struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

type ContainerChanges struct {
	Changes []ContainerChange `json:"changes"`
}

type DockerImageDetail struct {
	ID           string            `json:"id"`
	HostID       string            `json:"hostId"`
	RepoTags     []string          `json:"repoTags"`
	RepoDigests  []string          `json:"repoDigests"`
	SizeBytes    int64             `json:"sizeBytes"`
	Architecture string            `json:"architecture"`
	OS           string            `json:"os"`
	CreatedAt    time.Time         `json:"createdAt"`
	Labels       map[string]string `json:"labels"`
}

type DockerDiskUsageItem struct {
	Count     int   `json:"count"`
	SizeBytes int64 `json:"sizeBytes"`
}

type DockerDiskUsage struct {
	HostID     string              `json:"hostId"`
	LayersSize int64               `json:"layersSizeBytes"`
	Images     DockerDiskUsageItem `json:"images"`
	Containers DockerDiskUsageItem `json:"containers"`
	Volumes    DockerDiskUsageItem `json:"volumes"`
	BuildCache DockerDiskUsageItem `json:"buildCache"`
}
