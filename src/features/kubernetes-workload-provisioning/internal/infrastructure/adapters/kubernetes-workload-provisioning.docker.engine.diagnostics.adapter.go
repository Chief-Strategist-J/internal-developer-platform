/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER ENGINE DIAGNOSTICS (V.3 role 11)

 1. Role:
    - GET /_ping, /containers/{id}/changes, /images/{name}/json and /system/df.
 2. Invariants:
    - Uses the bounded transport of the engine adapter. A volume with unknown size adds nothing.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"net/http"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

var dockerChangeKinds = []string{"modified", "added", "deleted"}

func (a *DockerEngineAdapter) Ping(ctx context.Context, t contracts.DockerTarget) (contracts.DockerPing, error) {
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: "/_ping"}); err != nil {
		return contracts.DockerPing{}, err
	}
	return contracts.DockerPing{HostID: t.HostID, Status: contracts.DockerPingOK}, nil
}

func (a *DockerEngineAdapter) ContainerChanges(ctx context.Context, t contracts.DockerTarget, id string) (contracts.ContainerChanges, error) {
	var in []struct {
		Path string
		Kind int
	}
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: idPath("containers", id) + "/changes", out: &in}); err != nil {
		return contracts.ContainerChanges{}, err
	}
	out := contracts.ContainerChanges{Changes: make([]contracts.ContainerChange, 0, len(in))}
	for _, c := range in {
		if c.Kind >= 0 && c.Kind < len(dockerChangeKinds) {
			out.Changes = append(out.Changes, contracts.ContainerChange{Path: c.Path, Kind: dockerChangeKinds[c.Kind]})
		}
	}
	return out, nil
}

func (a *DockerEngineAdapter) InspectImage(ctx context.Context, t contracts.DockerTarget, id string) (contracts.DockerImageDetail, error) {
	var in struct {
		ID                    string `json:"Id"`
		RepoTags, RepoDigests []string
		Size                  int64
		Architecture, Os      string
		Created               time.Time
		Config                struct{ Labels map[string]string }
	}
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: idPath("images", id) + "/json", out: &in}); err != nil {
		return contracts.DockerImageDetail{}, err
	}
	return contracts.DockerImageDetail{
		ID: in.ID, HostID: t.HostID, RepoTags: in.RepoTags, RepoDigests: in.RepoDigests, SizeBytes: in.Size,
		Architecture: in.Architecture, OS: in.Os, CreatedAt: in.Created.UTC(), Labels: in.Config.Labels,
	}, nil
}

type engineDiskUsage struct {
	LayersSize int64
	Images     []struct{ Size int64 }
	Containers []struct{ SizeRw int64 }
	Volumes    []struct{ UsageData struct{ Size int64 } }
	BuildCache []struct{ Size int64 }
}

func (a *DockerEngineAdapter) DiskUsage(ctx context.Context, t contracts.DockerTarget) (contracts.DockerDiskUsage, error) {
	var in engineDiskUsage
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: "/system/df", out: &in}); err != nil {
		return contracts.DockerDiskUsage{}, err
	}
	out := contracts.DockerDiskUsage{HostID: t.HostID, LayersSize: in.LayersSize}
	for _, i := range in.Images {
		addUsage(&out.Images, i.Size)
	}
	for _, c := range in.Containers {
		addUsage(&out.Containers, c.SizeRw)
	}
	for _, v := range in.Volumes {
		addUsage(&out.Volumes, v.UsageData.Size)
	}
	for _, b := range in.BuildCache {
		addUsage(&out.BuildCache, b.Size)
	}
	return out, nil
}

func addUsage(item *contracts.DockerDiskUsageItem, size int64) {
	item.Count++
	item.SizeBytes += max(size, 0)
}
