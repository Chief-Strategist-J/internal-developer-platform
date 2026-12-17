/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER CONTAINER SERVICE (V.3 role 06)

 1. Role:
    - Container lifecycle (create, start, stop, restart, kill, rename, delete) and read views (list, get, inspect, logs, stats, top) on a CONNECTED Docker host.
 2. Invariants:
    - Create never carries privileged mode, host networking or host bind mounts; env secret references are resolved server side and never echoed.
    - A state-changing call emits docker.container_state_changed with the state observed before and after the call.
    - A missing image is pulled once (bounded by PullTimeout) and creation retried; a failed start leaves the container CREATED and answers 422 CONTAINER_START_FAILED.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"strconv"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type DockerContainerFilter struct {
	State string
	AppID string
}

func (s *DockerService) fillContainer(h contracts.DockerHost, c contracts.DockerContainer) contracts.DockerContainer {
	c.TenantID, c.HostID = h.TenantID, h.ID
	return c
}

func (s *DockerService) ListContainers(ctx context.Context, tenant, hostID string, f DockerContainerFilter) (contracts.ListPage[contracts.DockerContainer], error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ListContainers"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.ListPage[contracts.DockerContainer], error) {
		var zero contracts.ListPage[contracts.DockerContainer]
		if err := rules.DockerValidateContainerState(f.State); err != nil {
			return zero, err
		}
		all, err := s.engine.ListContainers(c, t)
		if err != nil {
			return zero, err
		}
		kept := make([]contracts.DockerContainer, 0, len(all))
		for _, ct := range all {
			if (f.State == "" || ct.State == f.State) && (f.AppID == "" || ct.AppID == f.AppID) {
				kept = append(kept, s.fillContainer(h, ct))
			}
		}
		return dockerSortedPage(kept, s.params.MaxItems, func(c contracts.DockerContainer) string { return c.ID }), nil
	})
}

func (s *DockerService) InspectContainer(ctx context.Context, tenant, hostID, containerID string) (contracts.ContainerInspect, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "InspectContainer"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.ContainerInspect, error) {
		if err := rules.DockerValidateObjectID(containerID); err != nil {
			return contracts.ContainerInspect{}, err
		}
		out, err := s.engine.InspectContainer(c, t, containerID)
		out.Container = s.fillContainer(h, out.Container)
		return out, err
	})
}

func (s *DockerService) GetContainer(ctx context.Context, tenant, hostID, containerID string) (contracts.DockerContainer, error) {
	out, err := s.InspectContainer(ctx, tenant, hostID, containerID)
	return out.Container, err
}

func (s *DockerService) ContainerStats(ctx context.Context, tenant, hostID, containerID string) (contracts.ContainerStats, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ContainerStats"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.ContainerStats, error) {
		if err := rules.DockerValidateObjectID(containerID); err != nil {
			return contracts.ContainerStats{}, err
		}
		return s.engine.ContainerStats(c, t, containerID)
	})
}

func (s *DockerService) ContainerTop(ctx context.Context, tenant, hostID, containerID string) (contracts.ContainerTop, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ContainerTop"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.ContainerTop, error) {
		if err := rules.DockerValidateObjectID(containerID); err != nil {
			return contracts.ContainerTop{}, err
		}
		return s.engine.ContainerTop(c, t, containerID)
	})
}

type DockerLogRequest struct {
	Since  *time.Time
	Tail   *int
	Stream string
	Follow bool
}

func (s *DockerService) ContainerLogs(ctx context.Context, tenant, hostID, containerID string, req DockerLogRequest) (contracts.ListPage[contracts.LogLine], error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ContainerLogs"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.ListPage[contracts.LogLine], error) {
		var zero contracts.ListPage[contracts.LogLine]
		if err := rules.DockerValidateObjectID(containerID); err != nil {
			return zero, err
		}
		if req.Follow {
			return zero, sharedErrors.NewValidationError("follow is not supported on this endpoint")
		}
		if req.Stream != "" && req.Stream != contracts.DockerLogStdout && req.Stream != contracts.DockerLogStderr {
			return zero, sharedErrors.NewValidationError("stream must be STDOUT or STDERR")
		}
		tail := s.params.DefaultLogTail
		if req.Tail != nil {
			tail = *req.Tail
		}
		if tail < 0 || tail > s.params.MaxLogTail {
			return zero, sharedErrors.NewValidationError("tail must be between 0 and " + strconv.Itoa(s.params.MaxLogTail))
		}
		lines, truncated, err := s.engine.ContainerLogs(c, t, containerID, contracts.DockerLogQuery{Since: req.Since, Tail: tail, Stream: req.Stream})
		if lines == nil {
			lines = []contracts.LogLine{}
		}
		return contracts.ListPage[contracts.LogLine]{Items: lines, Truncated: truncated}, err
	})
}

func (s *DockerService) CreateContainer(ctx context.Context, who CreateActor, hostID string, req contracts.CreateContainerRequest) (contracts.DockerContainer, error) {
	timeout := s.params.RequestTimeout + s.params.PullTimeout
	return dockerEngineCall(s, ctx, dockerCallOpts{tenant: who.TenantID, hostID: hostID, op: "CreateContainer", timeout: timeout}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerContainer, error) {
		if err := rules.DockerValidateCreateContainer(req); err != nil {
			return contracts.DockerContainer{}, err
		}
		if err := s.admitImage(c, who.TenantID, hostID, req.Image); err != nil {
			return contracts.DockerContainer{}, err
		}
		spec, err := s.containerSpec(c, who.TenantID, req)
		if err != nil {
			return contracts.DockerContainer{}, err
		}
		id, err := s.createWithPull(c, t, spec)
		if err != nil {
			return contracts.DockerContainer{}, err
		}
		if req.Start == nil || *req.Start {
			if sErr := s.engine.StartContainer(c, t, id); sErr != nil {
				return contracts.DockerContainer{}, sharedErrors.NewRuleViolationError(contracts.DockerRuleContainerStart, "container was created but could not be started")
			}
		}
		return s.afterChange(c, containerChangeOpts{who: who, host: h, target: t, id: id, previous: "CREATED"})
	})
}

func (s *DockerService) createWithPull(ctx context.Context, t contracts.DockerTarget, spec contracts.DockerContainerSpec) (string, error) {
	id, err := s.engine.CreateContainer(ctx, t, spec)
	if !errors.Is(err, contracts.ErrDockerImageMissing) {
		return id, err
	}
	if pErr := s.engine.PullImage(ctx, t, spec.Image, ""); pErr != nil {
		return "", pErr
	}
	return s.engine.CreateContainer(ctx, t, spec)
}

func (s *DockerService) admitImage(ctx context.Context, tenant, hostID string, img contracts.ImageRef) error {
	if s.admission == nil || img.Digest == "" {
		return nil
	}
	ok, reason, err := s.admission.CheckImageAdmission(ctx, tenant, hostID, img.Repository, img.Digest)
	if err != nil {
		return sharedErrors.NewDownstreamUnavailableError("image admission check is unavailable")
	}
	if !ok {
		return sharedErrors.NewRuleViolationError(contracts.DockerRuleImageNotAdmitted, reason)
	}
	return nil
}

func (s *DockerService) containerSpec(ctx context.Context, tenant string, req contracts.CreateContainerRequest) (contracts.DockerContainerSpec, error) {
	spec := contracts.DockerContainerSpec{
		Name: req.Name, Image: rules.DockerImageReference(req.Image), Ports: req.Ports, NetworkIDs: req.NetworkIDs,
		Mounts: req.Mounts, Command: req.Command, Labels: copyStringMap(req.Labels),
	}
	var err error
	if spec.RestartPolicy, err = rules.DockerEngineRestartPolicy(req.RestartPolicy); err != nil {
		return spec, err
	}
	if req.Resources != nil {
		if req.Resources.CPU != "" {
			spec.NanoCPUs, _ = rules.DockerParseCPU(req.Resources.CPU)
		}
		if req.Resources.Memory != "" {
			spec.MemoryBytes, _ = rules.DockerParseMemory(req.Resources.Memory)
		}
	}
	for _, e := range req.Env {
		value, rErr := s.envValue(ctx, tenant, e)
		if rErr != nil {
			return spec, rErr
		}
		spec.Env = append(spec.Env, e.Key+"="+value)
	}
	return spec, nil
}

func (s *DockerService) envValue(ctx context.Context, tenant string, e contracts.ContainerEnvInput) (string, error) {
	if e.Value != nil {
		return *e.Value, nil
	}
	if s.secrets == nil {
		return "", sharedErrors.NewDownstreamUnavailableError("secrets management is not available for environment secrets")
	}
	return s.secrets.Resolve(ctx, tenant, *e.SecretRef)
}

type containerChangeOpts struct {
	who      CreateActor
	host     contracts.DockerHost
	target   contracts.DockerTarget
	id       string
	previous string
}

type containerActionOpts struct {
	who         CreateActor
	hostID      string
	containerID string
	op          string
	do          func(context.Context, contracts.DockerTarget) error
}

func (s *DockerService) afterChange(ctx context.Context, opts containerChangeOpts) (contracts.DockerContainer, error) {
	insp, err := s.engine.InspectContainer(ctx, opts.target, opts.id)
	if err != nil {
		return contracts.DockerContainer{}, err
	}
	ct := s.fillContainer(opts.host, insp.Container)
	if opts.previous == ct.State {
		return ct, nil
	}
	extra := map[string]any{
		contracts.DockerEventKeyHostID: opts.host.ID, contracts.DockerEventKeyContainerID: ct.ID,
		contracts.DockerEventKeyPrevState: opts.previous, contracts.DockerEventKeyState: ct.State,
	}
	if ct.ExitCode != nil {
		extra[contracts.DockerEventKeyExitCode] = *ct.ExitCode
	}
	if ct.AppID != "" {
		extra[contracts.DockerEventKeyAppID] = ct.AppID
	}
	if ct.DeploymentID != "" {
		extra[contracts.DockerEventKeyDeploymentID] = ct.DeploymentID
	}
	s.emit(ctx, s.buildEvent(ctx, dockerEventInput{who: opts.who, evtType: contracts.EventTypeDockerContainerState, aggType: contracts.AggDockerContainer, aggID: opts.host.ID + "/" + ct.ID, extra: extra}))
	return ct, nil
}

func (s *DockerService) containerAction(ctx context.Context, opts containerActionOpts) (contracts.DockerContainer, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: opts.who.TenantID, hostID: opts.hostID, op: opts.op}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerContainer, error) {
		if err := rules.DockerValidateObjectID(opts.containerID); err != nil {
			return contracts.DockerContainer{}, err
		}
		before, err := s.engine.InspectContainer(c, t, opts.containerID)
		if err != nil {
			return contracts.DockerContainer{}, err
		}
		if err = opts.do(c, t); err != nil {
			return contracts.DockerContainer{}, err
		}
		return s.afterChange(c, containerChangeOpts{who: opts.who, host: h, target: t, id: opts.containerID, previous: before.Container.State})
	})
}

func (s *DockerService) StartContainer(ctx context.Context, who CreateActor, hostID, containerID string) (contracts.DockerContainer, error) {
	return s.containerAction(ctx, containerActionOpts{who: who, hostID: hostID, containerID: containerID, op: "StartContainer", do: func(c context.Context, t contracts.DockerTarget) error {
		return s.engine.StartContainer(c, t, containerID)
	}})
}

func (s *DockerService) stopSeconds(req contracts.StopContainerRequest) (int, error) {
	return rules.DockerBoundedSeconds(req.TimeoutSeconds, s.params.DefaultStopSeconds, s.params.MaxStopSeconds, "timeoutSeconds")
}

func (s *DockerService) StopContainer(ctx context.Context, who CreateActor, hostID, containerID string, req contracts.StopContainerRequest) (contracts.DockerContainer, error) {
	secs, err := s.stopSeconds(req)
	if err != nil {
		return contracts.DockerContainer{}, err
	}
	return s.containerAction(ctx, containerActionOpts{who: who, hostID: hostID, containerID: containerID, op: "StopContainer", do: func(c context.Context, t contracts.DockerTarget) error {
		return s.engine.StopContainer(c, t, containerID, secs)
	}})
}

func (s *DockerService) RestartContainer(ctx context.Context, who CreateActor, hostID, containerID string, req contracts.StopContainerRequest) (contracts.DockerContainer, error) {
	secs, err := s.stopSeconds(req)
	if err != nil {
		return contracts.DockerContainer{}, err
	}
	return s.containerAction(ctx, containerActionOpts{who: who, hostID: hostID, containerID: containerID, op: "RestartContainer", do: func(c context.Context, t contracts.DockerTarget) error {
		return s.engine.RestartContainer(c, t, containerID, secs)
	}})
}

func (s *DockerService) KillContainer(ctx context.Context, who CreateActor, hostID, containerID string, req contracts.KillContainerRequest) (contracts.DockerContainer, error) {
	if err := rules.DockerValidateSignal(req.Signal); err != nil {
		return contracts.DockerContainer{}, err
	}
	signal := firstNonBlank(req.Signal, contracts.DockerDefaultSignal)
	return s.containerAction(ctx, containerActionOpts{who: who, hostID: hostID, containerID: containerID, op: "KillContainer", do: func(c context.Context, t contracts.DockerTarget) error {
		return s.engine.KillContainer(c, t, containerID, signal)
	}})
}

func (s *DockerService) RenameContainer(ctx context.Context, tenant, hostID, containerID string, req contracts.RenameContainerRequest) (contracts.DockerContainer, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "RenameContainer"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerContainer, error) {
		if err := rules.DockerValidateObjectID(containerID); err != nil {
			return contracts.DockerContainer{}, err
		}
		if err := rules.DockerValidateName(req.Name); err != nil {
			return contracts.DockerContainer{}, err
		}
		if err := s.engine.RenameContainer(c, t, containerID, req.Name); err != nil {
			return contracts.DockerContainer{}, err
		}
		insp, err := s.engine.InspectContainer(c, t, containerID)
		return s.fillContainer(h, insp.Container), err
	})
}

func (s *DockerService) DeleteContainer(ctx context.Context, tenant, hostID, containerID string, force bool) error {
	_, err := dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "DeleteContainer"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (struct{}, error) {
		if err := rules.DockerValidateObjectID(containerID); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, s.engine.RemoveContainer(c, t, containerID, force)
	})
	return err
}
