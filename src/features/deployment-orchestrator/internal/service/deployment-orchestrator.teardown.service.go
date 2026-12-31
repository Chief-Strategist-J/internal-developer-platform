package service

import (
	"context"
	"log/slog"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *DeploymentOrchestratorService) WithImageStore(store ports.ImageStorePort) *DeploymentOrchestratorService {
	s.images = store
	return s
}

func (s *DeploymentOrchestratorService) WithOperationAudit(audit ports.OperationAuditPort) *DeploymentOrchestratorService {
	s.operationAudit = audit
	return s
}

// auditOperation refuses a destructive operation that cannot be audited.
func (s *DeploymentOrchestratorService) auditOperation(ctx context.Context, tenantID, actor, verb, targetType, targetID string) error {
	if s.operationAudit == nil || s.operationAudit.Record(ctx, tenantID, actor, verb, targetType, targetID) != nil {
		return sharedErrors.NewDownstreamUnavailableError("the change was not made because it could not be audited")
	}
	return nil
}

func (s *DeploymentOrchestratorService) TeardownWorkload(ctx context.Context, tenantID, namespace, name, actor string) error {
	return instrument.Span(ctx, "deployment-orchestrator.teardown_workload.service", func(ctx context.Context) error {
		if namespace == "" || name == "" {
			return sharedErrors.NewValidationError("namespace and name are required")
		}
		teardown, ok := s.rollout.(ports.WorkloadTeardownPort)
		if !ok {
			return sharedErrors.NewDownstreamUnavailableError("teardown is not available")
		}
		if err := s.auditOperation(ctx, tenantID, actor, "workload_teardown", "workload", namespace+"/"+name); err != nil {
			return err
		}
		defer s.invalidateInventory(ctx, tenantID)
		if err := teardown.TeardownWorkload(ctx, tenantID, namespace, name); err != nil {
			return err
		}
		slog.InfoContext(ctx, "workload torn down", "tenant.id", tenantID, "namespace", namespace, "service.name", name, "actor", actor)
		return nil
	})
}

// PresentImages lists the images of this tenant's runs that are still on the cluster node.
func (s *DeploymentOrchestratorService) PresentImages(ctx context.Context, tenantID string, limit int) (contracts.ImageList, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.present_images.service", func(ctx context.Context) (contracts.ImageList, error) {
		if s.images == nil {
			return contracts.ImageList{Images: []contracts.NodeImage{}}, nil
		}
		runs, err := s.repo.ListRuns(ctx, tenantID, "", limit)
		if err != nil {
			return contracts.ImageList{}, err
		}
		seen := map[contracts.NodeImage]bool{}
		var refs []contracts.NodeImage
		for _, run := range runs {
			ref := contracts.NodeImage{Repository: run.ImageRepository, Digest: run.ImageDigest}
			if ref.Digest != "" && !seen[ref] {
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
		present, err := s.images.Present(ctx, refs)
		return contracts.ImageList{Images: present}, err
	})
}

func (s *DeploymentOrchestratorService) DeleteRunImage(ctx context.Context, tenantID, runID, actor string) error {
	return instrument.Span(ctx, "deployment-orchestrator.delete_image.service", func(ctx context.Context) error {
		if s.images == nil {
			return sharedErrors.NewDownstreamUnavailableError("image deletion is not available")
		}
		run, err := s.repo.GetRunByID(ctx, tenantID, runID)
		if err != nil {
			return err
		}
		if run == nil || run.ImageDigest == "" {
			return sharedErrors.NewNotFoundError("this run has no image")
		}
		if s.inventory == nil {
			return sharedErrors.NewDownstreamUnavailableError("the cluster cannot be read, so the image cannot be proven unused")
		}
		images, truncated, err := s.inventory.ClusterImages(ctx)
		if err != nil {
			return err
		}
		if err := rules.ImageDeletable(images, truncated, run.ImageDigest); err != nil {
			return err
		}
		if err := s.auditOperation(ctx, tenantID, actor, "image_delete", "deployment_run", run.ID); err != nil {
			return err
		}
		if err := s.images.Delete(ctx, contracts.NodeImage{Repository: run.ImageRepository, Digest: run.ImageDigest}, run.ID); err != nil {
			return err
		}
		slog.InfoContext(ctx, "image deleted", "tenant.id", tenantID, "run.id", run.ID, "image", run.ImageRepository, "actor", actor)
		return nil
	})
}
