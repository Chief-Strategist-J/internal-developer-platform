/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM WORKSPACES, PLANS, RUNS & TARGETS SERVICE (V.3 role 06, G-11)

 1. Role:
    - Orchestrates Terraform workspaces (supporting BOTH approved catalog templates AND user-uploaded
    Terraform repos), variables, state metadata, plans/approvals/applies, runs, drift reports, and targets.
 2. Invariants:
    - Pure service layer: uses s.deps.Now() and s.deps.NewID(); zero inline comments below header.
*/
package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (s *InfrastructureAsCodeService) CreateProject(ctx context.Context, who contracts.Principal, req contracts.CreateProjectRequest) (contracts.InfrastructureProject, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"create_project", func(ctx context.Context) (contracts.InfrastructureProject, error) {
		return s.createProject(ctx, who, req)
	})
}

func (s *InfrastructureAsCodeService) createProject(ctx context.Context, who contracts.Principal, req contracts.CreateProjectRequest) (contracts.InfrastructureProject, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.InfrastructureProject{}, err
	}
	if err := ruled(ctx, "create_project", func() error { return rules.ValidateCreateProject(req) }); err != nil {
		return contracts.InfrastructureProject{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.InfrastructureProject{}, err
	}
	now := s.deps.Now().UTC()
	p := contracts.InfrastructureProject{
		TenantID: who.TenantID, ProjectID: s.deps.NewID("prj_"), Name: req.Name, Slug: req.Slug,
		Description: req.Description, OwnerTeam: req.OwnerTeam, CostCenter: req.CostCenter,
		Status: "ACTIVE", Labels: req.Labels, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: p.ProjectID, EventType: "iac.project.created", Payload: map[string]any{"projectId": p.ProjectID}}
	return repo.CreateProject(ctx, p, evt)
}

func (s *InfrastructureAsCodeService) ListProjects(ctx context.Context, who contracts.Principal, status, lastID string, limit int) ([]contracts.InfrastructureProject, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_projects", func(ctx context.Context) ([]contracts.InfrastructureProject, error) {
		return s.listProjects(ctx, who, status, lastID, limit)
	})
}

func (s *InfrastructureAsCodeService) listProjects(ctx context.Context, who contracts.Principal, status, lastID string, limit int) ([]contracts.InfrastructureProject, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListProjects(ctx, who.TenantID, status, lastID, limit)
}

func (s *InfrastructureAsCodeService) GetProject(ctx context.Context, who contracts.Principal, projID string) (contracts.InfrastructureProject, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_project", func(ctx context.Context) (contracts.InfrastructureProject, error) {
		return s.getProject(ctx, who, projID)
	})
}

func (s *InfrastructureAsCodeService) getProject(ctx context.Context, who contracts.Principal, projID string) (contracts.InfrastructureProject, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.InfrastructureProject{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.InfrastructureProject{}, err
	}
	return repo.GetProject(ctx, who.TenantID, projID)
}

func (s *InfrastructureAsCodeService) UpdateProject(ctx context.Context, who contracts.Principal, projID, ifMatch string, req contracts.UpdateProjectRequest) (contracts.InfrastructureProject, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"update_project", func(ctx context.Context) (contracts.InfrastructureProject, error) {
		return s.updateProject(ctx, who, projID, ifMatch, req)
	})
}

func (s *InfrastructureAsCodeService) updateProject(ctx context.Context, who contracts.Principal, projID, ifMatch string, req contracts.UpdateProjectRequest) (contracts.InfrastructureProject, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.InfrastructureProject{}, err
	}
	cur, err := s.GetProject(ctx, who, projID)
	if err != nil {
		return contracts.InfrastructureProject{}, err
	}
	if req.Name != nil {
		cur.Name = *req.Name
	}
	if req.Description != nil {
		cur.Description = *req.Description
	}
	if req.OwnerTeam != nil {
		cur.OwnerTeam = *req.OwnerTeam
	}
	if req.CostCenter != nil {
		cur.CostCenter = *req.CostCenter
	}
	if req.Labels != nil {
		cur.Labels = req.Labels
	}
	cur.UpdatedAt = s.deps.Now().UTC()
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: cur.ProjectID, EventType: "iac.project.updated", Payload: map[string]any{"projectId": cur.ProjectID}}
	repo, _ := s.progRepo()
	return repo.UpdateProject(ctx, cur, want, evt)
}

func (s *InfrastructureAsCodeService) ArchiveProject(ctx context.Context, who contracts.Principal, projID, ifMatch string) (contracts.InfrastructureProject, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"archive_project", func(ctx context.Context) (contracts.InfrastructureProject, error) {
		return s.archiveProject(ctx, who, projID, ifMatch)
	})
}

func (s *InfrastructureAsCodeService) archiveProject(ctx context.Context, who contracts.Principal, projID, ifMatch string) (contracts.InfrastructureProject, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.InfrastructureProject{}, err
	}
	cur, err := s.GetProject(ctx, who, projID)
	if err != nil {
		return contracts.InfrastructureProject{}, err
	}
	now := s.deps.Now().UTC()
	cur.Status, cur.ArchivedAt, cur.UpdatedAt = "ARCHIVED", &now, now
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: cur.ProjectID, EventType: "iac.project.archived", Payload: map[string]any{"projectId": cur.ProjectID}}
	repo, _ := s.progRepo()
	return repo.UpdateProject(ctx, cur, want, evt)
}

func (s *InfrastructureAsCodeService) CreateEnvironment(ctx context.Context, who contracts.Principal, projID string, req contracts.CreateInfraEnvironmentRequest) (contracts.InfrastructureEnvironment, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"create_environment", func(ctx context.Context) (contracts.InfrastructureEnvironment, error) {
		return s.createEnvironment(ctx, who, projID, req)
	})
}

func (s *InfrastructureAsCodeService) createEnvironment(ctx context.Context, who contracts.Principal, projID string, req contracts.CreateInfraEnvironmentRequest) (contracts.InfrastructureEnvironment, error) {
	if _, err := s.GetProject(ctx, who, projID); err != nil {
		return contracts.InfrastructureEnvironment{}, err
	}
	repo, _ := s.progRepo()
	if err := s.usableConnection(ctx, repo, who.TenantID, req.ConnectionID); err != nil {
		return contracts.InfrastructureEnvironment{}, err
	}
	now := s.deps.Now().UTC()
	env := contracts.InfrastructureEnvironment{
		TenantID: who.TenantID, EnvironmentID: s.deps.NewID("env_"), ProjectID: projID,
		Name: req.Name, Tier: req.Tier, ConnectionID: req.ConnectionID, DefaultRegion: req.DefaultRegion,
		ApprovalsRequired: req.ApprovalsRequired != nil && *req.ApprovalsRequired, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: env.EnvironmentID, EventType: "iac.environment.created", Payload: map[string]any{"environmentId": env.EnvironmentID}}
	return repo.CreateEnvironment(ctx, env, evt)
}

func (s *InfrastructureAsCodeService) ListEnvironments(ctx context.Context, who contracts.Principal, projID, lastID string, limit int) ([]contracts.InfrastructureEnvironment, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_environments", func(ctx context.Context) ([]contracts.InfrastructureEnvironment, error) {
		return s.listEnvironments(ctx, who, projID, lastID, limit)
	})
}

func (s *InfrastructureAsCodeService) listEnvironments(ctx context.Context, who contracts.Principal, projID, lastID string, limit int) ([]contracts.InfrastructureEnvironment, error) {
	if _, err := s.GetProject(ctx, who, projID); err != nil {
		return nil, err
	}
	repo, _ := s.progRepo()
	return repo.ListEnvironments(ctx, who.TenantID, projID, lastID, limit)
}

func (s *InfrastructureAsCodeService) CreateWorkspace(ctx context.Context, who contracts.Principal, req contracts.CreateWorkspaceRequest) (contracts.TerraformWorkspace, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"create_workspace", func(ctx context.Context) (contracts.TerraformWorkspace, error) {
		return s.createWorkspace(ctx, who, req)
	})
}

func (s *InfrastructureAsCodeService) createWorkspace(ctx context.Context, who contracts.Principal, req contracts.CreateWorkspaceRequest) (contracts.TerraformWorkspace, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	if err := ruled(ctx, "create_workspace", func() error { return rules.ValidateCreateWorkspace(req) }); err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	env, err := repo.GetEnvironment(ctx, who.TenantID, req.EnvironmentID)
	if err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	conn, err := repo.GetConnection(ctx, who.TenantID, env.ConnectionID)
	if err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	if err := rules.RequireUsable(conn); err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	return s.persistNewWorkspace(ctx, who, req, env, conn)
}

func (s *InfrastructureAsCodeService) usableConnection(ctx context.Context, repo ports.ProgramRepositoryPort, tenantID, connID string) error {
	conn, err := repo.GetConnection(ctx, tenantID, connID)
	if err != nil {
		return err
	}
	return rules.RequireUsable(conn)
}

func (s *InfrastructureAsCodeService) persistNewWorkspace(ctx context.Context, who contracts.Principal, req contracts.CreateWorkspaceRequest, env contracts.InfrastructureEnvironment, conn contracts.CloudConnection) (contracts.TerraformWorkspace, error) {
	now := s.deps.Now().UTC()
	dd := contracts.DriftDetectionSpec{Enabled: false, IntervalHours: int(s.deps.Policy.DriftInterval / time.Hour)}
	if req.DriftDetection != nil {
		dd = *req.DriftDetection
	}
	ws := contracts.TerraformWorkspace{
		TenantID: who.TenantID, WorkspaceID: s.deps.NewID("ws_"), ProjectID: env.ProjectID,
		EnvironmentID: env.EnvironmentID, Name: req.Name, TemplateID: req.TemplateID, TemplateVersion: req.TemplateVersion,
		RepositoryID: req.RepositoryID, Ref: req.Ref, WorkingDir: req.WorkingDir, ConnectionID: conn.ConnectionID,
		Provider: conn.Provider, Region: req.Region, Status: "READY", ConfigurationVersionID: s.deps.NewID("cv_"),
		DriftDetection: dd, TerraformVersion: s.deps.Policy.TerraformVersion, Labels: req.Labels, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: ws.WorkspaceID, EventType: "iac.workspace.created", Payload: map[string]any{"workspaceId": ws.WorkspaceID}}
	repo, _ := s.progRepo()
	return repo.CreateWorkspace(ctx, ws, evt)
}

func (s *InfrastructureAsCodeService) ListWorkspaces(ctx context.Context, who contracts.Principal, f contracts.WorkspaceListFilter) ([]contracts.TerraformWorkspace, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_workspaces", func(ctx context.Context) ([]contracts.TerraformWorkspace, error) {
		return s.listWorkspaces(ctx, who, f)
	})
}

func (s *InfrastructureAsCodeService) listWorkspaces(ctx context.Context, who contracts.Principal, f contracts.WorkspaceListFilter) ([]contracts.TerraformWorkspace, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListWorkspaces(ctx, who.TenantID, f)
}

func (s *InfrastructureAsCodeService) GetWorkspace(ctx context.Context, who contracts.Principal, wsID string) (contracts.TerraformWorkspace, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_workspace", func(ctx context.Context) (contracts.TerraformWorkspace, error) {
		return s.getWorkspace(ctx, who, wsID)
	})
}

func (s *InfrastructureAsCodeService) getWorkspace(ctx context.Context, who contracts.Principal, wsID string) (contracts.TerraformWorkspace, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	return repo.GetWorkspace(ctx, who.TenantID, wsID)
}

func (s *InfrastructureAsCodeService) UpdateWorkspace(ctx context.Context, who contracts.Principal, wsID, ifMatch string, req contracts.UpdateWorkspaceRequest) (contracts.TerraformWorkspace, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"update_workspace", func(ctx context.Context) (contracts.TerraformWorkspace, error) {
		return s.updateWorkspace(ctx, who, wsID, ifMatch, req)
	})
}

func (s *InfrastructureAsCodeService) updateWorkspace(ctx context.Context, who contracts.Principal, wsID, ifMatch string, req contracts.UpdateWorkspaceRequest) (contracts.TerraformWorkspace, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	cur, err := s.GetWorkspace(ctx, who, wsID)
	if err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	applyWSPatch(&cur, req, s.deps.NewID("cv_"), s.deps.Now().UTC())
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: cur.WorkspaceID, EventType: "iac.workspace.updated", Payload: map[string]any{"workspaceId": cur.WorkspaceID}}
	repo, _ := s.progRepo()
	return repo.UpdateWorkspace(ctx, cur, want, evt)
}

func (s *InfrastructureAsCodeService) ArchiveWorkspace(ctx context.Context, who contracts.Principal, wsID, ifMatch string) (contracts.TerraformWorkspace, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"archive_workspace", func(ctx context.Context) (contracts.TerraformWorkspace, error) {
		return s.archiveWorkspace(ctx, who, wsID, ifMatch)
	})
}

func (s *InfrastructureAsCodeService) archiveWorkspace(ctx context.Context, who contracts.Principal, wsID, ifMatch string) (contracts.TerraformWorkspace, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	cur, err := s.GetWorkspace(ctx, who, wsID)
	if err != nil {
		return contracts.TerraformWorkspace{}, err
	}
	now := s.deps.Now().UTC()
	cur.Status, cur.ArchivedAt, cur.UpdatedAt = "ARCHIVED", &now, now
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: cur.WorkspaceID, EventType: "iac.workspace.archived", Payload: map[string]any{"workspaceId": cur.WorkspaceID}}
	repo, _ := s.progRepo()
	return repo.UpdateWorkspace(ctx, cur, want, evt)
}

func (s *InfrastructureAsCodeService) ListWorkspaceVariables(ctx context.Context, who contracts.Principal, wsID string) ([]contracts.WorkspaceVariable, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_workspace_variables", func(ctx context.Context) ([]contracts.WorkspaceVariable, error) {
		return s.listWorkspaceVariables(ctx, who, wsID)
	})
}

func (s *InfrastructureAsCodeService) listWorkspaceVariables(ctx context.Context, who contracts.Principal, wsID string) ([]contracts.WorkspaceVariable, error) {
	if _, err := s.GetWorkspace(ctx, who, wsID); err != nil {
		return nil, err
	}
	repo, _ := s.progRepo()
	return repo.ListWorkspaceVariables(ctx, who.TenantID, wsID)
}

func (s *InfrastructureAsCodeService) PutWorkspaceVariables(ctx context.Context, who contracts.Principal, wsID string, req contracts.SetWorkspaceVariablesRequest) ([]contracts.WorkspaceVariable, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"put_workspace_variables", func(ctx context.Context) ([]contracts.WorkspaceVariable, error) {
		return s.putWorkspaceVariables(ctx, who, wsID, req)
	})
}

func (s *InfrastructureAsCodeService) putWorkspaceVariables(ctx context.Context, who contracts.Principal, wsID string, req contracts.SetWorkspaceVariablesRequest) ([]contracts.WorkspaceVariable, error) {
	if _, err := s.GetWorkspace(ctx, who, wsID); err != nil {
		return nil, err
	}
	now := s.deps.Now().UTC()
	out := make([]contracts.WorkspaceVariable, 0, len(req.Variables))
	for _, in := range req.Variables {
		val := in.Value
		if in.Sensitive {
			val = ""
		}
		out = append(out, contracts.WorkspaceVariable{
			TenantID: who.TenantID, Key: in.Key, ValueType: in.ValueType, Sensitive: in.Sensitive,
			Value: val, ValueReferenceConfigured: in.SecretRef != "" || in.Sensitive,
			Description: in.Description, UpdatedAt: now, UpdatedBy: who.ID,
		})
	}
	repo, _ := s.progRepo()
	return repo.PutWorkspaceVariables(ctx, who.TenantID, wsID, out, ports.ProgramOutboxEvent{})
}

func (s *InfrastructureAsCodeService) DeleteWorkspaceVariable(ctx context.Context, who contracts.Principal, wsID, key string) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"delete_workspace_variable", func(ctx context.Context) error {
		return s.deleteWorkspaceVariable(ctx, who, wsID, key)
	})
}

func (s *InfrastructureAsCodeService) deleteWorkspaceVariable(ctx context.Context, who contracts.Principal, wsID, key string) error {
	if _, err := s.GetWorkspace(ctx, who, wsID); err != nil {
		return err
	}
	repo, _ := s.progRepo()
	return repo.DeleteWorkspaceVariable(ctx, who.TenantID, wsID, key, ports.ProgramOutboxEvent{})
}

func (s *InfrastructureAsCodeService) CreatePlanOrAction(ctx context.Context, who contracts.Principal, wsID, kind string) (contracts.TerraformProgramRun, contracts.TerraformPlan, error) {
	var first contracts.TerraformProgramRun
	var second contracts.TerraformPlan
	err := instrument.Span(ctx, contracts.SpanServicePrefix+"create_plan_or_action", func(ctx context.Context) (err error) {
		first, second, err = s.createPlanOrAction(ctx, who, wsID, kind)
		return err
	})
	return first, second, err
}

func (s *InfrastructureAsCodeService) createPlanOrAction(ctx context.Context, who contracts.Principal, wsID, kind string) (contracts.TerraformProgramRun, contracts.TerraformPlan, error) {
	ws, err := s.GetWorkspace(ctx, who, wsID)
	if err != nil {
		return contracts.TerraformProgramRun{}, contracts.TerraformPlan{}, err
	}
	return s.createPlanAndRun(ctx, who, ws, kind)
}

func (s *InfrastructureAsCodeService) createPlanAndRun(ctx context.Context, who contracts.Principal, ws contracts.TerraformWorkspace, kind string) (contracts.TerraformProgramRun, contracts.TerraformPlan, error) {
	now := s.deps.Now().UTC()
	run, plan := s.buildQueuedRunAndPlan(who, ws, kind, now)
	if err := s.runPlanEngineIfConfigured(ctx, who, ws, &run, &plan); err != nil {
		return run, plan, err
	}
	repo, _ := s.progRepo()
	if _, err := repo.CreatePlan(ctx, plan, []contracts.TerraformPlanChange{}, ports.ProgramOutboxEvent{}); err != nil {
		return run, plan, err
	}
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: run.RunID, EventType: "iac.terraform.run_queued", Payload: map[string]any{"runId": run.RunID, "planId": plan.PlanID}}
	createdRun, err := repo.CreateProgramRun(ctx, run, evt)
	return createdRun, plan, err
}

func (s *InfrastructureAsCodeService) buildQueuedRunAndPlan(who contracts.Principal, ws contracts.TerraformWorkspace, kind string, now time.Time) (contracts.TerraformProgramRun, contracts.TerraformPlan) {
	runID, planID := s.deps.NewID("run_"), s.deps.NewID("pln_")
	run := contracts.TerraformProgramRun{
		TenantID: who.TenantID, RunID: runID, WorkspaceID: ws.WorkspaceID, ProjectID: ws.ProjectID,
		Type: kind, Status: "QUEUED", PlanID: planID, ConfigurationVersionID: ws.ConfigurationVersionID,
		Trigger: "API", InitiatedBy: who.ID, Attempt: 1, QueuedAt: now, Version: 1,
	}
	plan := contracts.TerraformPlan{
		TenantID: who.TenantID, PlanID: planID, RunID: runID, WorkspaceID: ws.WorkspaceID, ProjectID: ws.ProjectID,
		Kind: kind, Operation: kind, Status: "GENERATED", Summary: map[string]int{"add": 0, "change": 0, "destroy": 0},
		Approval: map[string]any{}, PolicyCheck: map[string]any{"status": "NOT_EVALUATED"}, Bindings: []any{},
		Destructive: kind == "DESTROY_PLAN", ExpiresAt: now.Add(s.deps.Policy.PlanMaxAge),
		RequestedBy: who.ID, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	return run, plan
}

func (s *InfrastructureAsCodeService) runPlanEngineIfConfigured(ctx context.Context, who contracts.Principal, ws contracts.TerraformWorkspace, run *contracts.TerraformProgramRun, plan *contracts.TerraformPlan) error {
	if s.deps.Engine == nil {
		return nil
	}
	src := "template:" + ws.TemplateID + "@" + ws.TemplateVersion
	if ws.RepositoryID != "" {
		src = "repo:" + ws.RepositoryID + "@" + ws.Ref + ":" + ws.WorkingDir
	}
	req := contracts.PlanRequest{
		Run:    contracts.Run{PublicID: run.RunID, TenantID: who.TenantID, Cloud: ws.Provider, Module: ws.TemplateID, ModuleVersion: ws.TemplateVersion, StackKey: ws.WorkspaceID, Operation: run.Type, RequesterID: who.ID},
		Config: src, DryRun: true, Key: run.RunID,
	}
	res, err := s.deps.Engine.Plan(ctx, req)
	if err != nil {
		if errors.Is(err, contracts.ErrNotConfigured) {
			return nil
		}
		return err
	}
	plan.Summary["add"] = len(res.Summary.Doc.Resources)
	return nil
}

func (s *InfrastructureAsCodeService) GetPlan(ctx context.Context, who contracts.Principal, planID string) (contracts.TerraformPlan, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_plan", func(ctx context.Context) (contracts.TerraformPlan, error) {
		return s.getPlan(ctx, who, planID)
	})
}

func (s *InfrastructureAsCodeService) getPlan(ctx context.Context, who contracts.Principal, planID string) (contracts.TerraformPlan, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.TerraformPlan{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.TerraformPlan{}, err
	}
	return repo.GetPlan(ctx, who.TenantID, planID)
}

func (s *InfrastructureAsCodeService) GetPlanChanges(ctx context.Context, who contracts.Principal, planID string) ([]contracts.TerraformPlanChange, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_plan_changes", func(ctx context.Context) ([]contracts.TerraformPlanChange, error) {
		return s.getPlanChanges(ctx, who, planID)
	})
}

func (s *InfrastructureAsCodeService) getPlanChanges(ctx context.Context, who contracts.Principal, planID string) ([]contracts.TerraformPlanChange, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListPlanChanges(ctx, who.TenantID, planID)
}

func (s *InfrastructureAsCodeService) ApproveOrRejectPlan(ctx context.Context, who contracts.Principal, planID, ifMatch string, dec contracts.PlanDecision) (contracts.TerraformPlan, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"approve_or_reject_plan", func(ctx context.Context) (contracts.TerraformPlan, error) {
		return s.approveOrRejectPlan(ctx, who, planID, ifMatch, dec)
	})
}

func (s *InfrastructureAsCodeService) approveOrRejectPlan(ctx context.Context, who contracts.Principal, planID, ifMatch string, dec contracts.PlanDecision) (contracts.TerraformPlan, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.TerraformPlan{}, err
	}
	cur, err := s.GetPlan(ctx, who, planID)
	if err != nil {
		return contracts.TerraformPlan{}, err
	}
	if err := ruled(ctx, "plan_decision", func() error { return rules.CheckPlanDecision(cur, who.ID, dec.Approve) }); err != nil {
		return contracts.TerraformPlan{}, err
	}
	nextStatus := "REJECTED"
	if dec.Approve {
		nextStatus = "APPROVED"
	}
	cur.Status, cur.UpdatedAt = nextStatus, s.deps.Now().UTC()
	cur.Approval = map[string]any{"decision": nextStatus, "by": who.ID, "reason": dec.Reason}
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: cur.PlanID, EventType: "iac.plan." + strings.ToLower(nextStatus), Payload: map[string]any{"planId": cur.PlanID}}
	repo, _ := s.progRepo()
	return repo.UpdatePlan(ctx, cur, want, evt)
}

func (s *InfrastructureAsCodeService) ApplyPlan(ctx context.Context, who contracts.Principal, planID, ifMatch string, destroy bool) (contracts.TerraformProgramRun, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"apply_plan", func(ctx context.Context) (contracts.TerraformProgramRun, error) {
		return s.applyPlan(ctx, who, planID, ifMatch, destroy)
	})
}

func (s *InfrastructureAsCodeService) applyPlan(ctx context.Context, who contracts.Principal, planID, ifMatch string, destroy bool) (contracts.TerraformProgramRun, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.TerraformProgramRun{}, err
	}
	plan, err := s.GetPlan(ctx, who, planID)
	if err != nil {
		return contracts.TerraformProgramRun{}, err
	}
	if plan.Version != want {
		return contracts.TerraformProgramRun{}, sharederrors.NewPreconditionFailedError("If-Match version mismatch")
	}
	if err := ruled(ctx, "plan_applicable", func() error { return rules.CheckPlanApplicable(plan) }); err != nil {
		return contracts.TerraformProgramRun{}, err
	}
	if pErr := s.enforceApplyPolicyGate(ctx, who.TenantID, &plan); pErr != nil {
		return contracts.TerraformProgramRun{}, pErr
	}
	return contracts.TerraformProgramRun{}, sharederrors.NewDownstreamUnavailableError("terraform apply runner is not available")
}

func (s *InfrastructureAsCodeService) enforceApplyPolicyGate(ctx context.Context, tenantID string, plan *contracts.TerraformPlan) error {
	if s.deps.PlanPolicyCheck == nil {
		return nil
	}
	status, findings, err := s.deps.PlanPolicyCheck.CheckPlanPolicies(ctx, tenantID, plan.PlanID)
	if err != nil {
		return err
	}
	plan.PolicyCheck = map[string]any{"status": status, "findings": findings}
	if status == "BLOCKED" || status == "FAILED" {
		return sharederrors.NewRuleViolationError("POLICY_BLOCKED", "terraform plan blocked by policy-as-code enforcement")
	}
	return nil
}

func (s *InfrastructureAsCodeService) GetProgramRun(ctx context.Context, who contracts.Principal, runID string) (contracts.TerraformProgramRun, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_program_run", func(ctx context.Context) (contracts.TerraformProgramRun, error) {
		return s.getProgramRun(ctx, who, runID)
	})
}

func (s *InfrastructureAsCodeService) getProgramRun(ctx context.Context, who contracts.Principal, runID string) (contracts.TerraformProgramRun, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.TerraformProgramRun{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.TerraformProgramRun{}, err
	}
	return repo.GetProgramRun(ctx, who.TenantID, runID)
}

func (s *InfrastructureAsCodeService) CancelProgramRun(ctx context.Context, who contracts.Principal, runID string) (contracts.TerraformProgramRun, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"cancel_program_run", func(ctx context.Context) (contracts.TerraformProgramRun, error) {
		return s.cancelProgramRun(ctx, who, runID)
	})
}

func (s *InfrastructureAsCodeService) cancelProgramRun(ctx context.Context, who contracts.Principal, runID string) (contracts.TerraformProgramRun, error) {
	run, err := s.GetProgramRun(ctx, who, runID)
	if err != nil {
		return contracts.TerraformProgramRun{}, err
	}
	now := s.deps.Now().UTC()
	run.Status, run.CancelRequestedAt, run.FinishedAt = "CANCELLED", &now, &now
	repo, _ := s.progRepo()
	return repo.UpdateProgramRun(ctx, run, ports.ProgramOutboxEvent{})
}

func (s *InfrastructureAsCodeService) RetryProgramRun(ctx context.Context, who contracts.Principal, runID string) (contracts.TerraformProgramRun, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"retry_program_run", func(ctx context.Context) (contracts.TerraformProgramRun, error) {
		return s.retryProgramRun(ctx, who, runID)
	})
}

func (s *InfrastructureAsCodeService) retryProgramRun(ctx context.Context, who contracts.Principal, runID string) (contracts.TerraformProgramRun, error) {
	prev, err := s.GetProgramRun(ctx, who, runID)
	if err != nil {
		return contracts.TerraformProgramRun{}, err
	}
	next := contracts.TerraformProgramRun{
		TenantID: who.TenantID, RunID: s.deps.NewID("run_"), WorkspaceID: prev.WorkspaceID, ProjectID: prev.ProjectID,
		Type: prev.Type, Status: "QUEUED", PlanID: prev.PlanID, ConfigurationVersionID: prev.ConfigurationVersionID,
		Trigger: "API", InitiatedBy: who.ID, Attempt: prev.Attempt + 1, RetryOfRunID: prev.RunID, QueuedAt: s.deps.Now().UTC(), Version: 1,
	}
	repo, _ := s.progRepo()
	return repo.CreateProgramRun(ctx, next, ports.ProgramOutboxEvent{})
}

func (s *InfrastructureAsCodeService) ListDriftReports(ctx context.Context, who contracts.Principal, wsID, lastID string, limit int) ([]contracts.DriftReportRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_drift_reports", func(ctx context.Context) ([]contracts.DriftReportRecord, error) {
		return s.listDriftReports(ctx, who, wsID, lastID, limit)
	})
}

func (s *InfrastructureAsCodeService) listDriftReports(ctx context.Context, who contracts.Principal, wsID, lastID string, limit int) ([]contracts.DriftReportRecord, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListDriftReports(ctx, who.TenantID, wsID, lastID, limit)
}

func (s *InfrastructureAsCodeService) GetDriftReport(ctx context.Context, who contracts.Principal, reportID string) (contracts.DriftReportRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_drift_report", func(ctx context.Context) (contracts.DriftReportRecord, error) {
		return s.getDriftReport(ctx, who, reportID)
	})
}

func (s *InfrastructureAsCodeService) getDriftReport(ctx context.Context, who contracts.Principal, reportID string) (contracts.DriftReportRecord, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.DriftReportRecord{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.DriftReportRecord{}, err
	}
	return repo.GetDriftReport(ctx, who.TenantID, reportID)
}

func (s *InfrastructureAsCodeService) CreateInfraTarget(ctx context.Context, who contracts.Principal, appID string, req contracts.CreateInfraTargetRequest) (contracts.InfrastructureTarget, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"create_infra_target", func(ctx context.Context) (contracts.InfrastructureTarget, error) {
		return s.createInfraTarget(ctx, who, appID, req)
	})
}

func (s *InfrastructureAsCodeService) createInfraTarget(ctx context.Context, who contracts.Principal, appID string, req contracts.CreateInfraTargetRequest) (contracts.InfrastructureTarget, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.InfrastructureTarget{}, err
	}
	if err := ruled(ctx, "create_infra_target", func() error { return rules.ValidateCreateInfraTarget(appID, req) }); err != nil {
		return contracts.InfrastructureTarget{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.InfrastructureTarget{}, err
	}
	env, conn, err := usableEnvironment(ctx, repo, who.TenantID, req.EnvironmentID)
	if err != nil {
		return contracts.InfrastructureTarget{}, err
	}
	now := s.deps.Now().UTC()
	tgt := contracts.InfrastructureTarget{
		TenantID: who.TenantID, TargetID: s.deps.NewID("tgt_"), AppID: appID, EnvironmentID: env.EnvironmentID,
		ProjectID: env.ProjectID, Provider: conn.Provider, TargetType: req.TargetType, ResourceID: req.ResourceID,
		ClusterID: req.ClusterID, Namespace: req.Namespace, IsDefault: req.IsDefault, CreatedBy: who.ID, Version: 1, CreatedAt: now,
	}
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: tgt.TargetID, EventType: "iac.infra_target.created", Payload: map[string]any{"targetId": tgt.TargetID}}
	return repo.CreateInfraTarget(ctx, tgt, evt)
}

func usableEnvironment(ctx context.Context, repo ports.ProgramRepositoryPort, tenantID, envID string) (contracts.InfrastructureEnvironment, contracts.CloudConnection, error) {
	env, err := repo.GetEnvironment(ctx, tenantID, envID)
	if err != nil {
		return env, contracts.CloudConnection{}, err
	}
	conn, err := repo.GetConnection(ctx, tenantID, env.ConnectionID)
	if err != nil {
		return env, conn, err
	}
	return env, conn, rules.RequireUsable(conn)
}

func (s *InfrastructureAsCodeService) ListInfraTargets(ctx context.Context, who contracts.Principal, appID, lastID string, limit int) ([]contracts.InfrastructureTarget, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_infra_targets", func(ctx context.Context) ([]contracts.InfrastructureTarget, error) {
		return s.listInfraTargets(ctx, who, appID, lastID, limit)
	})
}

func (s *InfrastructureAsCodeService) listInfraTargets(ctx context.Context, who contracts.Principal, appID, lastID string, limit int) ([]contracts.InfrastructureTarget, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListInfraTargets(ctx, who.TenantID, appID, lastID, limit)
}

func (s *InfrastructureAsCodeService) GetInfraTarget(ctx context.Context, who contracts.Principal, appID, targetID string) (contracts.InfrastructureTarget, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_infra_target", func(ctx context.Context) (contracts.InfrastructureTarget, error) {
		return s.getInfraTarget(ctx, who, appID, targetID)
	})
}

func (s *InfrastructureAsCodeService) getInfraTarget(ctx context.Context, who contracts.Principal, appID, targetID string) (contracts.InfrastructureTarget, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.InfrastructureTarget{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.InfrastructureTarget{}, err
	}
	return repo.GetInfraTarget(ctx, who.TenantID, appID, targetID)
}

func (s *InfrastructureAsCodeService) DeleteInfraTarget(ctx context.Context, who contracts.Principal, appID, targetID, ifMatch string) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"delete_infra_target", func(ctx context.Context) error {
		return s.deleteInfraTarget(ctx, who, appID, targetID, ifMatch)
	})
}

func (s *InfrastructureAsCodeService) deleteInfraTarget(ctx context.Context, who contracts.Principal, appID, targetID, ifMatch string) error {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return err
	}
	repo, err := s.progRepo()
	if err != nil {
		return err
	}
	return repo.DeleteInfraTarget(ctx, ports.DeleteInfraTargetInput{TenantID: who.TenantID, AppID: appID, TargetID: targetID, ExpectedVer: want})
}

func applyWSPatch(cur *contracts.TerraformWorkspace, req contracts.UpdateWorkspaceRequest, nextCV string, now time.Time) {
	if req.TemplateVersion != nil {
		cur.TemplateVersion = *req.TemplateVersion
		cur.ConfigurationVersionID = nextCV
	}
	if req.RepositoryID != nil {
		cur.RepositoryID = *req.RepositoryID
		cur.ConfigurationVersionID = nextCV
	}
	if req.Ref != nil {
		cur.Ref = *req.Ref
		cur.ConfigurationVersionID = nextCV
	}
	if req.WorkingDir != nil {
		cur.WorkingDir = *req.WorkingDir
	}
	if req.DriftDetection != nil {
		cur.DriftDetection = *req.DriftDetection
	}
	if req.Labels != nil {
		cur.Labels = req.Labels
	}
	cur.UpdatedAt = now
}

func (s *InfrastructureAsCodeService) GetWorkspaceStateMetadata(ctx context.Context, who contracts.Principal, wsID string) (contracts.WorkspaceStateMetadata, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_workspace_state_metadata", func(ctx context.Context) (contracts.WorkspaceStateMetadata, error) {
		return s.getWorkspaceStateMetadata(ctx, who, wsID)
	})
}

func (s *InfrastructureAsCodeService) getWorkspaceStateMetadata(ctx context.Context, who contracts.Principal, wsID string) (contracts.WorkspaceStateMetadata, error) {
	ws, err := s.GetWorkspace(ctx, who, wsID)
	if err != nil {
		return contracts.WorkspaceStateMetadata{}, err
	}
	return contracts.WorkspaceStateMetadata{
		TenantID: ws.TenantID, WorkspaceID: ws.WorkspaceID, StateVersion: ws.StateVersion,
		Serial: ws.StateVersion, TerraformVersion: ws.TerraformVersion,
		StoredAt: ws.UpdatedAt, LastRunID: ws.ActiveRunID,
	}, nil
}

func (s *InfrastructureAsCodeService) ListRunLogs(ctx context.Context, who contracts.Principal, runID string) ([]contracts.TerraformRunLogLine, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_run_logs", func(ctx context.Context) ([]contracts.TerraformRunLogLine, error) {
		return s.listRunLogs(ctx, who, runID)
	})
}

func (s *InfrastructureAsCodeService) listRunLogs(ctx context.Context, who contracts.Principal, runID string) ([]contracts.TerraformRunLogLine, error) {
	if _, err := s.GetProgramRun(ctx, who, runID); err != nil {
		return nil, err
	}
	return nil, sharederrors.NewDownstreamUnavailableError(contracts.MsgRunOutputNotStored)
}

func (s *InfrastructureAsCodeService) ListRunEvents(ctx context.Context, who contracts.Principal, runID string) ([]contracts.TerraformRunEvent, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_run_events", func(ctx context.Context) ([]contracts.TerraformRunEvent, error) {
		return s.listRunEvents(ctx, who, runID)
	})
}

func (s *InfrastructureAsCodeService) listRunEvents(ctx context.Context, who contracts.Principal, runID string) ([]contracts.TerraformRunEvent, error) {
	if _, err := s.GetProgramRun(ctx, who, runID); err != nil {
		return nil, err
	}
	return nil, sharederrors.NewDownstreamUnavailableError(contracts.MsgRunOutputNotStored)
}

func (s *InfrastructureAsCodeService) ReconcileDriftReport(ctx context.Context, who contracts.Principal, reportID string, req contracts.ReconcileDriftBody) (contracts.TerraformPlan, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"reconcile_drift_report", func(ctx context.Context) (contracts.TerraformPlan, error) {
		return s.reconcileDriftReport(ctx, who, reportID, req)
	})
}

func (s *InfrastructureAsCodeService) reconcileDriftReport(ctx context.Context, who contracts.Principal, reportID string, req contracts.ReconcileDriftBody) (contracts.TerraformPlan, error) {
	rep, err := s.GetDriftReport(ctx, who, reportID)
	if err != nil {
		return contracts.TerraformPlan{}, err
	}
	kind := "APPLY"
	if req.Strategy == "REFRESH_STATE" {
		kind = "REFRESH"
	}
	_, plan, err := s.CreatePlanOrAction(ctx, who, rep.WorkspaceID, kind)
	return plan, err
}

func (s *InfrastructureAsCodeService) GetTerraformPlanForBridge(ctx context.Context, tenantID, planID string) (contracts.TerraformPlan, []contracts.TerraformPlanChange, error) {
	var first contracts.TerraformPlan
	var second []contracts.TerraformPlanChange
	err := instrument.Span(ctx, contracts.SpanServicePrefix+"get_terraform_plan_for_bridge", func(ctx context.Context) (err error) {
		first, second, err = s.getTerraformPlanForBridge(ctx, tenantID, planID)
		return err
	})
	return first, second, err
}

func (s *InfrastructureAsCodeService) getTerraformPlanForBridge(ctx context.Context, tenantID, planID string) (contracts.TerraformPlan, []contracts.TerraformPlanChange, error) {
	who := contracts.Principal{ID: "system-bridge", TenantID: tenantID}
	plan, err := s.GetPlan(ctx, who, planID)
	if err != nil {
		return contracts.TerraformPlan{}, nil, err
	}
	ch, err := s.GetPlanChanges(ctx, who, planID)
	return plan, ch, err
}
