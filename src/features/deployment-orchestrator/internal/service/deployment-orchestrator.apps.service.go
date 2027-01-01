/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APPS, BUILDS & DEPLOYMENTS SERVICE (V.3 role 07)

 1. Role:
    - Coordinates Applications, Environments, Overview/Activity/Config/Storage views,
    Builds (trigger/list/get/logs/cancel/retry/artifacts), and ApplicationDeployments
    (create/list/status/logs/events/diff/cancel) across Kubernetes and Docker targets.
 2. Invariants:
    - Zero raw goroutines in service layer (G-11); every function <= 30 non-blank lines; <= 5 parameters.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type AppServiceDeps struct {
	AppRepo       ports.AppCatalogRepositoryPort
	DockerRuntime ports.DockerRuntimePort
	AppSource     ports.AppSourceControlPort
	RegLookup     ports.RegistryLookupPort
	AppAudit      ports.AppAuditPort
	Config        config.DeploymentOrchestratorConfig
}

func (s *DeploymentOrchestratorService) ConfigureAppCatalog(d AppServiceDeps) *DeploymentOrchestratorService {
	s.appRepo = d.AppRepo
	s.dockerRuntime = d.DockerRuntime
	s.appSource = d.AppSource
	s.regLookup = d.RegLookup
	s.appAudit = d.AppAudit
	s.appCfg = d.Config
	return s
}

func (s *DeploymentOrchestratorService) SetDockerRuntime(dr ports.DockerRuntimePort) {
	s.dockerRuntime = dr
}

func (s *DeploymentOrchestratorService) SetRegistryLookup(rl ports.RegistryLookupPort) {
	s.regLookup = rl
}

func (s *DeploymentOrchestratorService) requireAppRepo() error {
	if s.appRepo == nil {
		return sharedErrors.NewInternalError("application repository is not configured")
	}
	return nil
}

func newAppHexID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *DeploymentOrchestratorService) RegisterApplication(ctx context.Context, tenantID, actorID string, req contracts.RegisterApplicationRequest) (contracts.Application, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.register_app.service", func(ctx context.Context) (contracts.Application, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.Application{}, err
		}
		if err := rules.ValidateRegisterApp(req); err != nil {
			return contracts.Application{}, err
		}
		if err := s.ensureRegistryIfSet(ctx, tenantID, req.Source); err != nil {
			return contracts.Application{}, err
		}
		now := time.Now().UTC()
		app := buildNewApplication(tenantID, req, now)
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: app.ID, EventType: "deployment_orchestrator.application.registered", Payload: map[string]any{"appId": app.ID, "name": app.Name}}
		created, err := s.appRepo.CreateApplication(ctx, app, evt)
		if err == nil && s.appAudit != nil {
			s.appAudit.RecordAuditAction(ctx, tenantID, actorID, "application.register", app.ID)
		}
		return created, err
	})
}

func (s *DeploymentOrchestratorService) ensureRegistryIfSet(ctx context.Context, tenantID string, src *contracts.AppSource) error {
	if src == nil || strings.TrimSpace(src.RegistryID) == "" || s.regLookup == nil {
		return nil
	}
	ok, err := s.regLookup.RegistryExists(ctx, tenantID, src.RegistryID)
	if err != nil {
		return err
	}
	if !ok {
		return sharedErrors.NewNotFoundError("referenced registry not found")
	}
	return nil
}

func buildNewApplication(tenantID string, req contracts.RegisterApplicationRequest, now time.Time) contracts.Application {
	return contracts.Application{
		TenantID: tenantID, ID: newAppHexID("app"), Name: req.Name,
		DisplayName: strings.TrimSpace(req.DisplayName), Description: strings.TrimSpace(req.Description),
		Status: "ACTIVE", Source: req.Source, OwnerTeam: strings.TrimSpace(req.OwnerTeam),
		Labels: req.Labels, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *DeploymentOrchestratorService) ListApplications(ctx context.Context, filter contracts.AppListFilter) ([]contracts.Application, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_apps.service", func(ctx context.Context) ([]contracts.Application, error) {
		if err := s.requireAppRepo(); err != nil {
			return nil, err
		}
		return s.appRepo.ListApplications(ctx, filter)
	})
}

func (s *DeploymentOrchestratorService) GetApplication(ctx context.Context, tenantID, appID string) (contracts.Application, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_app.service", func(ctx context.Context) (contracts.Application, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.Application{}, err
		}
		if !rules.IsValidAppID(appID) {
			return contracts.Application{}, sharedErrors.NewValidationError("appId must match ^app_[0-9a-f]{26}$").At("appId")
		}
		return s.appRepo.GetApplicationByID(ctx, tenantID, appID)
	})
}

func (s *DeploymentOrchestratorService) UpdateApplication(ctx context.Context, tenantID, appID, ifMatch string, req contracts.UpdateApplicationRequest) (contracts.Application, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.update_app.service", func(ctx context.Context) (contracts.Application, error) {
		want, err := rules.ParseIfMatchVersion(ifMatch)
		if err != nil {
			return contracts.Application{}, err
		}
		cur, err := s.GetApplication(ctx, tenantID, appID)
		if err != nil {
			return contracts.Application{}, err
		}
		if want != cur.Version {
			return contracts.Application{}, sharedErrors.NewPreconditionFailedError("If-Match does not match current application version")
		}
		next, err := rules.ApplyAppPatch(cur, req)
		if err != nil {
			return contracts.Application{}, err
		}
		next.UpdatedAt = time.Now().UTC()
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: next.ID, EventType: "deployment_orchestrator.application.updated", Payload: map[string]any{"appId": next.ID}}
		return s.appRepo.UpdateApplication(ctx, next, want, evt)
	})
}

func (s *DeploymentOrchestratorService) DeleteApplication(ctx context.Context, tenantID, appID, confirmName, ifMatch string) (contracts.AsyncOperation, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.delete_app.service", func(ctx context.Context) (contracts.AsyncOperation, error) {
		want, err := rules.ParseIfMatchVersion(ifMatch)
		if err != nil {
			return contracts.AsyncOperation{}, err
		}
		cur, err := s.GetApplication(ctx, tenantID, appID)
		if err != nil {
			return contracts.AsyncOperation{}, err
		}
		if want != cur.Version {
			return contracts.AsyncOperation{}, sharedErrors.NewPreconditionFailedError("If-Match does not match current application version")
		}
		if confirmName != cur.Name {
			return contracts.AsyncOperation{}, sharedErrors.NewRuleViolationError("CONFIRM_NAME_MISMATCH", "confirmName must match application name").At("confirmName")
		}
		op := s.newAsyncOperation("APP_DELETE", "APPLICATION", cur.ID, "/api/v1/apps/"+cur.ID)
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: cur.ID, EventType: "deployment_orchestrator.application.deleting", Payload: map[string]any{"appId": cur.ID}}
		return s.appRepo.MarkApplicationDeleting(ctx, cur, want, op, evt)
	})
}

func (s *DeploymentOrchestratorService) newAsyncOperation(kind, resType, resID, resPath string) contracts.AsyncOperation {
	now := time.Now().UTC()
	id := newAppHexID("op")
	return contracts.AsyncOperation{
		ID: id, Kind: kind, Status: "ACCEPTED",
		Resource:  contracts.ResourceRef{Type: resType, ID: resID, Href: resPath},
		StatusURL: resPath, CreatedAt: now, UpdatedAt: &now,
	}
}

func (s *DeploymentOrchestratorService) GetApplicationOverview(ctx context.Context, tenantID, appID string) (contracts.ApplicationOverview, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.app_overview.service", func(ctx context.Context) (contracts.ApplicationOverview, error) {
		app, err := s.GetApplication(ctx, tenantID, appID)
		if err != nil {
			return contracts.ApplicationOverview{}, err
		}
		envs, err := s.appRepo.ListAppEnvironments(ctx, tenantID, appID, s.appCfg.MaxAppEnvironments, "")
		if err != nil {
			return contracts.ApplicationOverview{}, err
		}
		ov := contracts.ApplicationOverview{Application: app, Environments: buildEnvSummaries(envs)}
		s.addCurrentDeployments(ctx, tenantID, ov.Environments)
		if builds, bErr := s.appRepo.ListBuildsByApp(ctx, contracts.BuildListFilter{TenantID: tenantID, AppID: appID, Limit: 1}); bErr == nil && len(builds) > 0 {
			ov.LastBuildID, ov.LastBuildStatus = builds[0].ID, builds[0].Status
		}
		return ov, nil
	})
}

func (s *DeploymentOrchestratorService) addCurrentDeployments(ctx context.Context, tenantID string, envs []contracts.AppEnvironmentSummary) {
	for i := range envs {
		if envs[i].CurrentDeploymentID == "" {
			continue
		}
		dep, err := s.appRepo.GetAppDeploymentByID(ctx, tenantID, envs[i].CurrentDeploymentID)
		if err != nil {
			instrument.AddEvent(ctx, "app_overview.deployment.unavailable")
			continue
		}
		envs[i].Image, envs[i].DeployedAt = &dep.Image, dep.CompletedAt
	}
}

func buildEnvSummaries(envs []contracts.AppEnvironment) []contracts.AppEnvironmentSummary {
	out := make([]contracts.AppEnvironmentSummary, 0, len(envs))
	for _, e := range envs {
		out = append(out, contracts.AppEnvironmentSummary{
			Name: e.Name, TargetType: e.Target.Type, Status: e.Status, CurrentDeploymentID: e.CurrentDeploymentID,
		})
	}
	return out
}

func (s *DeploymentOrchestratorService) ListApplicationActivity(ctx context.Context, f contracts.AppActivityFilter) ([]contracts.ApplicationActivityEntry, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_application_activity.service", func(ctx context.Context) ([]contracts.ApplicationActivityEntry, error) {
		if _, err := s.GetApplication(ctx, f.TenantID, f.AppID); err != nil {
			return nil, err
		}
		return s.appRepo.ListAppActivity(ctx, f)
	})
}

func (s *DeploymentOrchestratorService) GetApplicationConfiguration(ctx context.Context, tenantID, appID string) (contracts.ApplicationConfigurationSummary, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_application_configuration.service", func(ctx context.Context) (contracts.ApplicationConfigurationSummary, error) {
		app, err := s.GetApplication(ctx, tenantID, appID)
		if err != nil {
			return contracts.ApplicationConfigurationSummary{}, err
		}
		envs, err := s.appRepo.ListAppEnvironments(ctx, tenantID, appID, s.appCfg.MaxAppEnvironments, "")
		if err != nil {
			return contracts.ApplicationConfigurationSummary{}, err
		}
		return contracts.ApplicationConfigurationSummary{AppID: app.ID, Source: app.Source, Environments: envs}, nil
	})
}

func (s *DeploymentOrchestratorService) GetApplicationStorage(ctx context.Context, tenantID, appID string) (contracts.ApplicationStorage, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_application_storage.service", func(ctx context.Context) (contracts.ApplicationStorage, error) {
		if _, err := s.GetApplication(ctx, tenantID, appID); err != nil {
			return contracts.ApplicationStorage{}, err
		}
		vols, err := s.appRepo.ListAppStorage(ctx, tenantID, appID)
		if err != nil {
			return contracts.ApplicationStorage{}, err
		}
		return contracts.ApplicationStorage{AppID: appID, Volumes: vols}, nil
	})
}

func (s *DeploymentOrchestratorService) ListAppEnvironments(ctx context.Context, tenantID, appID string, limit int, lastName string) ([]contracts.AppEnvironment, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_app_environments.service", func(ctx context.Context) ([]contracts.AppEnvironment, error) {
		if _, err := s.GetApplication(ctx, tenantID, appID); err != nil {
			return nil, err
		}
		return s.appRepo.ListAppEnvironments(ctx, tenantID, appID, limit, lastName)
	})
}

func (s *DeploymentOrchestratorService) CreateAppEnvironment(ctx context.Context, tenantID, appID string, req contracts.CreateAppEnvironmentRequest) (contracts.AppEnvironment, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.create_app_environment.service", func(ctx context.Context) (contracts.AppEnvironment, error) {
		if _, err := s.GetApplication(ctx, tenantID, appID); err != nil {
			return contracts.AppEnvironment{}, err
		}
		if err := rules.ValidateCreateAppEnv(req); err != nil {
			return contracts.AppEnvironment{}, err
		}
		if req.Target.Type == "KUBERNETES" {
			if err := s.requireOwnCluster(req.Target.ClusterID, contracts.PointerTargetCluster); err != nil {
				return contracts.AppEnvironment{}, err
			}
		}
		if req.Target.Type == "DOCKER" && s.dockerRuntime != nil {
			ok, err := s.dockerRuntime.HostExists(ctx, tenantID, req.Target.HostID)
			if err != nil {
				return contracts.AppEnvironment{}, err
			}
			if !ok {
				return contracts.AppEnvironment{}, sharedErrors.NewNotFoundError("referenced docker host not found")
			}
		}
		env := contracts.AppEnvironment{
			TenantID: tenantID, Name: req.Name, AppID: appID, Target: req.Target,
			Status: "ACTIVE", RequiresApproval: req.RequiresApproval, Version: 1, CreatedAt: time.Now().UTC(),
		}
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: appID, EventType: "deployment_orchestrator.environment.created", Payload: map[string]any{"appId": appID, "environment": req.Name}}
		return s.appRepo.CreateAppEnvironment(ctx, env, evt)
	})
}

func (s *DeploymentOrchestratorService) TriggerAppBuild(ctx context.Context, tenantID, appID, actorID string, req contracts.TriggerBuildRequest) (contracts.Build, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.trigger_app_build.service", func(ctx context.Context) (contracts.Build, error) {
		if _, err := s.GetApplication(ctx, tenantID, appID); err != nil {
			return contracts.Build{}, err
		}
		if err := rules.ValidateTriggerBuild(req, s.appCfg.MaxBuildArgs, s.appCfg.MaxBuildTags); err != nil {
			return contracts.Build{}, err
		}
		return contracts.Build{}, sharedErrors.NewDownstreamUnavailableError("application build runner is not available")
	})
}

func (s *DeploymentOrchestratorService) ListAppBuilds(ctx context.Context, f contracts.BuildListFilter) ([]contracts.Build, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_app_builds.service", func(ctx context.Context) ([]contracts.Build, error) {
		if _, err := s.GetApplication(ctx, f.TenantID, f.AppID); err != nil {
			return nil, err
		}
		return s.appRepo.ListBuildsByApp(ctx, f)
	})
}

func (s *DeploymentOrchestratorService) GetBuild(ctx context.Context, tenantID, buildID string) (contracts.Build, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_build.service", func(ctx context.Context) (contracts.Build, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.Build{}, err
		}
		if !rules.IsValidBuildID(buildID) {
			return contracts.Build{}, sharedErrors.NewValidationError("buildId must match ^bld_[0-9a-f]{26}$").At("buildId")
		}
		return s.appRepo.GetBuildByID(ctx, tenantID, buildID)
	})
}

func (s *DeploymentOrchestratorService) ListBuildLogs(ctx context.Context, f contracts.ResourceLogFilter) ([]contracts.LogLine, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_build_logs.service", func(ctx context.Context) ([]contracts.LogLine, error) {
		if _, err := s.GetBuild(ctx, f.TenantID, f.ResID); err != nil {
			return nil, err
		}
		f.Kind = "BUILD"
		return s.appRepo.ListBuildLogs(ctx, f)
	})
}

func (s *DeploymentOrchestratorService) CancelBuild(ctx context.Context, tenantID, buildID string) (contracts.AsyncOperation, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.cancel_build.service", func(ctx context.Context) (contracts.AsyncOperation, error) {
		b, err := s.GetBuild(ctx, tenantID, buildID)
		if err != nil {
			return contracts.AsyncOperation{}, err
		}
		if !rules.CanCancelBuild(b.Status) {
			return contracts.AsyncOperation{}, sharedErrors.NewConflictError("build is already in terminal state")
		}
		op := s.newAsyncOperation("BUILD_CANCEL", "BUILD", buildID, "/api/v1/builds/"+buildID)
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: buildID, EventType: "deployment_orchestrator.build.cancelled", Payload: map[string]any{"buildId": buildID}}
		return s.appRepo.CancelBuild(ctx, tenantID, buildID, op, evt)
	})
}

func (s *DeploymentOrchestratorService) RetryBuild(ctx context.Context, tenantID, buildID, actorID string) (contracts.Build, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.retry_build.service", func(ctx context.Context) (contracts.Build, error) {
		if _, err := s.GetBuild(ctx, tenantID, buildID); err != nil {
			return contracts.Build{}, err
		}
		return contracts.Build{}, sharedErrors.NewDownstreamUnavailableError("application build runner is not available")
	})
}

func (s *DeploymentOrchestratorService) ListBuildArtifacts(ctx context.Context, tenantID, buildID, lastID string, limit int) ([]contracts.BuildArtifact, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_build_artifacts.service", func(ctx context.Context) ([]contracts.BuildArtifact, error) {
		if _, err := s.GetBuild(ctx, tenantID, buildID); err != nil {
			return nil, err
		}
		return s.appRepo.ListBuildArtifacts(ctx, tenantID, buildID, lastID, limit)
	})
}

func (s *DeploymentOrchestratorService) deployableEnvironment(ctx context.Context, tenantID, appID string, req contracts.CreateDeploymentRequest) (env contracts.AppEnvironment, err error) {
	if _, err = s.GetApplication(ctx, tenantID, appID); err != nil {
		return env, err
	}
	if env, err = s.appRepo.GetAppEnvironment(ctx, tenantID, appID, req.Environment); err != nil {
		return env, err
	}
	if err = rules.ValidateCreateAppDeployment(req, env); err != nil {
		return env, err
	}
	if env.Target.Type == "KUBERNETES" {
		err = s.requireOwnCluster(env.Target.ClusterID, contracts.PointerTargetCluster)
	}
	return env, err
}

func (s *DeploymentOrchestratorService) CreateAppDeployment(ctx context.Context, tenantID, appID, actorID string, req contracts.CreateDeploymentRequest) (contracts.AsyncOperation, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.create_app_deployment.service", func(ctx context.Context) (contracts.AsyncOperation, error) {
		env, err := s.deployableEnvironment(ctx, tenantID, appID, req)
		if err != nil {
			return contracts.AsyncOperation{}, err
		}
		dep := s.buildNewAppDeployment(tenantID, appID, actorID, env, req)
		if prev, ok, _ := s.appRepo.GetLatestReadyAppDeployment(ctx, tenantID, appID, req.Environment); ok {
			dep.PreviousDeploymentID = prev.ID
		}
		eventType := contracts.EventAppDeploymentRequested
		if env.RequiresApproval {
			dep.Status, eventType = contracts.DeploymentAwaitingApproval, contracts.EventAppDeploymentApprovalRequested
		}
		if dep.Status == contracts.DeploymentPending && dep.Target.Type == "DOCKER" && s.dockerRuntime != nil {
			if dErr := s.dockerRuntime.DeployAppToDocker(ctx, tenantID, dep); dErr != nil {
				return contracts.AsyncOperation{}, dErr
			}
		}
		op := s.newAsyncOperation("DEPLOYMENT_CREATE", "DEPLOYMENT", dep.ID, "/api/v1/deployments/"+dep.ID)
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: dep.ID, EventType: eventType, Payload: map[string]any{"deploymentId": dep.ID, "appId": appID, "actorId": actorID}}
		return s.appRepo.CreateAppDeployment(ctx, dep, op, evt)
	})
}

func (s *DeploymentOrchestratorService) buildNewAppDeployment(tenantID, appID, actorID string, env contracts.AppEnvironment, req contracts.CreateDeploymentRequest) contracts.ApplicationDeployment {
	now := time.Now().UTC()
	id := newAppHexID("drun")
	return contracts.ApplicationDeployment{
		TenantID: tenantID, ID: id, AppID: appID, Environment: env.Name, Target: env.Target,
		Image: req.Image, Runtime: req.Runtime, Strategy: req.Strategy, Status: "PENDING", Network: req.Network,
		Phases: []contracts.DeploymentPhase{{Name: "VALIDATE", Status: "PENDING"}}, BuildID: req.BuildID, Reason: req.Reason,
		RequestedBy: &contracts.ActorRef{Type: "USER", ID: actorID}, Version: 1, CreatedAt: now, UpdatedAt: now,
		Links: &contracts.DeploymentLinks{Self: "/api/v1/deployments/" + id, App: "/api/v1/apps/" + appID},
	}
}

func (s *DeploymentOrchestratorService) IsRegistryReferenced(ctx context.Context, tenantID, registryID string) (bool, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.is_registry_referenced.service", func(ctx context.Context) (bool, error) {
		if err := s.requireAppRepo(); err != nil {
			return false, err
		}
		return s.appRepo.IsRegistryReferenced(ctx, tenantID, registryID)
	})
}

func (s *DeploymentOrchestratorService) ListAppDeployments(ctx context.Context, filter contracts.AppDeployFilter) ([]contracts.ApplicationDeployment, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_app_deployments.service", func(ctx context.Context) ([]contracts.ApplicationDeployment, error) {
		if _, err := s.GetApplication(ctx, filter.TenantID, filter.AppID); err != nil {
			return nil, err
		}
		return s.appRepo.ListAppDeployments(ctx, filter)
	})
}

func (s *DeploymentOrchestratorService) GetDeploymentStatus(ctx context.Context, tenantID, depID string) (contracts.DeploymentStatusView, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_deployment_status.service", func(ctx context.Context) (contracts.DeploymentStatusView, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.DeploymentStatusView{}, err
		}
		dep, err := s.appRepo.GetAppDeploymentByID(ctx, tenantID, depID)
		if err != nil {
			return contracts.DeploymentStatusView{}, err
		}
		view := contracts.DeploymentStatusView{
			DeploymentID: dep.ID, Status: dep.Status, Phases: dep.Phases, Failure: dep.Failure, ObservedAt: time.Now().UTC(),
		}
		s.addPods(ctx, dep, &view)
		return view, nil
	})
}

func (s *DeploymentOrchestratorService) addPods(ctx context.Context, dep contracts.ApplicationDeployment, view *contracts.DeploymentStatusView) {
	if dep.Target.Type != "KUBERNETES" || s.workloads == nil {
		return
	}
	view.Health, view.PodsUnavailable = "UNKNOWN", true
	name, found, err := s.appRepo.ResolveAppName(ctx, dep.TenantID, dep.AppID)
	if err != nil || !found {
		return
	}
	req, err := rules.AppDeployRequest(dep, name, s.appPolicy())
	if err != nil {
		return
	}
	view.ServiceName, view.Namespace = req.ServiceName, req.Namespace
	pods, err := s.workloads.ListWorkloadPods(ctx, req)
	if err != nil {
		instrument.AddEvent(ctx, "deployment.pods.unavailable")
		return
	}
	view.Pods, view.PodsUnavailable = pods, false
	view.Replicas, view.Health = podHealth(pods, int(dep.Runtime.Replicas))
}

func podHealth(pods []contracts.DeploymentPod, desired int) (map[string]any, string) {
	ready := 0
	for _, p := range pods {
		if p.Ready {
			ready++
		}
	}
	health := "DEGRADED"
	switch {
	case ready >= desired && ready > 0:
		health = "HEALTHY"
	case ready == 0 && desired > 0:
		health = "UNHEALTHY"
	}
	return map[string]any{"desired": desired, "ready": ready, "unavailable": max(desired-ready, 0)}, health
}

func (s *DeploymentOrchestratorService) ListDeploymentLogs(ctx context.Context, tenantID, depID string, afterSeq int64, limit int) ([]contracts.LogLine, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_deployment_logs.service", func(ctx context.Context) ([]contracts.LogLine, error) {
		if err := s.requireAppRepo(); err != nil {
			return nil, err
		}
		if _, err := s.appRepo.GetAppDeploymentByID(ctx, tenantID, depID); err != nil {
			return nil, err
		}
		return s.appRepo.ListDeploymentLogs(ctx, tenantID, depID, afterSeq, limit)
	})
}

func (s *DeploymentOrchestratorService) ListDeploymentEvents(ctx context.Context, tenantID, depID string, lastSeq int64, limit int) ([]contracts.DeploymentEvent, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_deployment_events.service", func(ctx context.Context) ([]contracts.DeploymentEvent, error) {
		if err := s.requireAppRepo(); err != nil {
			return nil, err
		}
		if _, err := s.appRepo.GetAppDeploymentByID(ctx, tenantID, depID); err != nil {
			return nil, err
		}
		return s.appRepo.ListDeploymentEvents(ctx, tenantID, depID, lastSeq, limit)
	})
}

func (s *DeploymentOrchestratorService) GetDeploymentDiff(ctx context.Context, tenantID, depID, againstID string) (contracts.DeploymentDiff, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_deployment_diff.service", func(ctx context.Context) (contracts.DeploymentDiff, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.DeploymentDiff{}, err
		}
		toDep, err := s.appRepo.GetAppDeploymentByID(ctx, tenantID, depID)
		if err != nil {
			return contracts.DeploymentDiff{}, err
		}
		baseID := strings.TrimSpace(againstID)
		if baseID == "" {
			baseID = toDep.PreviousDeploymentID
		}
		if baseID == "" {
			return contracts.DeploymentDiff{FromDeploymentID: depID, ToDeploymentID: depID, Changes: []contracts.DeploymentDiffChange{}}, nil
		}
		fromDep, err := s.appRepo.GetAppDeploymentByID(ctx, tenantID, baseID)
		if err != nil {
			return contracts.DeploymentDiff{}, err
		}
		return rules.ComputeDeploymentDiff(fromDep, toDep), nil
	})
}

func (s *DeploymentOrchestratorService) CancelAppDeployment(ctx context.Context, tenantID, depID string) (contracts.AsyncOperation, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.cancel_app_deployment.service", func(ctx context.Context) (contracts.AsyncOperation, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.AsyncOperation{}, err
		}
		dep, err := s.appRepo.GetAppDeploymentByID(ctx, tenantID, depID)
		if err != nil {
			return contracts.AsyncOperation{}, err
		}
		if !rules.CanCancelDeployment(dep.Status) {
			return contracts.AsyncOperation{}, sharedErrors.NewConflictError("deployment is already in terminal state")
		}
		op := s.newAsyncOperation("DEPLOYMENT_CANCEL", "DEPLOYMENT", depID, "/api/v1/deployments/"+depID)
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: depID, EventType: contracts.EventAppDeploymentCancelled, Payload: map[string]any{"deploymentId": depID}}
		return s.appRepo.CancelAppDeployment(ctx, tenantID, depID, op, evt)
	})
}
