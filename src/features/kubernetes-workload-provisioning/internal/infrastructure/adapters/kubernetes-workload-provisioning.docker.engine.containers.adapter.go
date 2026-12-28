/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER ENGINE CONTAINER, HOST AND EVENT CALLS (V.3 role 11)

 1. Role:
    - Host info/version/events and the container half of DockerEnginePort, mapping Docker Engine JSON to the typed API contracts.
 2. Invariants:
    - Environment values and secrets are never mapped back out; inspect returns variable names only.
    - Privileged mode and host mounts are never sent; create always sets only fields the validated request carries.
    - Zero inline comments below this header.
*/
package adapters

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
)

type engineInfo struct {
	ContainersRunning, ContainersPaused, ContainersStopped, Images, NCPU int
	MemTotal                                                             int64
	Driver, KernelVersion, OperatingSystem                               string
}

type engineVersion struct {
	Version, APIVersion, MinAPIVersion, GitCommit, GoVersion, Os, Arch, BuildTime string
}

func (a *DockerEngineAdapter) Info(ctx context.Context, t contracts.DockerTarget) (contracts.DockerHostInfo, error) {
	var in engineInfo
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: "/info", out: &in}); err != nil {
		return contracts.DockerHostInfo{}, err
	}
	return contracts.DockerHostInfo{
		HostID: t.HostID, ContainersRunning: in.ContainersRunning, ContainersPaused: in.ContainersPaused, ContainersStopped: in.ContainersStopped,
		Images: in.Images, CPUCount: in.NCPU, MemoryTotalBytes: in.MemTotal, StorageDriver: in.Driver, KernelVersion: in.KernelVersion,
		OperatingSystem: in.OperatingSystem, ObservedAt: time.Now().UTC(),
	}, nil
}

func (a *DockerEngineAdapter) Version(ctx context.Context, t contracts.DockerTarget) (contracts.DockerHostVersion, error) {
	var in engineVersion
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: "/version", out: &in}); err != nil {
		return contracts.DockerHostVersion{}, err
	}
	out := contracts.DockerHostVersion{
		EngineVersion: in.Version, APIVersion: in.APIVersion, MinAPIVersion: in.MinAPIVersion, GitCommit: in.GitCommit,
		GoVersion: in.GoVersion, OS: in.Os, Architecture: in.Arch,
	}
	if built, err := time.Parse(time.RFC3339Nano, in.BuildTime); err == nil {
		out.BuildTime = &built
	}
	return out, nil
}

type engineEvent struct {
	Type, Action string
	Actor        struct {
		ID         string
		Attributes map[string]string
	}
	TimeNano int64 `json:"timeNano"`
}

func buildEventsQuery(q contracts.DockerEventQuery) url.Values {
	params := url.Values{}
	params.Set("since", strconv.FormatInt(q.Since.Unix(), 10))
	params.Set("until", strconv.FormatInt(q.Until.Unix(), 10))
	if q.Type != "" {
		filter, _ := json.Marshal(map[string][]string{"type": {q.Type}})
		params.Set("filters", string(filter))
	}
	return params
}

func decodeEventStream(r io.Reader, limit int) ([]contracts.DockerEvent, bool, error) {
	dec := json.NewDecoder(r)
	var out []contracts.DockerEvent
	for {
		var ev engineEvent
		if dErr := dec.Decode(&ev); dErr != nil {
			if errors.Is(dErr, io.EOF) {
				return out, false, nil
			}
			return out, false, mapEngineError(dErr)
		}
		if mapped, ok := mapEngineEvent(ev); ok {
			if len(out) >= limit {
				return out, true, nil
			}
			out = append(out, mapped)
		}
	}
}

func (a *DockerEngineAdapter) Events(ctx context.Context, t contracts.DockerTarget, q contracts.DockerEventQuery) ([]contracts.DockerEvent, bool, error) {
	var events []contracts.DockerEvent
	var more bool
	err := a.stream(ctx, engineRequest{target: t, method: http.MethodGet, path: "/events", query: buildEventsQuery(q)}, func(body io.Reader) (rerr error) {
		events, more, rerr = decodeEventStream(io.LimitReader(body, a.params.MaxResponseBytes), q.Limit)
		return rerr
	})
	return events, more, err
}

func mapEngineEvent(ev engineEvent) (contracts.DockerEvent, bool) {
	switch ev.Type {
	case contracts.DockerEventTypeContainer, contracts.DockerEventTypeImage, contracts.DockerEventTypeNetwork, contracts.DockerEventTypeVolume, contracts.DockerEventTypeDaemon:
	default:
		return contracts.DockerEvent{}, false
	}
	at := time.Unix(0, ev.TimeNano).UTC()
	attrs := map[string]string{}
	keys := make([]string, 0, len(ev.Actor.Attributes))
	for k := range ev.Actor.Attributes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(attrs) >= contracts.DockerMaxEventAttrs {
			break
		}
		attrs[k] = dockerTruncate(ev.Actor.Attributes[k], contracts.DockerMaxEventAttrLen)
	}
	id := dockerTruncate(strconv.FormatInt(ev.TimeNano, 10)+"-"+ev.Type+"-"+ev.Action+"-"+ev.Actor.ID, contracts.DockerMaxEventIDLen)
	return contracts.DockerEvent{ID: id, Time: at, Type: ev.Type, Action: ev.Action, ActorID: ev.Actor.ID, Attributes: attrs}, true
}

func dockerTruncate(s string, max int) string {
	if len(s) > max {
		return s[:max]
	}
	return s
}

type enginePort struct {
	PrivatePort, PublicPort int
	Type                    string
}

type engineMount struct {
	Type, Name, Destination string
	RW                      bool
}

type engineEndpoint struct {
	NetworkID, IPAddress string
	Aliases              []string
}

type engineContainerSummary struct {
	ID, Image, State, Status string
	Names                    []string
	Created                  int64
	Ports                    []enginePort
	Labels                   map[string]string
	Mounts                   []engineMount
	NetworkSettings          struct{ Networks map[string]engineEndpoint }
}

func (a *DockerEngineAdapter) ListContainers(ctx context.Context, t contracts.DockerTarget) ([]contracts.DockerContainer, error) {
	var in []engineContainerSummary
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: "/containers/json", query: url.Values{"all": {"1"}}, out: &in}); err != nil {
		return nil, err
	}
	out := make([]contracts.DockerContainer, 0, len(in))
	for _, c := range in {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		ports := make([]contracts.PortMapping, 0, len(c.Ports))
		for _, p := range c.Ports {
			ports = append(ports, contracts.PortMapping{ContainerPort: p.PrivatePort, Protocol: strings.ToUpper(p.Type), HostPort: p.PublicPort})
		}
		out = append(out, contracts.DockerContainer{
			ID: c.ID, Name: name, Image: rules.DockerParseImageReference(c.Image), State: strings.ToUpper(c.State), StatusText: dockerTruncate(c.Status, contracts.DockerMaxStatusTextLen),
			Ports: ports, Networks: mapEndpoints(c.NetworkSettings.Networks), Mounts: mapMounts(c.Mounts), Labels: c.Labels,
			AppID: c.Labels[t.Settings.AppIDLabelKey], DeploymentID: c.Labels[t.Settings.DeploymentIDLabelKey], CreatedAt: time.Unix(c.Created, 0).UTC(),
		})
	}
	return out, nil
}

func mapEndpoints(in map[string]engineEndpoint) []contracts.ContainerNetworkAttachment {
	names := make([]string, 0, len(in))
	for n := range in {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]contracts.ContainerNetworkAttachment, 0, len(names))
	for _, n := range names {
		ep := in[n]
		out = append(out, contracts.ContainerNetworkAttachment{NetworkID: ep.NetworkID, Name: n, IPAddress: ep.IPAddress, Aliases: ep.Aliases})
	}
	return out
}

func mapMounts(in []engineMount) []contracts.ContainerMount {
	out := make([]contracts.ContainerMount, 0, len(in))
	for _, m := range in {
		if strings.EqualFold(m.Type, contracts.DockerMountVolume) {
			out = append(out, contracts.ContainerMount{Type: contracts.DockerMountVolume, Source: m.Name, Target: m.Destination, ReadOnly: !m.RW})
		}
	}
	return out
}

type engineInspect struct {
	ID, Name, Created, Image string
	RestartCount             int
	State                    struct {
		Status                string
		ExitCode              int
		OOMKilled             bool
		StartedAt, FinishedAt string
		Health                *struct{ Status string }
	}
	Config struct {
		Image, WorkingDir, User string
		Env, Cmd                []string
		Labels                  map[string]string
		Tty                     bool
	}
	HostConfig struct {
		Privileged, ReadonlyRootfs bool
		Memory, NanoCpus           int64
		RestartPolicy              struct{ Name string }
	}
	Mounts          []engineMount
	NetworkSettings struct {
		Networks map[string]engineEndpoint
		Ports    map[string][]struct{ HostPort string }
	}
}

func parseEngineTime(s string) *time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() <= 1 {
		return nil
	}
	t = t.UTC()
	return &t
}

func (a *DockerEngineAdapter) inspectRaw(ctx context.Context, t contracts.DockerTarget, id string) (engineInspect, error) {
	var in engineInspect
	err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: idPath("containers", id) + "/json", out: &in})
	return in, err
}

func extractEnvKeys(env []string) []string {
	envKeys := make([]string, 0, len(env))
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		envKeys = append(envKeys, k)
	}
	return envKeys
}

func mapContainerInspect(in engineInspect, labels contracts.DockerSettingsValues) contracts.ContainerInspect {
	created := time.Time{}
	if c := parseEngineTime(in.Created); c != nil {
		created = *c
	}
	exit := in.State.ExitCode
	health := "NONE"
	if in.State.Health != nil {
		health = strings.ToUpper(in.State.Health.Status)
	}
	c := contracts.DockerContainer{
		ID: in.ID, Name: strings.TrimPrefix(in.Name, "/"), Image: rules.DockerParseImageReference(in.Config.Image), State: strings.ToUpper(in.State.Status),
		ExitCode: &exit, Health: health, Ports: mapInspectPorts(in), Networks: mapEndpoints(in.NetworkSettings.Networks), Mounts: mapMounts(in.Mounts),
		RestartPolicy: rules.DockerAPIRestartPolicy(in.HostConfig.RestartPolicy.Name), Labels: in.Config.Labels,
		AppID: in.Config.Labels[labels.AppIDLabelKey], DeploymentID: in.Config.Labels[labels.DeploymentIDLabelKey],
		CreatedAt: created, StartedAt: parseEngineTime(in.State.StartedAt), FinishedAt: parseEngineTime(in.State.FinishedAt),
	}
	return contracts.ContainerInspect{
		Container: c, EnvironmentKeys: extractEnvKeys(in.Config.Env), Command: in.Config.Cmd, WorkingDir: in.Config.WorkingDir, User: in.Config.User,
		RestartCount: in.RestartCount, OOMKilled: in.State.OOMKilled, Privileged: in.HostConfig.Privileged,
		ReadOnlyRootFilesystem: in.HostConfig.ReadonlyRootfs, MemoryLimitBytes: in.HostConfig.Memory, CPULimitNanos: in.HostConfig.NanoCpus,
	}
}

func (a *DockerEngineAdapter) InspectContainer(ctx context.Context, t contracts.DockerTarget, id string) (contracts.ContainerInspect, error) {
	in, err := a.inspectRaw(ctx, t, id)
	if err != nil {
		return contracts.ContainerInspect{}, err
	}
	return mapContainerInspect(in, t.Settings), nil
}

func mapInspectPorts(in engineInspect) []contracts.PortMapping {
	keys := make([]string, 0, len(in.NetworkSettings.Ports))
	for k := range in.NetworkSettings.Ports {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]contracts.PortMapping, 0, len(keys))
	for _, k := range keys {
		num, proto, _ := strings.Cut(k, "/")
		port, err := strconv.Atoi(num)
		if err != nil {
			continue
		}
		pm := contracts.PortMapping{ContainerPort: port, Protocol: strings.ToUpper(proto)}
		if b := in.NetworkSettings.Ports[k]; len(b) > 0 {
			pm.HostPort, _ = strconv.Atoi(b[0].HostPort)
		}
		out = append(out, pm)
	}
	return out
}

type engineBinding struct{ HostPort string }

type engineHostMount struct {
	Type, Source, Target string
	ReadOnly             bool
}

type engineCreateBody struct {
	Image        string
	Env          []string `json:",omitempty"`
	Cmd          []string `json:",omitempty"`
	Labels       map[string]string
	ExposedPorts map[string]struct{}
	HostConfig   struct {
		PortBindings  map[string][]engineBinding
		Memory        int64
		NanoCpus      int64
		RestartPolicy struct{ Name string }
		Mounts        []engineHostMount
		NetworkMode   string `json:",omitempty"`
	}
}

const (
	engineMountVolume = "volume"
	engineMountTmpfs  = "tmpfs"
)

func buildCreateBody(spec contracts.DockerContainerSpec) engineCreateBody {
	var body engineCreateBody
	body.Image, body.Env, body.Cmd, body.Labels = spec.Image, spec.Env, spec.Command, spec.Labels
	body.ExposedPorts = map[string]struct{}{}
	body.HostConfig.PortBindings = map[string][]engineBinding{}
	for _, p := range spec.Ports {
		key := strconv.Itoa(p.ContainerPort) + "/" + strings.ToLower(p.Protocol)
		body.ExposedPorts[key] = struct{}{}
		if p.HostPort > 0 {
			body.HostConfig.PortBindings[key] = append(body.HostConfig.PortBindings[key], engineBinding{HostPort: strconv.Itoa(p.HostPort)})
		}
	}
	body.HostConfig.Memory, body.HostConfig.NanoCpus, body.HostConfig.RestartPolicy.Name = spec.MemoryBytes, spec.NanoCPUs, spec.RestartPolicy
	for _, m := range spec.Mounts {
		em := engineHostMount{Type: engineMountVolume, Source: m.Source, Target: m.Target, ReadOnly: m.ReadOnly}
		if m.Type == contracts.DockerMountTmpfs {
			em = engineHostMount{Type: engineMountTmpfs, Target: m.Target, ReadOnly: m.ReadOnly}
		}
		body.HostConfig.Mounts = append(body.HostConfig.Mounts, em)
	}
	if len(spec.NetworkIDs) > 0 {
		body.HostConfig.NetworkMode = spec.NetworkIDs[0]
	}
	return body
}

func (a *DockerEngineAdapter) CreateContainer(ctx context.Context, t contracts.DockerTarget, spec contracts.DockerContainerSpec) (string, error) {
	var out struct{ ID string }
	err := a.doRaw(ctx, engineRequest{target: t, method: http.MethodPost, path: "/containers/create", query: url.Values{"name": {spec.Name}}, in: buildCreateBody(spec), out: &out})
	var st *engineStatusError
	if errors.As(err, &st) && st.Status == http.StatusNotFound {
		return "", contracts.ErrDockerImageMissing
	}
	if err != nil {
		return "", mapEngineError(err)
	}
	for _, extra := range spec.NetworkIDs[min(1, len(spec.NetworkIDs)):] {
		if cErr := a.ConnectNetwork(ctx, t, extra, out.ID, nil); cErr != nil {
			return out.ID, cErr
		}
	}
	return out.ID, nil
}

func (a *DockerEngineAdapter) containerAction(ctx context.Context, t contracts.DockerTarget, id, action string, q url.Values) error {
	return a.do(ctx, engineRequest{target: t, method: http.MethodPost, path: idPath("containers", id) + "/" + action, query: q})
}

func (a *DockerEngineAdapter) StartContainer(ctx context.Context, t contracts.DockerTarget, id string) error {
	return a.containerAction(ctx, t, id, "start", nil)
}

func (a *DockerEngineAdapter) StopContainer(ctx context.Context, t contracts.DockerTarget, id string, timeoutSeconds int) error {
	return a.containerAction(ctx, t, id, "stop", url.Values{"t": {strconv.Itoa(timeoutSeconds)}})
}

func (a *DockerEngineAdapter) RestartContainer(ctx context.Context, t contracts.DockerTarget, id string, timeoutSeconds int) error {
	return a.containerAction(ctx, t, id, "restart", url.Values{"t": {strconv.Itoa(timeoutSeconds)}})
}

func (a *DockerEngineAdapter) KillContainer(ctx context.Context, t contracts.DockerTarget, id, signal string) error {
	return a.containerAction(ctx, t, id, "kill", url.Values{"signal": {signal}})
}

func (a *DockerEngineAdapter) RenameContainer(ctx context.Context, t contracts.DockerTarget, id, name string) error {
	return a.containerAction(ctx, t, id, "rename", url.Values{"name": {name}})
}

func (a *DockerEngineAdapter) RemoveContainer(ctx context.Context, t contracts.DockerTarget, id string, force bool) error {
	return a.do(ctx, engineRequest{target: t, method: http.MethodDelete, path: idPath("containers", id), query: url.Values{"force": {strconv.FormatBool(force)}, "v": {strconv.FormatBool(false)}}})
}

func (a *DockerEngineAdapter) ContainerLogs(ctx context.Context, t contracts.DockerTarget, id string, q contracts.DockerLogQuery) ([]contracts.LogLine, bool, error) {
	insp, err := a.inspectRaw(ctx, t, id)
	if err != nil {
		return nil, false, err
	}
	params := url.Values{"timestamps": {"1"}, "tail": {strconv.Itoa(q.Tail)}}
	params.Set("stdout", strconv.FormatBool(q.Stream != contracts.DockerLogStderr))
	params.Set("stderr", strconv.FormatBool(q.Stream != contracts.DockerLogStdout))
	if q.Since != nil {
		params.Set("since", strconv.FormatInt(q.Since.Unix(), 10))
	}
	var lines []contracts.LogLine
	var truncated bool
	err = a.stream(ctx, engineRequest{target: t, method: http.MethodGet, path: idPath("containers", id) + "/logs", query: params}, func(body io.Reader) (rerr error) {
		lr := &io.LimitedReader{R: body, N: a.params.MaxResponseBytes}
		lines, rerr = parseLogStream(lr, insp.Config.Tty, strings.TrimPrefix(insp.Name, "/"), a.params.MaxResponseBytes)
		truncated = lr.N <= 0
		return rerr
	})
	return lines, truncated, err
}

const (
	logFrameHeaderLen = 8
	logStreamStdout   = 1
	logStreamStderr   = 2
)

func appendLogLine(out []contracts.LogLine, stream, source, text string) []contracts.LogLine {
	ts, msg, ok := strings.Cut(strings.TrimRight(text, "\r\n"), " ")
	at, err := time.Parse(time.RFC3339Nano, ts)
	if !ok || err != nil {
		at, msg = time.Time{}, text
	}
	return append(out, contracts.LogLine{Sequence: int64(len(out)), Timestamp: at.UTC(), Stream: stream, Source: source, Message: msg})
}

func parseLogStream(r io.Reader, tty bool, source string, maxFrame int64) ([]contracts.LogLine, error) {
	if tty {
		var out []contracts.LogLine
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			out = appendLogLine(out, contracts.DockerLogStdout, source, sc.Text())
		}
		return out, nil
	}
	return parseMultiplexedLogs(r, source, maxFrame)
}

func parseMultiplexedLogs(r io.Reader, source string, maxFrame int64) ([]contracts.LogLine, error) {
	var out []contracts.LogLine
	br := bufio.NewReader(r)
	hdr := make([]byte, logFrameHeaderLen)
	for {
		if _, err := io.ReadFull(br, hdr); err != nil {
			return out, nil
		}
		size := int64(binary.BigEndian.Uint32(hdr[4:]))
		if size > maxFrame {
			return out, nil
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(br, payload); err != nil {
			return out, nil
		}
		stream := contracts.DockerLogStdout
		if hdr[0] == logStreamStderr {
			stream = contracts.DockerLogStderr
		}
		for _, line := range strings.Split(strings.TrimRight(string(payload), "\n"), "\n") {
			out = appendLogLine(out, stream, source, line)
		}
	}
}

type engineCPU struct {
	CPUUsage struct {
		TotalUsage int64 `json:"total_usage"`
	} `json:"cpu_usage"`
	SystemCPUUsage int64 `json:"system_cpu_usage"`
	OnlineCPUs     int   `json:"online_cpus"`
}

type engineStats struct {
	CPUStats    engineCPU `json:"cpu_stats"`
	PreCPUStats engineCPU `json:"precpu_stats"`
	MemoryStats struct {
		Usage, Limit int64
		Stats        map[string]int64
	} `json:"memory_stats"`
	Networks map[string]struct {
		RxBytes int64 `json:"rx_bytes"`
		TxBytes int64 `json:"tx_bytes"`
	} `json:"networks"`
	BlkioStats struct {
		IoServiceBytesRecursive []struct {
			Op    string
			Value int64
		} `json:"io_service_bytes_recursive"`
	} `json:"blkio_stats"`
	PidsStats struct{ Current int64 } `json:"pids_stats"`
}

const (
	percentScale   = 100.0
	statsCacheKeyA = "inactive_file"
	statsCacheKeyB = "cache"
	blkioOpRead    = "read"
	blkioOpWrite   = "write"
)

func (a *DockerEngineAdapter) ContainerStats(ctx context.Context, t contracts.DockerTarget, id string) (contracts.ContainerStats, error) {
	var in engineStats
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: idPath("containers", id) + "/stats", query: url.Values{"stream": {"false"}}, out: &in}); err != nil {
		return contracts.ContainerStats{}, err
	}
	return mapContainerStats(id, in), nil
}

func mapContainerStats(id string, in engineStats) contracts.ContainerStats {
	out := contracts.ContainerStats{ContainerID: id, MemoryLimitBytes: in.MemoryStats.Limit, Pids: in.PidsStats.Current, CollectedAt: time.Now().UTC()}
	cpuDelta := float64(in.CPUStats.CPUUsage.TotalUsage - in.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(in.CPUStats.SystemCPUUsage - in.PreCPUStats.SystemCPUUsage)
	if cpuDelta > 0 && sysDelta > 0 {
		out.CPUPercent = cpuDelta / sysDelta * float64(max(in.CPUStats.OnlineCPUs, 1)) * percentScale
	}
	cache, ok := in.MemoryStats.Stats[statsCacheKeyA]
	if !ok {
		cache = in.MemoryStats.Stats[statsCacheKeyB]
	}
	out.MemoryUsageBytes = max(in.MemoryStats.Usage-cache, 0)
	if in.MemoryStats.Limit > 0 {
		out.MemoryPercent = float64(out.MemoryUsageBytes) / float64(in.MemoryStats.Limit) * percentScale
	}
	applyIOStats(&out, in)
	return out
}

func applyIOStats(out *contracts.ContainerStats, in engineStats) {
	for _, n := range in.Networks {
		out.NetworkRxBytes += n.RxBytes
		out.NetworkTxBytes += n.TxBytes
	}
	for _, b := range in.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(b.Op) {
		case blkioOpRead:
			out.BlockReadBytes += b.Value
		case blkioOpWrite:
			out.BlockWriteBytes += b.Value
		}
	}
}

func (a *DockerEngineAdapter) ContainerTop(ctx context.Context, t contracts.DockerTarget, id string) (contracts.ContainerTop, error) {
	var in struct {
		Titles    []string
		Processes [][]string
	}
	if err := a.do(ctx, engineRequest{target: t, method: http.MethodGet, path: idPath("containers", id) + "/top", out: &in}); err != nil {
		return contracts.ContainerTop{}, err
	}
	if in.Titles == nil {
		in.Titles = []string{}
	}
	if in.Processes == nil {
		in.Processes = [][]string{}
	}
	return contracts.ContainerTop{Titles: in.Titles, Processes: in.Processes}, nil
}
