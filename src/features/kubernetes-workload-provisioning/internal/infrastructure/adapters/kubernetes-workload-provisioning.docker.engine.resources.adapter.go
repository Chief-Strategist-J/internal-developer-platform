/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER ENGINE NETWORK, VOLUME AND IMAGE CALLS (V.3 role 11)

 1. Role:
    - Network, volume and image half of DockerEnginePort, mapping Docker Engine JSON to the typed API contracts.
 2. Invariants:
    - Volumes are never created with host paths; removal of volumes and images is always an explicit call.
    - A pull is read to the end of the engine progress stream and fails on the first error record.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type engineNetwork struct {
	ID, Name, Driver, Scope string
	Internal, Attachable    bool
	Created                 string
	Labels                  map[string]string
	IPAM                    struct {
		Config []struct{ Subnet, Gateway string }
	}
	Containers map[string]struct{ Name, IPv4Address string }
}

func mapNetwork(n engineNetwork) contracts.DockerNetwork {
	out := contracts.DockerNetwork{
		ID: n.ID, Name: n.Name, Driver: n.Driver, Scope: n.Scope, Internal: n.Internal, Attachable: n.Attachable, Labels: n.Labels,
	}
	if c := parseEngineTime(n.Created); c != nil {
		out.CreatedAt = *c
	}
	if len(n.IPAM.Config) > 0 {
		out.Subnet, out.Gateway = n.IPAM.Config[0].Subnet, n.IPAM.Config[0].Gateway
	}
	for id, c := range n.Containers {
		out.Containers = append(out.Containers, contracts.DockerNetworkContainer{ContainerID: id, Name: c.Name, IPv4Address: c.IPv4Address})
	}
	return out
}

func (a *DockerEngineAdapter) ListNetworks(ctx context.Context, t contracts.DockerTarget) ([]contracts.DockerNetwork, error) {
	var in []engineNetwork
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: "/networks", out: &in}); err != nil {
		return nil, err
	}
	out := make([]contracts.DockerNetwork, 0, len(in))
	for _, n := range in {
		out = append(out, mapNetwork(n))
	}
	return out, nil
}

func (a *DockerEngineAdapter) InspectNetwork(ctx context.Context, t contracts.DockerTarget, id string) (contracts.DockerNetwork, error) {
	var in engineNetwork
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: idPath("networks", id), out: &in}); err != nil {
		return contracts.DockerNetwork{}, err
	}
	return mapNetwork(in), nil
}

type engineIPAMConfig struct{ Subnet, Gateway string }

func (a *DockerEngineAdapter) CreateNetwork(ctx context.Context, t contracts.DockerTarget, spec contracts.DockerNetworkSpec) (string, error) {
	body := struct {
		Name, Driver         string
		Internal, Attachable bool
		CheckDuplicate       bool
		Labels               map[string]string
		IPAM                 *struct{ Config []engineIPAMConfig } `json:",omitempty"`
	}{Name: spec.Name, Driver: spec.Driver, Internal: spec.Internal, Attachable: spec.Attachable, CheckDuplicate: true, Labels: spec.Labels}
	if spec.Subnet != "" || spec.Gateway != "" {
		body.IPAM = &struct{ Config []engineIPAMConfig }{Config: []engineIPAMConfig{{Subnet: spec.Subnet, Gateway: spec.Gateway}}}
	}
	var out struct{ ID string }
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodPost, path: "/networks/create", in: body, out: &out}); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (a *DockerEngineAdapter) RemoveNetwork(ctx context.Context, t contracts.DockerTarget, id string) error {
	return a.do(ctx, engineRequest{target: t, method: http.MethodDelete, path: idPath("networks", id)})
}

func (a *DockerEngineAdapter) ConnectNetwork(ctx context.Context, t contracts.DockerTarget, id, containerID string, aliases []string) error {
	body := struct {
		Container      string
		EndpointConfig struct{ Aliases []string }
	}{Container: containerID}
	body.EndpointConfig.Aliases = aliases
	return a.do(ctx, engineRequest{target: t, method: http.MethodPost, path: idPath("networks", id) + "/connect", in: body})
}

func (a *DockerEngineAdapter) DisconnectNetwork(ctx context.Context, t contracts.DockerTarget, id, containerID string, force bool) error {
	body := struct {
		Container string
		Force     bool
	}{Container: containerID, Force: force}
	return a.do(ctx, engineRequest{target: t, method: http.MethodPost, path: idPath("networks", id) + "/disconnect", in: body})
}

type engineVolume struct {
	Name, Driver, CreatedAt string
	Labels                  map[string]string
	UsageData               *struct{ Size int64 }
}

func mapVolume(v engineVolume, appIDLabelKey string) contracts.DockerVolume {
	out := contracts.DockerVolume{ID: v.Name, Name: v.Name, Driver: v.Driver, Retained: true, Labels: v.Labels, AppID: v.Labels[appIDLabelKey]}
	if c := parseEngineTime(v.CreatedAt); c != nil {
		out.CreatedAt = *c
	}
	if v.UsageData != nil && v.UsageData.Size > 0 {
		out.SizeBytes = v.UsageData.Size
	}
	return out
}

func (a *DockerEngineAdapter) ListVolumes(ctx context.Context, t contracts.DockerTarget) ([]contracts.DockerVolume, error) {
	var in struct{ Volumes []engineVolume }
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: "/volumes", out: &in}); err != nil {
		return nil, err
	}
	out := make([]contracts.DockerVolume, 0, len(in.Volumes))
	for _, v := range in.Volumes {
		out = append(out, mapVolume(v, t.Settings.AppIDLabelKey))
	}
	return out, nil
}

func (a *DockerEngineAdapter) InspectVolume(ctx context.Context, t contracts.DockerTarget, name string) (contracts.DockerVolume, error) {
	var in engineVolume
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: idPath("volumes", name), out: &in}); err != nil {
		return contracts.DockerVolume{}, err
	}
	return mapVolume(in, t.Settings.AppIDLabelKey), nil
}

func (a *DockerEngineAdapter) CreateVolume(ctx context.Context, t contracts.DockerTarget, spec contracts.DockerVolumeSpec) (contracts.DockerVolume, error) {
	body := struct {
		Name, Driver string
		DriverOpts   map[string]string
		Labels       map[string]string
	}{Name: spec.Name, Driver: spec.Driver, DriverOpts: spec.DriverOptions, Labels: spec.Labels}
	var in engineVolume
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodPost, path: "/volumes/create", in: body, out: &in}); err != nil {
		return contracts.DockerVolume{}, err
	}
	return mapVolume(in, t.Settings.AppIDLabelKey), nil
}

func (a *DockerEngineAdapter) RemoveVolume(ctx context.Context, t contracts.DockerTarget, name string) error {
	return a.do(ctx, engineRequest{target: t, method: http.MethodDelete, path: idPath("volumes", name)})
}

func (a *DockerEngineAdapter) ListImages(ctx context.Context, t contracts.DockerTarget) ([]contracts.HostImage, error) {
	var in []struct {
		ID                    string
		RepoTags, RepoDigests []string
		Size, Created         int64
		Containers            int
	}
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: "/images/json", out: &in}); err != nil {
		return nil, err
	}
	out := make([]contracts.HostImage, 0, len(in))
	for _, i := range in {
		tags := i.RepoTags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, contracts.HostImage{
			ID: i.ID, RepoTags: tags, RepoDigests: i.RepoDigests, SizeBytes: i.Size, ContainerCount: max(i.Containers, 0), CreatedAt: time.Unix(i.Created, 0).UTC(),
		})
	}
	return out, nil
}

func (a *DockerEngineAdapter) PullImage(ctx context.Context, t contracts.DockerTarget, reference, platform string) error {
	params := url.Values{"fromImage": {reference}}
	if platform != "" {
		params.Set("platform", platform)
	}
	return a.stream(ctx, engineRequest{target: t, method: http.MethodPost, path: "/images/create", query: params}, drainPull(a.params.MaxResponseBytes))
}

func drainPull(limit int64) func(io.Reader) error {
	return func(body io.Reader) error {
		dec := json.NewDecoder(io.LimitReader(body, limit))
		for {
			var rec struct{ Error string }
			if dErr := dec.Decode(&rec); dErr != nil {
				if errors.Is(dErr, io.EOF) {
					return nil
				}
				return mapEngineError(dErr)
			}
			if rec.Error != "" {
				return sharedErrors.NewRuleViolationError(contracts.DockerRulePullFailed, "image pull failed on the docker host")
			}
		}
	}
}

func (a *DockerEngineAdapter) RemoveImage(ctx context.Context, t contracts.DockerTarget, id string, force bool) error {
	return a.do(ctx, engineRequest{target: t, method: http.MethodDelete, path: idPath("images", id), query: url.Values{"force": {strconv.FormatBool(force)}}})
}
