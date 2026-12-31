/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR IMAGE STORE BRIDGE (V.3 role 14)

 1. Role:
    - Lists and removes platform-built images on the local cluster node and the host docker.
 2. Invariants:
    - Fails closed without a configured cluster node. Zero inline comments below this header.
*/
package bridges

import (
	"context"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/infra/clients/imagebuild"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (b *OrchestratorImageBuilder) Present(ctx context.Context, images []deploymentorchestrator.NodeImage) ([]deploymentorchestrator.NodeImage, error) {
	return instrument.ClientSpanResult(ctx, "bridge.orchestrator_images.present", func(ctx context.Context) ([]deploymentorchestrator.NodeImage, error) {
		out := []deploymentorchestrator.NodeImage{}
		if b.Cfg.ClusterNodeContainer == "" {
			return out, nil
		}
		refs, err := imagebuild.NodeRefs(ctx, b.Cfg.ClusterNodeContainer)
		if err != nil {
			return nil, sharedErrors.NewDownstreamUnavailableError("cluster node images could not be read")
		}
		for _, img := range images {
			if refs[imagebuild.PinnedRef(img.Repository, img.Digest)] {
				out = append(out, img)
			}
		}
		return out, nil
	})
}

func (b *OrchestratorImageBuilder) Delete(ctx context.Context, img deploymentorchestrator.NodeImage, tag string) error {
	return instrument.ClientSpan(ctx, "bridge.orchestrator_images.delete", func(ctx context.Context) error {
		if b.Cfg.ClusterNodeContainer == "" {
			return sharedErrors.NewDownstreamUnavailableError("image deletion needs a local cluster node")
		}
		if err := imagebuild.RemoveImage(ctx, b.Cfg.ClusterNodeContainer, img.Repository, img.Digest, tag); err != nil {
			return sharedErrors.NewDownstreamUnavailableError("the image could not be removed")
		}
		return nil
	})
}
