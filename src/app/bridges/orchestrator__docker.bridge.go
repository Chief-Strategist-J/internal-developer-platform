/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR DOCKER, SOURCE & AUDIT BRIDGES (X-03, I-04)

 1. Role:
    - Connects deployment-orchestrator & centralized-observability to KWP DockerBridgeProvider,
    connects deployment-orchestrator AppSourceBridge to source-control-integration archives,
    and emits structured app audit logs.
 2. Invariants:
    - Fail-closed on unavailable providers; archives read through bounded io.LimitReader.
    - Functions <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package bridges

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	centralizedobservability "internal-developer-platform/src/features/centralized-observability"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/infra/observability"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type OrchestratorDockerBridge struct {
	docker     kubernetesworkloadprovisioning.DockerBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorDockerBridge(docker kubernetesworkloadprovisioning.DockerBridgeProvider, hopTimeout time.Duration) *OrchestratorDockerBridge {
	return &OrchestratorDockerBridge{docker: docker, hopTimeout: hopTimeout}
}

func (b *OrchestratorDockerBridge) spec(span, op, tenantID string) bridgeCallSpec {
	return bridgeCallSpec{
		spanName: span, integrationID: "orchestrator-kwp-docker", operation: op, hopTimeout: b.hopTimeout,
		disabled: &b.disabled, providerNil: b.docker == nil, providerName: "docker runtime",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
}

func (b *OrchestratorDockerBridge) ListAllDockerWorkloads(ctx context.Context, tenantID string) ([]deploymentorchestrator.DockerContainerWorkload, error) {
	return runBridgeCall(ctx, b.spec("bridge.orchestrator_docker.list", "list_containers", tenantID), nil, func(callCtx context.Context) ([]deploymentorchestrator.DockerContainerWorkload, error) {
		items, err := b.docker.ListAllContainers(callCtx, tenantID)
		if err != nil {
			return nil, err
		}
		out := make([]deploymentorchestrator.DockerContainerWorkload, 0, len(items))
		for _, c := range items {
			out = append(out, deploymentorchestrator.DockerContainerWorkload{
				HostID: c.HostID, ContainerID: c.ContainerID, Name: c.Name,
				Image: c.Image, State: c.State, AppID: c.AppID, ComposeProjID: c.ComposeProjID,
			})
		}
		return out, nil
	})
}

func (b *OrchestratorDockerBridge) HostExists(ctx context.Context, tenantID, hostID string) (bool, error) {
	return runBridgeCall(ctx, b.spec("bridge.orchestrator_docker.host_exists", "host_exists", tenantID), false, func(callCtx context.Context) (bool, error) {
		return b.docker.HostExists(callCtx, tenantID, hostID)
	})
}

func (b *OrchestratorDockerBridge) DeployAppContainer(ctx context.Context, req deploymentorchestrator.DockerDeployContainerInput) error {
	_, err := runBridgeCall(ctx, b.spec("bridge.orchestrator_docker.deploy", "deploy_container", req.TenantID), struct{}{}, func(callCtx context.Context) (struct{}, error) {
		return struct{}{}, b.docker.DeployContainer(callCtx, kubernetesworkloadprovisioning.DockerDeployRequest{
			TenantID: req.TenantID, ActorID: req.ActorID, HostID: req.HostID, Name: req.Name,
			ImageRepo: req.ImageRepo, ImageTag: req.ImageTag, Digest: req.Digest, Command: req.Command, Labels: req.Labels,
		})
	})
	return err
}

func (b *OrchestratorDockerBridge) ExecuteContainerAction(ctx context.Context, req deploymentorchestrator.DockerContainerActionInput) error {
	_, err := runBridgeCall(ctx, b.spec("bridge.orchestrator_docker.action", "container_action", req.TenantID), struct{}{}, func(callCtx context.Context) (struct{}, error) {
		return struct{}{}, b.docker.ExecuteContainerAction(callCtx, kubernetesworkloadprovisioning.DockerContainerActionRequest{
			TenantID: req.TenantID, ActorID: req.ActorID, HostID: req.HostID, ContainerID: req.ContainerID, Action: req.Action,
		})
	})
	return err
}

func (b *OrchestratorDockerBridge) StreamContainerLogs(ctx context.Context, tenantID, hostID, containerID string, tail int) ([]deploymentorchestrator.DockerLogLineItem, error) {
	return runBridgeCall(ctx, b.spec("bridge.orchestrator_docker.logs", "stream_logs", tenantID), nil, func(callCtx context.Context) ([]deploymentorchestrator.DockerLogLineItem, error) {
		raw, err := b.docker.StreamContainerLogs(callCtx, tenantID, hostID, containerID, tail)
		if err != nil {
			return nil, err
		}
		out := make([]deploymentorchestrator.DockerLogLineItem, 0, len(raw))
		for _, l := range raw {
			out = append(out, deploymentorchestrator.DockerLogLineItem{Sequence: l.Sequence, Timestamp: l.Timestamp, Stream: l.Stream, Source: l.Source, Message: l.Message})
		}
		return out, nil
	})
}

type ObservabilityDockerMetricsBridge struct {
	docker     kubernetesworkloadprovisioning.DockerBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewObservabilityDockerMetricsBridge(docker kubernetesworkloadprovisioning.DockerBridgeProvider, hopTimeout time.Duration) *ObservabilityDockerMetricsBridge {
	return &ObservabilityDockerMetricsBridge{docker: docker, hopTimeout: hopTimeout}
}

func (b *ObservabilityDockerMetricsBridge) GetDockerHostStats(ctx context.Context, tenantID, hostID string) ([]centralizedobservability.DockerMetricSeries, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.obs_docker.stats", integrationID: "observability-kwp-docker-stats", operation: "host_stats",
		hopTimeout: b.hopTimeout, disabled: &b.disabled, providerNil: b.docker == nil, providerName: "docker host metrics",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("host.id", hostID)},
	}
	return runBridgeCall(ctx, spec, nil, func(callCtx context.Context) ([]centralizedobservability.DockerMetricSeries, error) {
		raw, err := b.docker.GetHostStats(callCtx, tenantID, hostID)
		if err != nil {
			return nil, err
		}
		out := make([]centralizedobservability.DockerMetricSeries, 0, len(raw))
		for _, s := range raw {
			pts := make([]centralizedobservability.DockerMetricPoint, 0, len(s.Points))
			for _, pt := range s.Points {
				pts = append(pts, centralizedobservability.DockerMetricPoint{Timestamp: pt.Timestamp, Value: pt.Value})
			}
			out = append(out, centralizedobservability.DockerMetricSeries{Name: s.Name, Unit: s.Unit, Points: pts})
		}
		return out, nil
	})
}

type OrchestratorAppSourceBridge struct {
	source     SourceBuildProvider
	maxBytes   int
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorAppSourceBridge(source SourceBuildProvider, maxBytes int, hopTimeout time.Duration) *OrchestratorAppSourceBridge {
	return &OrchestratorAppSourceBridge{source: source, maxBytes: maxBytes, hopTimeout: hopTimeout}
}

func (b *OrchestratorAppSourceBridge) FetchFileFromRepo(ctx context.Context, tenantID, repoID, ref, filePath string) (string, string, error) {
	sb := b.source()
	spec := bridgeCallSpec{
		spanName: "bridge.orchestrator_source.fetch_file", integrationID: "orchestrator-source-control", operation: "fetch_file",
		hopTimeout: b.hopTimeout, disabled: &b.disabled, providerNil: sb == nil, providerName: "source control",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("repo.id", repoID)},
	}
	content, err := runBridgeCall(ctx, spec, "", func(callCtx context.Context) (string, error) {
		archive, dErr := sb.DownloadSourceArchive(callCtx, sourcecontrolintegration.BuildArchiveQuery{TenantID: tenantID, RepositoryID: repoID, CommitSHA: ref, MaxBytes: b.maxBytes})
		if dErr != nil {
			return "", dErr
		}
		return extractTarEntry(archive, filePath, int64(b.maxBytes))
	})
	return content, ref, err
}

func extractTarEntry(archive []byte, wantPath string, maxBytes int64) (string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", err
	}
	defer func() { _ = gz.Close() }()
	target := strings.TrimPrefix(strings.TrimSpace(wantPath), "/")
	tr := tar.NewReader(gz)
	for {
		hdr, tErr := tr.Next()
		if tErr == io.EOF {
			break
		}
		if tErr != nil {
			return "", tErr
		}
		if stripLeadingTarComponent(hdr.Name) == target {
			raw, rErr := io.ReadAll(io.LimitReader(tr, maxBytes))
			return string(raw), rErr
		}
	}
	return "", sharederrors.NewNotFoundError("requested file not found in repository archive")
}

func stripLeadingTarComponent(name string) string {
	clean := strings.TrimPrefix(name, "./")
	if idx := strings.IndexByte(clean, '/'); idx >= 0 {
		return clean[idx+1:]
	}
	return clean
}

type OrchestratorAppAuditBridge struct{}

func (OrchestratorAppAuditBridge) RecordAuditAction(ctx context.Context, tenantID, actorID, action, resourceID string) {
	observability.GetLogger().Info(ctx, "app catalog audit event",
		observability.String("tenant.id", tenantID),
		observability.String("actor.id", actorID),
		observability.String("audit.action", action),
		observability.String("resource.id", resourceID),
	)
}
