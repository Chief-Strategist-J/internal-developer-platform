/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER NETWORK, VOLUME AND IMAGE SERVICE (V.3 role 06)

 1. Role:
    - Network (list, get, create, delete, connect, disconnect), volume (list, get, create, delete) and host image (list, pull, delete) operations on a CONNECTED Docker host.
 2. Invariants:
    - Volume deletion needs confirmName equal to the volume name and an approved deletion request verified through the approval port; without a port it fails closed (422 VOLUME_DELETION_NOT_APPROVED).
    - An image pull runs bounded by PullTimeout inside the request and answers 202 with the finished AsyncOperation; a pull failure is a FAILED operation, an unreachable host is 503.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *DockerService) ListNetworks(ctx context.Context, tenant, hostID string) (contracts.ListPage[contracts.DockerNetwork], error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ListNetworks"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.ListPage[contracts.DockerNetwork], error) {
		all, err := s.engine.ListNetworks(c, t)
		for i := range all {
			all[i].TenantID, all[i].HostID = h.TenantID, h.ID
		}
		return dockerSortedPage(all, s.params.MaxItems, func(n contracts.DockerNetwork) string { return n.ID }), err
	})
}

func (s *DockerService) GetNetwork(ctx context.Context, tenant, hostID, networkID string) (contracts.DockerNetwork, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "GetNetwork"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerNetwork, error) {
		return s.inspectNetwork(c, h, t, networkID)
	})
}

func (s *DockerService) inspectNetwork(ctx context.Context, h contracts.DockerHost, t contracts.DockerTarget, networkID string) (contracts.DockerNetwork, error) {
	if err := rules.DockerValidateObjectID(networkID); err != nil {
		return contracts.DockerNetwork{}, err
	}
	n, err := s.engine.InspectNetwork(ctx, t, networkID)
	n.TenantID, n.HostID = h.TenantID, h.ID
	return n, err
}

func (s *DockerService) CreateNetwork(ctx context.Context, tenant, hostID string, req contracts.CreateNetworkRequest) (contracts.DockerNetwork, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "CreateNetwork"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerNetwork, error) {
		if err := rules.DockerValidateCreateNetwork(req); err != nil {
			return contracts.DockerNetwork{}, err
		}
		spec := contracts.DockerNetworkSpec{
			Name: req.Name, Driver: firstNonBlank(req.Driver, contracts.DockerNetworkDriverBridge), Internal: req.Internal != nil && *req.Internal,
			Attachable: req.Attachable == nil || *req.Attachable, Subnet: req.Subnet, Gateway: req.Gateway, Labels: copyStringMap(req.Labels),
		}
		id, err := s.engine.CreateNetwork(c, t, spec)
		if err != nil {
			return contracts.DockerNetwork{}, err
		}
		return s.inspectNetwork(c, h, t, id)
	})
}

func (s *DockerService) DeleteNetwork(ctx context.Context, tenant, hostID, networkID string) error {
	_, err := dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "DeleteNetwork"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (struct{}, error) {
		if err := rules.DockerValidateObjectID(networkID); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, s.engine.RemoveNetwork(c, t, networkID)
	})
	return err
}

func (s *DockerService) ConnectNetwork(ctx context.Context, tenant, hostID, networkID string, req contracts.ConnectNetworkRequest) (contracts.DockerNetwork, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ConnectNetwork"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerNetwork, error) {
		if err := rules.DockerValidateNetworkAttach(req.ContainerID, req.Aliases); err != nil {
			return contracts.DockerNetwork{}, err
		}
		if err := rules.DockerValidateObjectID(networkID); err != nil {
			return contracts.DockerNetwork{}, err
		}
		if err := s.engine.ConnectNetwork(c, t, networkID, req.ContainerID, req.Aliases); err != nil {
			return contracts.DockerNetwork{}, err
		}
		return s.inspectNetwork(c, h, t, networkID)
	})
}

func (s *DockerService) DisconnectNetwork(ctx context.Context, tenant, hostID, networkID string, req contracts.DisconnectNetworkRequest) (contracts.DockerNetwork, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "DisconnectNetwork"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerNetwork, error) {
		if err := rules.DockerValidateNetworkAttach(req.ContainerID, nil); err != nil {
			return contracts.DockerNetwork{}, err
		}
		if err := rules.DockerValidateObjectID(networkID); err != nil {
			return contracts.DockerNetwork{}, err
		}
		if err := s.engine.DisconnectNetwork(c, t, networkID, req.ContainerID, req.Force); err != nil {
			return contracts.DockerNetwork{}, err
		}
		return s.inspectNetwork(c, h, t, networkID)
	})
}

func (s *DockerService) ListVolumes(ctx context.Context, tenant, hostID string) (contracts.ListPage[contracts.DockerVolume], error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ListVolumes"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.ListPage[contracts.DockerVolume], error) {
		all, err := s.engine.ListVolumes(c, t)
		for i := range all {
			all[i].TenantID, all[i].HostID = h.TenantID, h.ID
		}
		return dockerSortedPage(all, s.params.MaxItems, func(v contracts.DockerVolume) string { return v.ID }), err
	})
}

func (s *DockerService) GetVolume(ctx context.Context, tenant, hostID, volumeID string) (contracts.DockerVolume, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "GetVolume"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerVolume, error) {
		if err := rules.DockerValidateObjectID(volumeID); err != nil {
			return contracts.DockerVolume{}, err
		}
		v, err := s.engine.InspectVolume(c, t, volumeID)
		v.TenantID, v.HostID = h.TenantID, h.ID
		return v, err
	})
}

func (s *DockerService) CreateVolume(ctx context.Context, tenant, hostID string, req contracts.CreateVolumeRequest) (contracts.DockerVolume, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "CreateVolume"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerVolume, error) {
		if err := rules.DockerValidateCreateVolume(req); err != nil {
			return contracts.DockerVolume{}, err
		}
		spec := contracts.DockerVolumeSpec{
			Name: req.Name, Driver: firstNonBlank(req.Driver, contracts.DockerDefaultVolumeDriver), DriverOptions: copyStringMap(req.DriverOptions), Labels: copyStringMap(req.Labels),
		}
		v, err := s.engine.CreateVolume(c, t, spec)
		v.TenantID, v.HostID = h.TenantID, h.ID
		return v, err
	})
}

type DockerDeleteVolumeRequest struct {
	VolumeID    string
	ConfirmName string
	ApprovalID  string
}

func (s *DockerService) DeleteVolume(ctx context.Context, tenant, hostID string, req DockerDeleteVolumeRequest) error {
	_, err := dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "DeleteVolume"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (struct{}, error) {
		if err := rules.DockerValidateObjectID(req.VolumeID); err != nil {
			return struct{}{}, err
		}
		if err := s.requireVolumeApproval(c, tenant, hostID, req); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, s.engine.RemoveVolume(c, t, req.VolumeID)
	})
	return err
}

func (s *DockerService) requireVolumeApproval(ctx context.Context, tenant, hostID string, req DockerDeleteVolumeRequest) error {
	denied := sharedErrors.NewRuleViolationError(contracts.DockerRuleVolumeNotApproved, "volume deletion requires confirmName equal to the volume name and an approved deletion request").AtQuery("confirmName")
	if req.ConfirmName != req.VolumeID || strings.TrimSpace(req.ApprovalID) == "" || s.approvals == nil {
		return denied
	}
	ok, err := s.approvals.IsVolumeDeletionApproved(ctx, tenant, req.ApprovalID, hostID, req.VolumeID)
	if err != nil {
		return sharedErrors.NewDownstreamUnavailableError("volume deletion approval could not be verified")
	}
	if !ok {
		return denied
	}
	return nil
}

func (s *DockerService) ListImages(ctx context.Context, tenant, hostID string) (contracts.ListPage[contracts.HostImage], error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "ListImages"}, func(c context.Context, h contracts.DockerHost, t contracts.DockerTarget) (contracts.ListPage[contracts.HostImage], error) {
		all, err := s.engine.ListImages(c, t)
		for i := range all {
			all[i].TenantID, all[i].HostID = h.TenantID, h.ID
		}
		return dockerSortedPage(all, s.params.MaxItems, func(i contracts.HostImage) string { return i.ID }), err
	})
}

func (s *DockerService) DeleteImage(ctx context.Context, tenant, hostID, imageID string, force bool) error {
	_, err := dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "DeleteImage"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (struct{}, error) {
		if err := rules.DockerValidateObjectID(imageID); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, s.engine.RemoveImage(c, t, imageID, force)
	})
	return err
}

type pullFinishOpts struct {
	who     CreateActor
	hostID  string
	img     contracts.ImageRef
	op      contracts.AsyncOperation
	pullErr error
}

func (s *DockerService) PullImage(ctx context.Context, who CreateActor, hostID string, req contracts.PullImageRequest) (contracts.AsyncOperation, error) {
	return dockerEngineCall(s, ctx, dockerCallOpts{tenant: who.TenantID, hostID: hostID, op: "PullImage", budget: dockerBudgetPull}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.AsyncOperation, error) {
		if err := rules.DockerValidatePull(req); err != nil {
			return contracts.AsyncOperation{}, err
		}
		if err := s.admitImage(c, who.TenantID, hostID, req.Image); err != nil {
			return contracts.AsyncOperation{}, err
		}
		opID, err := newDockerID(contracts.DockerIDPrefixOperation)
		if err != nil {
			return contracts.AsyncOperation{}, err
		}
		reference := rules.DockerImageReference(req.Image)
		op := s.newPullOperation(who, hostID, opID, reference)
		pullErr := s.engine.PullImage(c, t, reference, req.Platform)
		return s.finishPull(c, pullFinishOpts{who: who, hostID: hostID, img: req.Image, op: op, pullErr: pullErr})
	})
}

func (s *DockerService) newPullOperation(who CreateActor, hostID, opID, reference string) contracts.AsyncOperation {
	list := strings.Replace(constants.EndpointDockerImages, "{"+contracts.PathHostID+"}", hostID, 1)
	at := s.currentTime().UTC()
	return contracts.AsyncOperation{
		ID: opID, Kind: contracts.DockerOperationKindPull, Status: contracts.DockerOperationRunning,
		Resource:  contracts.ResourceRef{Type: contracts.DockerResourceTypeImage, ID: reference, Href: list},
		StatusURL: list, CreatedAt: at, UpdatedAt: at, TraceID: who.TraceID, RequestID: who.RequestID,
	}
}

func (s *DockerService) finishPull(ctx context.Context, opts pullFinishOpts) (contracts.AsyncOperation, error) {
	done := s.currentTime().UTC()
	opts.op.UpdatedAt, opts.op.CompletedAt = done, &done
	if opts.pullErr != nil {
		appErr, ok := opts.pullErr.(*sharedErrors.ApplicationError)
		if !ok || appErr.CanonicalCode != constants.ErrCodeRuleViolated {
			return opts.op, opts.pullErr
		}
		opts.op.Status = contracts.DockerOperationFailed
		opts.op.Error = &contracts.AsyncOperationError{Code: appErr.CanonicalCode, Detail: appErr.Message, Retryable: appErr.Retryable}
		return opts.op, nil
	}
	opts.op.Status = contracts.DockerOperationSucceeded
	s.emit(ctx, s.buildEvent(ctx, dockerEventInput{
		who: opts.who, evtType: contracts.EventTypeDockerImagePulled, aggType: contracts.AggDockerHost, aggID: opts.hostID,
		extra: map[string]any{contracts.DockerEventKeyHostID: opts.hostID, contracts.DockerEventKeyImage: opts.img, contracts.DockerEventKeyOperation: opts.op},
	}))
	return opts.op, nil
}
