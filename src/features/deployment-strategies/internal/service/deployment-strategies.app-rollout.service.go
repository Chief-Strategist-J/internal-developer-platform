/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT SERVICE

  - Serves /apps/{appId}/rollouts on top of the rollout engine; no second store.
  - Operator traffic changes claim the row version first, then write the mesh, then record the weight.
*/
package service

import (
	"context"
	"slices"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type AppRolloutService struct {
	core     *DeploymentStrategiesService
	repo     ports.AppRolloutRepositoryPort
	subsets  ports.SubsetTrafficPort
	clusters []string
	apps     ports.AppDirectoryPort
}

func (s *AppRolloutService) SetAppDirectory(apps ports.AppDirectoryPort) {
	s.apps = apps
}

func (s *AppRolloutService) requireApp(ctx context.Context, tenantID, appID string) error {
	if s.apps == nil {
		return instrument.FromExternal(errors.NewDownstreamUnavailableError("application directory unavailable: fail-closed"))
	}
	found, err := s.apps.AppExists(ctx, tenantID, appID)
	if err != nil {
		return instrument.FromExternal(err)
	}
	if !found {
		return instrument.FromExternal(errors.NewNotFoundError("app not found"))
	}
	return nil
}

func NewAppRolloutService(core *DeploymentStrategiesService, repo ports.AppRolloutRepositoryPort, subsets ports.SubsetTrafficPort, clusters []string) *AppRolloutService {
	return &AppRolloutService{core: core, repo: repo, subsets: subsets, clusters: clusters}
}

type CreateCommand struct {
	TenantID      string
	AppID         string
	CorrelationID string
	Request       contracts.CreateAppRolloutRequest
}

func targetOf(tenantID string, v contracts.RolloutView) ports.RolloutTarget {
	return ports.RolloutTarget{TenantID: tenantID, ClusterID: v.ClusterID, Namespace: v.Namespace, WorkloadID: v.WorkloadID}
}

func startSplit() []contracts.WeightedDestination {
	return []contracts.WeightedDestination{{Subset: contracts.SubsetStable, Weight: contracts.TotalWeight}, {Subset: contracts.SubsetCanary}}
}

func (s *AppRolloutService) Create(ctx context.Context, cmd CreateCommand) (contracts.RolloutView, error) {
	input, err := s.startInput(ctx, cmd)
	if err != nil {
		return contracts.RolloutView{}, err
	}
	key := ports.RolloutKey{TenantID: cmd.TenantID, AppID: cmd.AppID}
	active, err := s.core.repo.GetActiveExecutionForWorkload(ctx, cmd.TenantID, input.WorkloadID)
	if err != nil {
		return contracts.RolloutView{}, err
	}
	if active != nil {
		return s.reuseActive(ctx, key, *active, input)
	}
	if _, err := s.core.repo.GetPlan(ctx, cmd.TenantID, input.PlanID); err != nil {
		return contracts.RolloutView{}, err
	}
	target := ports.RolloutTarget{TenantID: cmd.TenantID, ClusterID: input.ClusterID, Namespace: input.Namespace, WorkloadID: input.WorkloadID}
	if s.core.canary == nil {
		if err := s.subsets.SetDestinationWeights(ctx, target, startSplit()); err != nil {
			return contracts.RolloutView{}, err
		}
	}
	exec, err := s.core.StartRollout(ctx, input)
	if err != nil {
		return contracts.RolloutView{}, err
	}
	key.RolloutID = exec.ID
	return s.repo.GetAppRollout(ctx, key)
}

func (s *AppRolloutService) reuseActive(ctx context.Context, key ports.RolloutKey, active contracts.RolloutExecution, in contracts.StartRolloutInput) (contracts.RolloutView, error) {
	same := active.AppID == in.AppID && active.Namespace == in.Namespace && active.PlanID == in.PlanID && active.TargetImage == in.TargetImage
	if !same {
		return contracts.RolloutView{}, instrument.FromExternal(errors.NewConflictError("another rollout is active for this workload"))
	}
	key.RolloutID = active.ID
	return s.repo.GetAppRollout(ctx, key)
}

func (s *AppRolloutService) startInput(ctx context.Context, cmd CreateCommand) (contracts.StartRolloutInput, error) {
	req := cmd.Request
	if !rules.ValidAppID(cmd.AppID) {
		return contracts.StartRolloutInput{}, instrument.FromExternal(errors.NewNotFoundError("app not found"))
	}
	if err := s.requireApp(ctx, cmd.TenantID, cmd.AppID); err != nil {
		return contracts.StartRolloutInput{}, err
	}
	if err := rules.ValidateAppRollout(req); err != nil {
		return contracts.StartRolloutInput{}, instrument.FromExternal(errors.NewValidationError(err.Error()))
	}
	if !slices.Contains(s.clusters, req.ClusterID) {
		return contracts.StartRolloutInput{}, instrument.FromExternal(errors.NewNotFoundError("cluster not found"))
	}
	return s.core.applyDeployRun(ctx, contracts.StartRolloutInput{
		TenantID: cmd.TenantID, PlanID: req.PlanID, DeployRunID: req.DeployRunID, WorkloadID: req.WorkloadID,
		TargetImage: req.TargetImage, MigrationMetadata: req.MigrationMetadata, CorrelationID: cmd.CorrelationID,
		AppID: cmd.AppID, Environment: req.Environment, Namespace: req.Namespace, ClusterID: req.ClusterID,
	})
}

func (s *AppRolloutService) Get(ctx context.Context, key ports.RolloutKey) (contracts.RolloutView, error) {
	return s.repo.GetAppRollout(ctx, key)
}

func (s *AppRolloutService) List(ctx context.Context, key ports.RolloutKey, page ports.RolloutPage) ([]contracts.RolloutView, error) {
	if err := s.requireApp(ctx, key.TenantID, key.AppID); err != nil {
		return nil, err
	}
	return s.repo.ListAppRollouts(ctx, key, page)
}

func (s *AppRolloutService) Metrics(ctx context.Context, key ports.RolloutKey, page ports.RolloutPage) ([]contracts.RolloutMetric, error) {
	if _, err := s.repo.GetAppRollout(ctx, key); err != nil {
		return nil, err
	}
	return s.repo.ListRolloutMetrics(ctx, key, page)
}

func (s *AppRolloutService) Events(ctx context.Context, key ports.RolloutKey, page ports.RolloutPage) ([]contracts.RolloutEvent, error) {
	if _, err := s.repo.GetAppRollout(ctx, key); err != nil {
		return nil, err
	}
	return s.repo.ListRolloutEvents(ctx, key, page)
}

func (s *AppRolloutService) Status(ctx context.Context, key ports.RolloutKey) (contracts.RolloutStatusView, error) {
	view, err := s.repo.GetAppRollout(ctx, key)
	if err != nil {
		return contracts.RolloutStatusView{}, err
	}
	destinations, err := s.subsets.GetDestinationWeights(ctx, targetOf(key.TenantID, view))
	if err != nil {
		return contracts.RolloutStatusView{}, err
	}
	return contracts.RolloutStatusView{
		ID: view.ID, Status: view.Status, CurrentStepIndex: view.CurrentStepIndex,
		CurrentWeightPct: view.CurrentWeightPct, Destinations: destinations,
	}, nil
}

func (s *AppRolloutService) HostOwned(ctx context.Context, target ports.RolloutTarget) (bool, error) {
	return s.repo.HostOwnedByRollout(ctx, target)
}
