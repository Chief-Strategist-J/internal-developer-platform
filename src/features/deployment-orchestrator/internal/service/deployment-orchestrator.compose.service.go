/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR DOCKER COMPOSE SERVICE (V.3 role 07)

 1. Role:
    - Coordinates Docker Compose project registration, listing, inspection, deploy/up/down/restart
    lifecycle orchestration, YAML validation, container discovery, log streaming, and redacted config export.
 2. Invariants:
    - Redacts sensitive environment values before returning ComposeConfig.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *DeploymentOrchestratorService) CreateComposeProject(ctx context.Context, tenantID string, req contracts.CreateComposeProjectRequest) (contracts.ComposeProject, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.create_compose_project.service", func(ctx context.Context) (contracts.ComposeProject, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.ComposeProject{}, err
		}
		services, err := rules.ValidateCreateComposeProject(req, s.appCfg.ComposeValidateMaxBytes)
		if err != nil {
			return contracts.ComposeProject{}, err
		}
		if err := s.ensureDockerHost(ctx, tenantID, req.HostID); err != nil {
			return contracts.ComposeProject{}, err
		}
		now := time.Now().UTC()
		proj := contracts.ComposeProject{
			TenantID: tenantID, ID: newAppHexID("cmp"), Name: req.Name, HostID: req.HostID,
			AppID: req.AppID, Environment: req.Environment, Status: "DEFINED",
			File: req.File, Services: services, Revision: 1, Version: 1, CreatedAt: now, UpdatedAt: &now,
		}
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: proj.ID, EventType: "deployment_orchestrator.compose.created", Payload: map[string]any{"projectId": proj.ID}}
		return s.appRepo.CreateComposeProject(ctx, proj, evt)
	})
}

func (s *DeploymentOrchestratorService) ensureDockerHost(ctx context.Context, tenantID, hostID string) error {
	if s.dockerRuntime == nil {
		return nil
	}
	ok, err := s.dockerRuntime.HostExists(ctx, tenantID, hostID)
	if err != nil {
		return err
	}
	if !ok {
		return sharedErrors.NewNotFoundError("referenced docker host not found")
	}
	return nil
}

func (s *DeploymentOrchestratorService) ListComposeProjects(ctx context.Context, filter contracts.ComposeListFilter) ([]contracts.ComposeProject, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_compose_projects.service", func(ctx context.Context) ([]contracts.ComposeProject, error) {
		if err := s.requireAppRepo(); err != nil {
			return nil, err
		}
		return s.appRepo.ListComposeProjects(ctx, filter)
	})
}

func (s *DeploymentOrchestratorService) GetComposeProject(ctx context.Context, tenantID, projectID string) (contracts.ComposeProject, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_compose_project.service", func(ctx context.Context) (contracts.ComposeProject, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.ComposeProject{}, err
		}
		if !rules.IsValidComposeID(projectID) {
			return contracts.ComposeProject{}, sharedErrors.NewValidationError("projectId must match ^cmp_[0-9a-f]{26}$").At("projectId")
		}
		return s.appRepo.GetComposeProjectByID(ctx, tenantID, projectID)
	})
}

func (s *DeploymentOrchestratorService) ExecuteComposeAction(ctx context.Context, tenantID, projectID, action string, services []string) (contracts.AsyncOperation, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.execute_compose_action.service", func(ctx context.Context) (contracts.AsyncOperation, error) {
		proj, err := s.GetComposeProject(ctx, tenantID, projectID)
		if err != nil {
			return contracts.AsyncOperation{}, err
		}
		if s.dockerRuntime == nil {
			return contracts.AsyncOperation{}, sharedErrors.NewDownstreamUnavailableError("docker runtime is not available")
		}
		if err := s.dockerRuntime.ExecuteComposeAction(ctx, tenantID, proj, action, services); err != nil {
			return contracts.AsyncOperation{}, err
		}
		nextStatus := composeNextStatus(action)
		proj.Status = nextStatus
		op := s.newAsyncOperation("COMPOSE_"+strings.ToUpper(action), "COMPOSE_PROJECT", proj.ID, "/api/v1/compose/projects/"+proj.ID)
		evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: proj.ID, EventType: "deployment_orchestrator.compose." + action, Payload: map[string]any{"projectId": proj.ID}}
		return s.appRepo.RecordComposeOperation(ctx, proj, op, evt)
	})
}

func composeNextStatus(action string) string {
	switch action {
	case "down":
		return "DOWN"
	default:
		return "UP"
	}
}

func (s *DeploymentOrchestratorService) ValidateComposeProject(ctx context.Context, tenantID, projectID string) (contracts.ComposeValidationResult, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.validate_compose_project.service", func(ctx context.Context) (contracts.ComposeValidationResult, error) {
		proj, err := s.GetComposeProject(ctx, tenantID, projectID)
		if err != nil {
			return contracts.ComposeValidationResult{}, err
		}
		content, err := s.resolveComposeContent(ctx, tenantID, proj)
		if err != nil {
			return contracts.ComposeValidationResult{}, err
		}
		_, res := rules.ParseAndValidateComposeYAML(content)
		return res, nil
	})
}

func (s *DeploymentOrchestratorService) ListComposeServices(ctx context.Context, tenantID, projectID string) ([]contracts.ComposeService, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_compose_services.service", func(ctx context.Context) ([]contracts.ComposeService, error) {
		proj, err := s.GetComposeProject(ctx, tenantID, projectID)
		if err != nil {
			return nil, err
		}
		if s.dockerRuntime != nil {
			if live, lErr := s.dockerRuntime.ListComposeContainers(ctx, tenantID, projectID); lErr == nil && len(live) > 0 {
				return live, nil
			}
		}
		if proj.Services == nil {
			return []contracts.ComposeService{}, nil
		}
		return proj.Services, nil
	})
}

func (s *DeploymentOrchestratorService) ListComposeLogs(ctx context.Context, tenantID, projectID, serviceName string, tail int) ([]contracts.LogLine, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_compose_logs.service", func(ctx context.Context) ([]contracts.LogLine, error) {
		proj, err := s.GetComposeProject(ctx, tenantID, projectID)
		if err != nil {
			return nil, err
		}
		if tail <= 0 {
			tail = s.appCfg.DefaultLogTail
		}
		if s.appCfg.MaxLogTail > 0 && tail > s.appCfg.MaxLogTail {
			return nil, sharedErrors.NewValidationError(fmt.Sprintf("tail must be at most %d", s.appCfg.MaxLogTail)).AtQuery("tail")
		}
		if s.dockerRuntime != nil {
			if live, lErr := s.dockerRuntime.StreamComposeLogs(ctx, tenantID, proj.HostID, serviceName, tail); lErr == nil && len(live) > 0 {
				return live, nil
			}
		}
		return s.appRepo.ListComposeLogs(ctx, tenantID, projectID, serviceName, tail)
	})
}

func (s *DeploymentOrchestratorService) GetComposeConfig(ctx context.Context, tenantID, projectID string) (contracts.ComposeConfig, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_compose_config.service", func(ctx context.Context) (contracts.ComposeConfig, error) {
		proj, err := s.GetComposeProject(ctx, tenantID, projectID)
		if err != nil {
			return contracts.ComposeConfig{}, err
		}
		content, err := s.resolveComposeContent(ctx, tenantID, proj)
		if err != nil {
			return contracts.ComposeConfig{}, err
		}
		redactedContent, redactedKeys := rules.RedactComposeContent(content)
		return contracts.ComposeConfig{ProjectID: proj.ID, Revision: proj.Revision, Format: "YAML", Content: redactedContent, RedactedKeys: redactedKeys}, nil
	})
}

func (s *DeploymentOrchestratorService) resolveComposeContent(ctx context.Context, tenantID string, proj contracts.ComposeProject) (string, error) {
	if proj.File.Type == "INLINE" {
		return proj.File.Content, nil
	}
	if s.appSource == nil {
		return "", sharedErrors.NewDownstreamUnavailableError("source-control bridge is unavailable to resolve compose repository file")
	}
	res, err := s.appSource.FetchFileFromRepo(ctx, tenantID, proj.File.RepositoryID, proj.File.Ref, proj.File.Path)
	if err != nil {
		return "", err
	}
	return res.Content, nil
}
