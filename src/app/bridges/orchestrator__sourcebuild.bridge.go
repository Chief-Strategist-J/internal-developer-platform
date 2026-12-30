/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR SOURCE BUILD BRIDGES (V.3 role 14, X-05, SV-17)

 1. Role:
    - Wires deployment-orchestrator build ports to source-control-integration (archive, artifact, dispatch) and to the imagebuild infra client without either feature importing the other.
 2. Invariants:
    - The host docker builder is the only place repository Dockerfiles execute; it is gated by build.server_enabled and must be replaced by an isolated worker before production use.
    - Zero inline comments below this header.
*/
package bridges

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/infra/clients/imagebuild"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	ciActor          = "workload:idp-deployment-orchestrator"
	ciEvent          = "workflow_dispatch"
	ciRunNamePrefix  = "idp-"
	ciImageFile      = "idp-image.json"
	ciStatusDone     = "completed"
	ciConclusionOK   = "success"
	ciDispatchKeyFmt = "idp-ci-dispatch-"
	maxImageDocBytes = 4096

	spanBuildFetchSource = "bridge.orchestrator_build.fetch_source"
	spanBuildImage       = "bridge.orchestrator_build.docker_build"
	spanBuildImport      = "bridge.orchestrator_build.docker_import"
	spanBuildRemove      = "bridge.orchestrator_build.docker_remove"
)

var errSourceUnavailable = errors.New("source control build capability is unavailable")

var dockerDaemonMarkers = []string{"cannot connect to the docker daemon", "docker daemon is not running", "error during connect"}

func markDaemonTransient(err error, logTail string) error {
	text := strings.ToLower(err.Error() + " " + logTail)
	for _, marker := range dockerDaemonMarkers {
		if strings.Contains(text, marker) {
			return fmt.Errorf("%w: %w", deploymentorchestrator.ErrBuildTransient, err)
		}
	}
	return err
}

type SourceBuildProvider func() sourcecontrolintegration.SourceBuild

type OrchestratorImageBuilder struct {
	Source SourceBuildProvider
	Cfg    config.BuildConfig
}

func (b *OrchestratorImageBuilder) FetchSource(ctx context.Context, in deploymentorchestrator.BuildInput) (string, error) {
	return instrument.ClientSpanResult(ctx, spanBuildFetchSource, func(ctx context.Context) (string, error) {
		return b.fetchSource(ctx, in)
	})
}

func (b *OrchestratorImageBuilder) fetchSource(ctx context.Context, in deploymentorchestrator.BuildInput) (string, error) {
	sb := b.Source()
	if sb == nil {
		return "", errSourceUnavailable
	}
	raw, err := sb.DownloadSourceArchive(ctx, sourcecontrolintegration.BuildArchiveQuery{TenantID: in.TenantID, RepositoryID: in.RepositoryID, CommitSHA: in.CommitSHA, MaxBytes: b.Cfg.MaxArchiveBytes})
	if err != nil {
		return "", err
	}
	return imagebuild.ExtractTarGz(bytes.NewReader(raw), b.Cfg.WorkspaceRoot, imagebuild.ExtractLimits{
		MaxTotalBytes: b.Cfg.MaxExtractBytes, MaxFiles: b.Cfg.MaxExtractFiles, MaxDepth: b.Cfg.MaxExtractDepth,
		MaxPathLen: b.Cfg.MaxExtractPathLen, DirMode: b.Cfg.ExtractDirMode, StripLeading: 1,
	})
}

func (b *OrchestratorImageBuilder) imageTag(in deploymentorchestrator.BuildInput) string {
	return imageRepository(cmpOr(in.ImagePrefix, b.Cfg.ImageRepositoryPrefix), in.ServiceName) + ":" + strings.ToLower(in.RunID)
}

func cmpOr(first, fallback string) string {
	if first != "" {
		return first
	}
	return fallback
}

func imageRepository(prefix, service string) string {
	return prefix + "/" + strings.ToLower(service)
}

func (b *OrchestratorImageBuilder) Build(ctx context.Context, in deploymentorchestrator.BuildInput, workDir string) (deploymentorchestrator.BuiltImage, string, error) {
	tag := b.imageTag(in)
	res, err := instrument.ClientSpanResult(ctx, spanBuildImage, func(ctx context.Context) (imagebuild.BuildResult, error) {
		return imagebuild.Build(ctx, imagebuild.BuildSpec{WorkDir: workDir, ContextDir: in.ContextDir, Dockerfile: in.Dockerfile, Target: in.Target, Tag: tag},
			imagebuild.BuildLimits{Timeout: time.Duration(b.Cfg.DockerTimeoutSeconds) * time.Second, MaxLogBytes: b.Cfg.MaxLogBytes})
	})
	if err != nil {
		return deploymentorchestrator.BuiltImage{Repository: tag}, res.LogTail, markDaemonTransient(err, res.LogTail)
	}
	return deploymentorchestrator.BuiltImage{Repository: tag, Digest: res.Digest}, res.LogTail, nil
}

func (b *OrchestratorImageBuilder) Import(ctx context.Context, img deploymentorchestrator.BuiltImage) (deploymentorchestrator.BuiltImage, error) {
	if b.Cfg.ClusterNodeContainer == "" {
		return img, nil
	}
	err := instrument.ClientSpan(ctx, spanBuildImport, func(ctx context.Context) (callErr error) {
		img.Repository, img.Digest, callErr = imagebuild.Import(ctx, img.Repository, b.Cfg.ClusterNodeContainer)
		return callErr
	})
	return img, err
}

func (b *OrchestratorImageBuilder) importedAndDisposable() bool {
	return b.Cfg.ClusterNodeContainer != "" && !b.Cfg.KeepImages
}

func (b *OrchestratorImageBuilder) Cleanup(ctx context.Context, workDir string, img deploymentorchestrator.BuiltImage, dropImage bool) {
	if workDir != "" {
		_ = os.RemoveAll(workDir)
	}
	disposable := b.importedAndDisposable()
	if img.Keep != nil {
		disposable = b.Cfg.ClusterNodeContainer != "" && !*img.Keep
	}
	if img.Repository != "" && (dropImage || disposable) {
		_ = instrument.ClientSpan(ctx, spanBuildRemove, func(ctx context.Context) error {
			return imagebuild.Remove(ctx, img.Repository)
		})
	}
}

type OrchestratorCIBuilder struct {
	Source SourceBuildProvider
	Cfg    config.BuildConfig
}

func (b *OrchestratorCIBuilder) Dispatch(ctx context.Context, in deploymentorchestrator.BuildInput) error {
	sb := b.Source()
	if sb == nil {
		return errSourceUnavailable
	}
	if _, found, err := b.FindRun(ctx, in); err != nil || found {
		return err
	}
	_, err := sb.DispatchWorkflow(ctx, sourcecontrolintegration.DispatchWorkflowCommand{
		TenantID: in.TenantID, Actor: ciActor, RepositoryID: in.RepositoryID, WorkflowID: b.Cfg.CIWorkflowID, Ref: in.Ref,
		IdempotencyKey: ciDispatchKeyFmt + in.RunID,
		Inputs: map[string]string{
			"idp_run_id": in.RunID, "commit_sha": in.CommitSHA, "dockerfile_path": in.Dockerfile, "context_dir": in.ContextDir,
			"build_target": in.Target, "image_repository": imageRepository(b.Cfg.ImageRepositoryPrefix, in.ServiceName),
		},
	})
	return err
}

func (b *OrchestratorCIBuilder) FindRun(ctx context.Context, in deploymentorchestrator.BuildInput) (deploymentorchestrator.CIRunRef, bool, error) {
	sb := b.Source()
	if sb == nil {
		return deploymentorchestrator.CIRunRef{}, false, errSourceUnavailable
	}
	runs, err := sb.ListWorkflowRuns(ctx, sourcecontrolintegration.WorkflowRunListQuery{TenantID: in.TenantID, RepositoryID: in.RepositoryID, WorkflowID: b.Cfg.CIWorkflowID, Event: ciEvent})
	if err != nil {
		return deploymentorchestrator.CIRunRef{}, false, err
	}
	for _, r := range runs {
		if strings.Contains(r.Name, ciRunNamePrefix+in.RunID) {
			return deploymentorchestrator.CIRunRef{RunID: r.RunID, URL: r.HTMLURL, State: ciState(r)}, true, nil
		}
	}
	return deploymentorchestrator.CIRunRef{}, false, nil
}

func ciState(r sourcecontrolintegration.WorkflowRunDetail) string {
	if r.Status != ciStatusDone {
		return deploymentorchestrator.CIStateRunning
	}
	if r.Conclusion == ciConclusionOK {
		return deploymentorchestrator.CIStateSucceeded
	}
	return deploymentorchestrator.CIStateFailed
}

type ciImageDocument struct {
	Repository string `json:"repository"`
	Digest     string `json:"digest"`
}

func (b *OrchestratorCIBuilder) ReadImage(ctx context.Context, in deploymentorchestrator.BuildInput, runID string) (deploymentorchestrator.BuiltImage, error) {
	sb := b.Source()
	if sb == nil {
		return deploymentorchestrator.BuiltImage{}, errSourceUnavailable
	}
	text, err := sb.ReadBuildArtifact(ctx, sourcecontrolintegration.BuildArtifactQuery{TenantID: in.TenantID, RepositoryID: in.RepositoryID, RunID: runID, ArtifactName: b.Cfg.CIArtifactName, FileName: ciImageFile})
	if err != nil {
		return deploymentorchestrator.BuiltImage{}, err
	}
	return ParseCIImageDocument(text, imageRepository(b.Cfg.ImageRepositoryPrefix, in.ServiceName))
}

func ParseCIImageDocument(text string, expectedRepository string) (deploymentorchestrator.BuiltImage, error) {
	if len(text) > maxImageDocBytes {
		return deploymentorchestrator.BuiltImage{}, errors.New("image descriptor is too large")
	}
	var doc ciImageDocument
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil || dec.More() {
		return deploymentorchestrator.BuiltImage{}, errors.New("image descriptor is malformed")
	}
	if !deploymentorchestrator.ValidImageRepository(doc.Repository) || doc.Repository != expectedRepository {
		return deploymentorchestrator.BuiltImage{}, errors.New("image descriptor repository does not match the service repository")
	}
	return deploymentorchestrator.BuiltImage{Repository: doc.Repository, Digest: doc.Digest}, nil
}
