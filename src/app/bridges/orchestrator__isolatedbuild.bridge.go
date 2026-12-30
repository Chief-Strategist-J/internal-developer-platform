/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR ISOLATED BUILDER BRIDGE (V.3 role 14, SV-17, O-30)

 1. Role:
    - Second ImageBuilder implementation: builds run as a hardened Kubernetes Job in a builder namespace, never on the API host; same stages and cleanup rules as the host builder.
 2. Invariants:
    - FetchSource only obtains a short-lived source URL from the injected SourceURLProvider; the long-lived repository token never reaches the Job. Without a provider the stage fails closed.
    - Import is a no-op because the Job pushes to the registry; Cleanup deletes the Job. Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/infra/clients/imagebuild"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	tenantHashLen = 16

	spanIsolatedSourceURL = "bridge.orchestrator_build.source_url"
	spanIsolatedBuild     = "bridge.orchestrator_build.job_build"
	spanIsolatedCleanup   = "bridge.orchestrator_build.job_delete"
)

var errSourceURLUnavailable = errors.New("short-lived source delivery is not configured")

type SourceURLProvider func(ctx context.Context, in deploymentorchestrator.BuildInput) (string, error)

type OrchestratorIsolatedBuilder struct {
	Jobs      *imagebuild.JobBuilder
	SourceURL SourceURLProvider
	Cfg       config.BuildConfig
	urls      map[string]string
}

func NewOrchestratorIsolatedBuilder(jobs *imagebuild.JobBuilder, source SourceURLProvider, cfg config.BuildConfig) *OrchestratorIsolatedBuilder {
	return &OrchestratorIsolatedBuilder{Jobs: jobs, SourceURL: source, Cfg: cfg, urls: map[string]string{}}
}

func (b *OrchestratorIsolatedBuilder) FetchSource(ctx context.Context, in deploymentorchestrator.BuildInput) (string, error) {
	if b.SourceURL == nil {
		return "", errSourceURLUnavailable
	}
	return instrument.ClientSpanResult(ctx, spanIsolatedSourceURL, func(ctx context.Context) (string, error) {
		return b.SourceURL(ctx, in)
	})
}

func tenantHash(tenantID string) string {
	sum := sha256.Sum256([]byte(tenantID))
	return hex.EncodeToString(sum[:])[:tenantHashLen]
}

func (b *OrchestratorIsolatedBuilder) Build(ctx context.Context, in deploymentorchestrator.BuildInput, sourceURL string) (deploymentorchestrator.BuiltImage, string, error) {
	tag := imageRepository(cmpOr(in.ImagePrefix, b.Cfg.ImageRepositoryPrefix), in.ServiceName) + ":" + strings.ToLower(in.RunID)
	spec := imagebuild.JobSpec{RunID: in.RunID, TenantHash: tenantHash(in.TenantID), Tag: tag, SourceURL: sourceURL, ContextDir: in.ContextDir, Dockerfile: in.Dockerfile, Target: in.Target}
	img := deploymentorchestrator.BuiltImage{Repository: tag}
	digest, err := instrument.ClientSpanResult(ctx, spanIsolatedBuild, func(ctx context.Context) (string, error) {
		if err := b.Jobs.Submit(ctx, spec); err != nil {
			return "", err
		}
		return b.Jobs.Await(ctx, in.RunID)
	})
	img.Digest = digest
	return img, "", err
}

func (b *OrchestratorIsolatedBuilder) Import(_ context.Context, img deploymentorchestrator.BuiltImage) (deploymentorchestrator.BuiltImage, error) {
	return img, nil
}

func (b *OrchestratorIsolatedBuilder) Cleanup(ctx context.Context, _ string, img deploymentorchestrator.BuiltImage, _ bool) {
	if runID := runIDFromTag(img.Repository); runID != "" {
		_ = instrument.ClientSpan(ctx, spanIsolatedCleanup, func(ctx context.Context) error {
			return b.Jobs.Delete(ctx, runID)
		})
	}
}

func runIDFromTag(tag string) string {
	idx := strings.LastIndex(tag, ":")
	if idx < 0 {
		return ""
	}
	return tag[idx+1:]
}
