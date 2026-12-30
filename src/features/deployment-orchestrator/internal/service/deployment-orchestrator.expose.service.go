/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT EXPOSURE SERVICE (V.3 role 07)

 1. Role:
    - After the workload is applied: waits until it is ready, adds the autoscaler and publishes the browser URL.
    - Removes the published route when compensation removed the workload.
 2. Invariants:
    - Only a rollout that never becomes ready is an error; autoscaling and publication failures are recorded as stages.
    - Routing approval rules apply: a change is never approved here.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"net"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
)

func (s *DeploymentOrchestratorService) WithExposure(settings contracts.ExposureSettings, autoscaler ports.AutoscalerPort) *DeploymentOrchestratorService {
	s.exposure, s.autoscaler = settings, autoscaler
	return s
}

func (s *DeploymentOrchestratorService) FinishRollout(ctx context.Context, req contracts.DeployRequest, actorID, internalURL string) (string, []contracts.StageResult, error) {
	if err := s.awaitRollout(ctx, req); err != nil {
		return "", nil, err
	}
	scaled := s.autoscale(ctx, req)
	url, published := s.publishService(ctx, req, actorID)
	if url == "" {
		url = internalURL
	}
	return url, []contracts.StageResult{scaled, published}, nil
}

func exposureStage(name string, status contracts.StageStatus, message string) contracts.StageResult {
	return contracts.StageResult{Stage: name, Status: status, Message: message[:min(len(message), maxPhaseMessage)]}
}

func skippedStage(name, missing string) contracts.StageResult {
	return exposureStage(name, contracts.StageStatusPassed, contracts.StageSkippedLabel+missing)
}

func (s *DeploymentOrchestratorService) autoscalingGap(req contracts.DeployRequest) string {
	hasCPU := s.exposure.CPURequest != "" || (req.Runtime != nil && req.Runtime.Resources != nil && req.Runtime.Resources.CPU != "")
	switch {
	case s.autoscaler == nil:
		return "no cluster autoscaler adapter is available"
	case s.exposure.MaxReplicas <= 0:
		return "deployment_orchestrator.autoscaling.max_replicas is not set"
	case s.exposure.TargetCPUPercent <= 0:
		return "deployment_orchestrator.autoscaling.target_cpu_percent is not set"
	case !hasCPU:
		return "deployment_orchestrator.workload.cpu_request is not set, so CPU utilization cannot be measured"
	case req.Replicas <= 0 || req.Replicas > s.exposure.MaxReplicas:
		return "replicas must be between 1 and deployment_orchestrator.autoscaling.max_replicas"
	}
	return ""
}

func (s *DeploymentOrchestratorService) autoscale(ctx context.Context, req contracts.DeployRequest) contracts.StageResult {
	if gap := s.autoscalingGap(req); gap != "" {
		return skippedStage(contracts.StageAutoscaling, gap)
	}
	spec := contracts.AutoscalerSpec{MinReplicas: int32(req.Replicas), MaxReplicas: int32(s.exposure.MaxReplicas), TargetCPUPercent: int32(s.exposure.TargetCPUPercent)}
	if err := s.autoscaler.ApplyAutoscaler(ctx, req, spec); err != nil {
		return exposureStage(contracts.StageAutoscaling, contracts.StageStatusFailed, err.Error())
	}
	return exposureStage(contracts.StageAutoscaling, contracts.StageStatusPassed,
		"autoscaler set: "+strconv.Itoa(req.Replicas)+" to "+strconv.Itoa(s.exposure.MaxReplicas)+" replicas at "+strconv.Itoa(s.exposure.TargetCPUPercent)+"% CPU")
}

func (s *DeploymentOrchestratorService) servicePublication(req contracts.DeployRequest, actorID string) contracts.ServicePublication {
	host := strings.NewReplacer(contracts.PlaceholderSvc, req.ServiceName, contracts.PlaceholderNs, req.Namespace).Replace(s.exposure.HostPattern)
	return contracts.ServicePublication{
		TenantID: req.TenantID, ActorID: actorID, Environment: req.Environment, ClusterID: s.exposure.ClusterID,
		Namespace: req.Namespace, Service: req.ServiceName, Port: req.Port, Hostname: host,
		GatewayPort: s.exposure.GatewayPort, Protocol: strings.ToUpper(s.exposure.URLScheme),
	}
}

func (s *DeploymentOrchestratorService) exposureGap(actorID string) string {
	switch {
	case s.exposure.HostPattern == "":
		return "deployment_orchestrator.expose.host_pattern is not set"
	case s.exposure.URLScheme == "" || s.exposure.GatewayPort <= 0 || s.exposure.ClusterID == "":
		return "deployment_orchestrator.expose.url_scheme, gateway_port and cluster_id must be set"
	case s.network == nil:
		return "network services are unavailable"
	case actorID == "":
		return "the requester is unknown, so the network change would have no author"
	}
	return ""
}

func (s *DeploymentOrchestratorService) publishService(ctx context.Context, req contracts.DeployRequest, actorID string) (string, contracts.StageResult) {
	if gap := s.exposureGap(actorID); gap != "" {
		return "", skippedStage(contracts.StagePublish, gap)
	}
	publication := s.servicePublication(req, actorID)
	pending, err := s.network.PublishServiceHost(ctx, publication)
	if err != nil {
		failed := exposureStage(contracts.StagePublish, contracts.StageStatusFailed, "not published: "+err.Error())
		failed.Reasons = []contracts.FailureReason{{
			Code: contracts.ReasonCodePublish, Severity: contracts.ReasonSeverityHigh,
			Title: contracts.MsgPublishFailed, Detail: err.Error(), Fix: contracts.FixPublishFailed,
		}}
		return "", failed
	}
	authority := publication.Hostname
	if s.exposure.PublicPort > 0 {
		authority = net.JoinHostPort(authority, strconv.Itoa(s.exposure.PublicPort))
	}
	url := s.exposure.URLScheme + "://" + authority
	if pending != "" {
		return url, exposureStage(contracts.StagePublish, contracts.StageStatusQueued, url+" goes live when network change "+pending+" is applied; a change that needs approval waits in the mesh page")
	}
	return url, exposureStage(contracts.StagePublish, contracts.StageStatusPassed, "published on "+url)
}

func (s *DeploymentOrchestratorService) RetractRollout(ctx context.Context, req contracts.DeployRequest, actorID string) error {
	if s.autoscaler == nil || s.exposureGap(actorID) != "" {
		return nil
	}
	exists, err := s.autoscaler.WorkloadExists(ctx, req)
	if err != nil || exists {
		return err
	}
	return s.network.UnpublishServiceHost(ctx, s.servicePublication(req, actorID))
}
