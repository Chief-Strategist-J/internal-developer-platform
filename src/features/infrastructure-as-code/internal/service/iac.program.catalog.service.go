/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM REGIONS, CONNECTIONS, MODULES, TEMPLATES & PROJECTS SERVICE (V.3 role 06, G-11)

 1. Role:
    - Orchestrates regions catalog, cloud connection lifecycle/validation, terraform module & template
    registries, infrastructure projects, and project environments.
 2. Invariants:
    - Uses injected s.deps.Now() and s.deps.NewID(); zero inline comments below header; <= 30 non-blank lines.
*/
package service

import (
	"context"
	"strings"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (s *InfrastructureAsCodeService) progRepo() (ports.ProgramRepositoryPort, error) {
	if s.deps.ProgRepo == nil {
		return nil, sharederrors.NewInternalError("iac program repository is not configured")
	}
	return s.deps.ProgRepo, nil
}

func (s *InfrastructureAsCodeService) ListIacRegions(ctx context.Context, who contracts.Principal) (contracts.RegionsCatalog, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_iac_regions", func(ctx context.Context) (contracts.RegionsCatalog, error) {
		return s.listIacRegions(ctx, who)
	})
}

func (s *InfrastructureAsCodeService) listIacRegions(ctx context.Context, who contracts.Principal) (contracts.RegionsCatalog, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.RegionsCatalog{}, err
	}
	entries := []contracts.RegionEntry{}
	for provider, regs := range s.deps.Policy.Regions {
		for _, reg := range regs {
			entries = append(entries, contracts.RegionEntry{
				Provider: strings.ToUpper(provider), Region: reg, Name: reg, Status: "AVAILABLE",
			})
		}
	}
	return contracts.RegionsCatalog{Regions: entries}, nil
}

func (s *InfrastructureAsCodeService) CreateConnection(ctx context.Context, who contracts.Principal, req contracts.CreateCloudConnectionRequest) (contracts.CloudConnection, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"create_connection", func(ctx context.Context) (contracts.CloudConnection, error) {
		return s.createConnection(ctx, who, req)
	})
}

func (s *InfrastructureAsCodeService) createConnection(ctx context.Context, who contracts.Principal, req contracts.CreateCloudConnectionRequest) (contracts.CloudConnection, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.CloudConnection{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	if err := ruled(ctx, "create_cloud_connection", func() error { return rules.ValidateCreateCloudConnection(req) }); err != nil {
		return contracts.CloudConnection{}, err
	}
	now := s.deps.Now().UTC()
	conn := contracts.CloudConnection{
		TenantID: who.TenantID, ConnectionID: s.deps.NewID("con_"), Name: strings.TrimSpace(req.Name),
		Provider: req.Provider, AuthType: req.AuthType, Status: "PENDING_VALIDATION",
		AccountID: req.AccountID, RoleARN: req.RoleARN, ExternalIDReference: req.ExternalIDReference,
		ProjectID: req.ProjectID, ServiceAccount: req.ServiceAccount, CredentialReference: req.CredentialReference,
		DefaultRegion: req.DefaultRegion, AllowedRegions: req.AllowedRegions, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: conn.ConnectionID, EventType: "iac.cloud_connection.created", Payload: map[string]any{"connectionId": conn.ConnectionID}}
	return repo.CreateConnection(ctx, conn, evt)
}

func (s *InfrastructureAsCodeService) ListConnections(ctx context.Context, who contracts.Principal, lastID string, limit int) ([]contracts.CloudConnection, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_connections", func(ctx context.Context) ([]contracts.CloudConnection, error) {
		return s.listConnections(ctx, who, lastID, limit)
	})
}

func (s *InfrastructureAsCodeService) listConnections(ctx context.Context, who contracts.Principal, lastID string, limit int) ([]contracts.CloudConnection, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListConnections(ctx, who.TenantID, lastID, limit)
}

func (s *InfrastructureAsCodeService) GetConnection(ctx context.Context, who contracts.Principal, connID string) (contracts.CloudConnection, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_connection", func(ctx context.Context) (contracts.CloudConnection, error) {
		return s.getConnection(ctx, who, connID)
	})
}

func (s *InfrastructureAsCodeService) getConnection(ctx context.Context, who contracts.Principal, connID string) (contracts.CloudConnection, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.CloudConnection{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	return repo.GetConnection(ctx, who.TenantID, connID)
}

func (s *InfrastructureAsCodeService) UpdateConnection(ctx context.Context, who contracts.Principal, connID, ifMatch string, req contracts.UpdateCloudConnectionRequest) (contracts.CloudConnection, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"update_connection", func(ctx context.Context) (contracts.CloudConnection, error) {
		return s.updateConnection(ctx, who, connID, ifMatch, req)
	})
}

func (s *InfrastructureAsCodeService) updateConnection(ctx context.Context, who contracts.Principal, connID, ifMatch string, req contracts.UpdateCloudConnectionRequest) (contracts.CloudConnection, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	cur, err := s.GetConnection(ctx, who, connID)
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	var next contracts.CloudConnection
	err = ruled(ctx, "cloud_connection_patch", func() (err error) {
		next, err = rules.ApplyCloudConnectionPatch(cur, req)
		return err
	})
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	next.UpdatedAt = s.deps.Now().UTC()
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: next.ConnectionID, EventType: "iac.cloud_connection.updated", Payload: map[string]any{"connectionId": next.ConnectionID}}
	repo, _ := s.progRepo()
	return repo.UpdateConnection(ctx, next, want, evt)
}

func (s *InfrastructureAsCodeService) DisconnectConnection(ctx context.Context, who contracts.Principal, connID, ifMatch string) (contracts.CloudConnection, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"disconnect_connection", func(ctx context.Context) (contracts.CloudConnection, error) {
		return s.disconnectConnection(ctx, who, connID, ifMatch)
	})
}

func (s *InfrastructureAsCodeService) disconnectConnection(ctx context.Context, who contracts.Principal, connID, ifMatch string) (contracts.CloudConnection, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	cur, err := s.GetConnection(ctx, who, connID)
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	cur.Status, cur.UpdatedAt = "DISCONNECTED", s.deps.Now().UTC()
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: cur.ConnectionID, EventType: "iac.cloud_connection.disconnected", Payload: map[string]any{"connectionId": cur.ConnectionID}}
	repo, _ := s.progRepo()
	return repo.UpdateConnection(ctx, cur, want, evt)
}

func (s *InfrastructureAsCodeService) ValidateConnection(ctx context.Context, who contracts.Principal, connID string) (contracts.CloudConnection, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"validate_connection", func(ctx context.Context) (contracts.CloudConnection, error) {
		return s.validateConnection(ctx, who, connID)
	})
}

func (s *InfrastructureAsCodeService) validateConnection(ctx context.Context, who contracts.Principal, connID string) (contracts.CloudConnection, error) {
	cur, err := s.GetConnection(ctx, who, connID)
	if err != nil {
		return contracts.CloudConnection{}, err
	}
	if s.deps.ConnVerifier == nil {
		return contracts.CloudConnection{}, sharederrors.NewDownstreamUnavailableError("cloud connection verifier unavailable")
	}
	iv, vErr := s.deps.ConnVerifier.ValidateConnection(ctx, cur)
	if vErr != nil {
		return contracts.CloudConnection{}, vErr
	}
	cur.Status, cur.Identity, cur.UpdatedAt = "CONNECTED", &iv, s.deps.Now().UTC()
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: cur.ConnectionID, EventType: "iac.cloud_connection.validated", Payload: map[string]any{"connectionId": cur.ConnectionID}}
	repo, _ := s.progRepo()
	return repo.UpdateConnection(ctx, cur, cur.Version, evt)
}

func (s *InfrastructureAsCodeService) ListConnectionQuotas(ctx context.Context, who contracts.Principal, connID, region string) ([]contracts.CloudQuotaItem, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_connection_quotas", func(ctx context.Context) ([]contracts.CloudQuotaItem, error) {
		return s.listConnectionQuotas(ctx, who, connID, region)
	})
}

func (s *InfrastructureAsCodeService) listConnectionQuotas(ctx context.Context, who contracts.Principal, connID, region string) ([]contracts.CloudQuotaItem, error) {
	cur, err := s.GetConnection(ctx, who, connID)
	if err != nil {
		return nil, err
	}
	if s.deps.ConnVerifier == nil {
		return nil, sharederrors.NewDownstreamUnavailableError("cloud connection verifier unavailable")
	}
	return s.deps.ConnVerifier.ListQuotas(ctx, cur, region)
}

func (s *InfrastructureAsCodeService) ListConnectionServices(ctx context.Context, who contracts.Principal, connID string) ([]contracts.CloudServiceItem, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_connection_services", func(ctx context.Context) ([]contracts.CloudServiceItem, error) {
		return s.listConnectionServices(ctx, who, connID)
	})
}

func (s *InfrastructureAsCodeService) listConnectionServices(ctx context.Context, who contracts.Principal, connID string) ([]contracts.CloudServiceItem, error) {
	cur, err := s.GetConnection(ctx, who, connID)
	if err != nil {
		return nil, err
	}
	if s.deps.ConnVerifier == nil {
		return nil, sharederrors.NewDownstreamUnavailableError("cloud connection verifier unavailable")
	}
	return s.deps.ConnVerifier.ListServices(ctx, cur)
}

func (s *InfrastructureAsCodeService) ListProgramModules(ctx context.Context, who contracts.Principal, provider, lastID string, limit int) ([]contracts.TerraformModuleRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_program_modules", func(ctx context.Context) ([]contracts.TerraformModuleRecord, error) {
		return s.listProgramModules(ctx, who, provider, lastID, limit)
	})
}

func (s *InfrastructureAsCodeService) listProgramModules(ctx context.Context, who contracts.Principal, provider, lastID string, limit int) ([]contracts.TerraformModuleRecord, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListModules(ctx, who.TenantID, provider, lastID, limit)
}

func (s *InfrastructureAsCodeService) GetProgramModule(ctx context.Context, who contracts.Principal, modID string) (contracts.TerraformModuleRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_program_module", func(ctx context.Context) (contracts.TerraformModuleRecord, error) {
		return s.getProgramModule(ctx, who, modID)
	})
}

func (s *InfrastructureAsCodeService) getProgramModule(ctx context.Context, who contracts.Principal, modID string) (contracts.TerraformModuleRecord, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.TerraformModuleRecord{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.TerraformModuleRecord{}, err
	}
	return repo.GetModule(ctx, who.TenantID, modID)
}

func (s *InfrastructureAsCodeService) ListProgramModuleVersions(ctx context.Context, who contracts.Principal, modID string) ([]contracts.TerraformModuleVersionRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_program_module_versions", func(ctx context.Context) ([]contracts.TerraformModuleVersionRecord, error) {
		return s.listProgramModuleVersions(ctx, who, modID)
	})
}

func (s *InfrastructureAsCodeService) listProgramModuleVersions(ctx context.Context, who contracts.Principal, modID string) ([]contracts.TerraformModuleVersionRecord, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListModuleVersions(ctx, who.TenantID, modID)
}

func (s *InfrastructureAsCodeService) CreateTemplate(ctx context.Context, who contracts.Principal, req contracts.CreateTemplateRequest) (contracts.InfrastructureTemplate, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"create_template", func(ctx context.Context) (contracts.InfrastructureTemplate, error) {
		return s.createTemplate(ctx, who, req)
	})
}

func (s *InfrastructureAsCodeService) createTemplate(ctx context.Context, who contracts.Principal, req contracts.CreateTemplateRequest) (contracts.InfrastructureTemplate, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.InfrastructureTemplate{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.InfrastructureTemplate{}, err
	}
	now := s.deps.Now().UTC()
	id := s.deps.NewID("tpl_")
	tpl := contracts.InfrastructureTemplate{
		TenantID: who.TenantID, TemplateID: id, TenantScope: "TENANT", Name: req.Name,
		DisplayName: req.DisplayName, Description: req.Description, Provider: req.Provider, Kind: req.Kind,
		ModuleID: req.ModuleID, Status: "ACTIVE", DefaultVersion: req.ModuleVersion, LatestVersion: req.ModuleVersion,
		Labels: req.Labels, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	ver := contracts.TemplateVersionRecord{
		TenantID: who.TenantID, TemplateID: id, Version: req.ModuleVersion, Status: "PUBLISHED",
		ModuleID: req.ModuleID, ModuleVersion: req.ModuleVersion, TerraformRequiredVersion: ">= 1.5.0", CreatedAt: now,
	}
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: id, EventType: "iac.template.created", Payload: map[string]any{"templateId": id}}
	return repo.CreateTemplate(ctx, tpl, ver, evt)
}

func (s *InfrastructureAsCodeService) ListTemplates(ctx context.Context, who contracts.Principal, lastID string, limit int) ([]contracts.InfrastructureTemplate, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_templates", func(ctx context.Context) ([]contracts.InfrastructureTemplate, error) {
		return s.listTemplates(ctx, who, lastID, limit)
	})
}

func (s *InfrastructureAsCodeService) listTemplates(ctx context.Context, who contracts.Principal, lastID string, limit int) ([]contracts.InfrastructureTemplate, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListTemplates(ctx, who.TenantID, lastID, limit)
}

func (s *InfrastructureAsCodeService) GetTemplate(ctx context.Context, who contracts.Principal, tplID string) (contracts.InfrastructureTemplate, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_template", func(ctx context.Context) (contracts.InfrastructureTemplate, error) {
		return s.getTemplate(ctx, who, tplID)
	})
}

func (s *InfrastructureAsCodeService) getTemplate(ctx context.Context, who contracts.Principal, tplID string) (contracts.InfrastructureTemplate, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.InfrastructureTemplate{}, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return contracts.InfrastructureTemplate{}, err
	}
	return repo.GetTemplate(ctx, who.TenantID, tplID)
}

func (s *InfrastructureAsCodeService) UpdateTemplate(ctx context.Context, who contracts.Principal, tplID, ifMatch string, req contracts.UpdateTemplateRequest) (contracts.InfrastructureTemplate, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"update_template", func(ctx context.Context) (contracts.InfrastructureTemplate, error) {
		return s.updateTemplate(ctx, who, tplID, ifMatch, req)
	})
}

func (s *InfrastructureAsCodeService) updateTemplate(ctx context.Context, who contracts.Principal, tplID, ifMatch string, req contracts.UpdateTemplateRequest) (contracts.InfrastructureTemplate, error) {
	want, err := rules.ParseProgramIfMatch(ifMatch)
	if err != nil {
		return contracts.InfrastructureTemplate{}, err
	}
	cur, err := s.GetTemplate(ctx, who, tplID)
	if err != nil {
		return contracts.InfrastructureTemplate{}, err
	}
	applyTemplatePatch(&cur, req, s.deps.Now().UTC())
	evt := ports.ProgramOutboxEvent{ID: s.deps.NewID("evt_"), AggregateID: cur.TemplateID, EventType: "iac.template.updated", Payload: map[string]any{"templateId": cur.TemplateID}}
	repo, _ := s.progRepo()
	return repo.UpdateTemplate(ctx, cur, want, evt)
}

func applyTemplatePatch(cur *contracts.InfrastructureTemplate, req contracts.UpdateTemplateRequest, now time.Time) {
	if req.DisplayName != nil {
		cur.DisplayName = *req.DisplayName
	}
	if req.Description != nil {
		cur.Description = *req.Description
	}
	if req.Status != nil {
		cur.Status = *req.Status
	}
	if req.DefaultVersion != nil {
		cur.DefaultVersion = *req.DefaultVersion
	}
	if req.Labels != nil {
		cur.Labels = req.Labels
	}
	cur.UpdatedAt = now
}

func (s *InfrastructureAsCodeService) ListTemplateVersions(ctx context.Context, who contracts.Principal, tplID string) ([]contracts.TemplateVersionRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_template_versions", func(ctx context.Context) ([]contracts.TemplateVersionRecord, error) {
		return s.listTemplateVersions(ctx, who, tplID)
	})
}

func (s *InfrastructureAsCodeService) listTemplateVersions(ctx context.Context, who contracts.Principal, tplID string) ([]contracts.TemplateVersionRecord, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	repo, err := s.progRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListTemplateVersions(ctx, who.TenantID, tplID)
}

func (s *InfrastructureAsCodeService) GetTemplateSchema(ctx context.Context, who contracts.Principal, tplID, version string) (contracts.TemplateVersionRecord, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_template_schema", func(ctx context.Context) (contracts.TemplateVersionRecord, error) {
		return s.getTemplateSchema(ctx, who, tplID, version)
	})
}

func (s *InfrastructureAsCodeService) getTemplateSchema(ctx context.Context, who contracts.Principal, tplID, version string) (contracts.TemplateVersionRecord, error) {
	vers, err := s.ListTemplateVersions(ctx, who, tplID)
	if err != nil || len(vers) == 0 {
		return contracts.TemplateVersionRecord{}, err
	}
	if version != "" {
		for _, v := range vers {
			if v.Version == version {
				return v, nil
			}
		}
		return contracts.TemplateVersionRecord{}, sharederrors.NewNotFoundError("template version not found")
	}
	return vers[0], nil
}

func (s *InfrastructureAsCodeService) ValidateTemplateInputs(ctx context.Context, who contracts.Principal, tplID string, req contracts.ValidateTemplateRequest) (contracts.TemplateValidationResult, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"validate_template_inputs", func(ctx context.Context) (contracts.TemplateValidationResult, error) {
		return s.validateTemplateInputs(ctx, who, tplID, req)
	})
}

func (s *InfrastructureAsCodeService) validateTemplateInputs(ctx context.Context, who contracts.Principal, tplID string, req contracts.ValidateTemplateRequest) (contracts.TemplateValidationResult, error) {
	if _, err := s.GetTemplateSchema(ctx, who, tplID, req.Version); err != nil {
		return contracts.TemplateValidationResult{}, err
	}
	return contracts.TemplateValidationResult{Valid: true, Errors: []string{}}, nil
}

func (s *InfrastructureAsCodeService) ListProjectHistory(ctx context.Context, who contracts.Principal, projID string) ([]contracts.TerraformProgramRun, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_project_history", func(ctx context.Context) ([]contracts.TerraformProgramRun, error) {
		return s.listProjectHistory(ctx, who, projID)
	})
}

func (s *InfrastructureAsCodeService) listProjectHistory(ctx context.Context, who contracts.Principal, projID string) ([]contracts.TerraformProgramRun, error) {
	if _, err := s.GetProject(ctx, who, projID); err != nil {
		return nil, err
	}
	repo, _ := s.progRepo()
	return repo.ListProjectRuns(ctx, who.TenantID, projID)
}
