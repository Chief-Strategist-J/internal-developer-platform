/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM CATALOG, CONNECTIONS & PROJECTS HANDLERS (V.3 role 02)

 1. Role:
    - Exposes HTTP handlers for /api/v1/iac/regions, /cloud-connections*,
    /infrastructure-templates*, /terraform-modules*, and /infrastructure-projects*.
 2. Invariants:
    - Uses h.handle, strict JSON decoding, cursor pagination (400 on limit > max), and ETag headers.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package restv1

import (
	sharederrors "internal-developer-platform/src/shared/errors"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

func (h *InfrastructureAsCodeHandler) ListIacRegions() http.HandlerFunc {
	return h.handle("regions.list", func(c call) error {
		out, err := h.svc.ListIacRegions(c.ctx, c.who)
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, out)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) CloudConnectionTrustSetup() http.HandlerFunc {
	return h.handle("cloud_connections.trust_setup", func(c call) error {
		out, err := h.svc.ConnectorTrustSetup(c.ctx, c.who)
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, out)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) CreateCloudConnection() http.HandlerFunc {
	return h.handle("cloud_connections.create", func(c call) error {
		req, err := decode[contracts.CreateCloudConnectionRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.CreateConnection(c.ctx, c.who, req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusCreated, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListCloudConnections() http.HandlerFunc {
	return h.handle("cloud_connections.list", func(c call) error {
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("tenant="+c.who.TenantID))
		if err != nil {
			return err
		}
		items, err := h.svc.ListConnections(c.ctx, c.who, pageReq.LastID, pageReq.Limit)
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(x contracts.CloudConnection) string { return x.ConnectionID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.CloudConnection]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) GetCloudConnection() http.HandlerFunc {
	return h.handle("cloud_connections.get", func(c call) error {
		out, err := h.svc.GetConnection(c.ctx, c.who, c.r.PathValue("connectionId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) UpdateCloudConnection() http.HandlerFunc {
	return h.handle("cloud_connections.update", func(c call) error {
		req, err := decode[contracts.UpdateCloudConnectionRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.UpdateConnection(c.ctx, c.who, c.r.PathValue("connectionId"), c.r.Header.Get(constants.HeaderIfMatch), req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) DisconnectCloudConnection() http.HandlerFunc {
	return h.handle("cloud_connections.disconnect", func(c call) error {
		out, err := h.svc.DisconnectConnection(c.ctx, c.who, c.r.PathValue("connectionId"), c.r.Header.Get(constants.HeaderIfMatch))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ValidateCloudConnection() http.HandlerFunc {
	return h.handle("cloud_connections.validate", func(c call) error {
		out, err := h.svc.ValidateConnection(c.ctx, c.who, c.r.PathValue("connectionId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) GetCloudConnectionIdentity() http.HandlerFunc {
	return h.handle("cloud_connections.identity", func(c call) error {
		conn, err := h.svc.GetConnection(c.ctx, c.who, c.r.PathValue("connectionId"))
		if err != nil {
			return err
		}
		iv := contracts.CloudIdentityView{ConnectionID: conn.ConnectionID, Provider: conn.Provider, Verified: conn.Identity != nil}
		if conn.Identity != nil {
			iv = *conn.Identity
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, iv)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) ListCloudConnectionRegions() http.HandlerFunc {
	return h.handle("cloud_connections.regions", func(c call) error {
		conn, err := h.svc.GetConnection(c.ctx, c.who, c.r.PathValue("connectionId"))
		if err != nil {
			return err
		}
		entries := make([]contracts.RegionEntry, 0, len(conn.AllowedRegions))
		for _, reg := range conn.AllowedRegions {
			entries = append(entries, contracts.RegionEntry{Provider: conn.Provider, Region: reg, Name: reg, Status: "AVAILABLE"})
		}
		return paginate(c, entries, func(r contracts.RegionEntry) string { return r.Region }, "conn_reg="+conn.ConnectionID)
	})
}

func (h *InfrastructureAsCodeHandler) ListCloudConnectionQuotas() http.HandlerFunc {
	return h.handle("cloud_connections.quotas", func(c call) error {
		items, err := h.svc.ListConnectionQuotas(c.ctx, c.who, c.r.PathValue("connectionId"), c.r.URL.Query().Get("region"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(q contracts.CloudQuotaItem) string { return q.Service + ":" + q.Metric }, "conn_q")
	})
}

func (h *InfrastructureAsCodeHandler) ListCloudConnectionServices() http.HandlerFunc {
	return h.handle("cloud_connections.services", func(c call) error {
		items, err := h.svc.ListConnectionServices(c.ctx, c.who, c.r.PathValue("connectionId"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(s contracts.CloudServiceItem) string { return s.Name }, "conn_s")
	})
}

func (h *InfrastructureAsCodeHandler) ListProgramModules() http.HandlerFunc {
	return h.handle("tf_modules.list", func(c call) error {
		prov := strings.TrimSpace(c.r.URL.Query().Get("provider"))
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("p="+prov))
		if err != nil {
			return err
		}
		items, err := h.svc.ListProgramModules(c.ctx, c.who, prov, pageReq.LastID, pageReq.Limit)
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(m contracts.TerraformModuleRecord) string { return m.ModuleID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.TerraformModuleRecord]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) GetProgramModule() http.HandlerFunc {
	return h.handle("tf_modules.get", func(c call) error {
		out, err := h.svc.GetProgramModule(c.ctx, c.who, c.r.PathValue("moduleId"))
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, out)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) ListProgramModuleVersions() http.HandlerFunc {
	return h.handle("tf_modules.versions", func(c call) error {
		items, err := h.svc.ListProgramModuleVersions(c.ctx, c.who, c.r.PathValue("moduleId"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(v contracts.TerraformModuleVersionRecord) string { return v.Version }, "mod_v")
	})
}

func (h *InfrastructureAsCodeHandler) ListInfraTemplates() http.HandlerFunc {
	return h.handle("templates.list", func(c call) error {
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("tpl"))
		if err != nil {
			return err
		}
		items, err := h.svc.ListTemplates(c.ctx, c.who, pageReq.LastID, pageReq.Limit)
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(t contracts.InfrastructureTemplate) string { return t.TemplateID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.InfrastructureTemplate]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) CreateInfraTemplate() http.HandlerFunc {
	return h.handle("templates.create", func(c call) error {
		req, err := decode[contracts.CreateTemplateRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.CreateTemplate(c.ctx, c.who, req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusCreated, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) GetInfraTemplate() http.HandlerFunc {
	return h.handle("templates.get", func(c call) error {
		out, err := h.svc.GetTemplate(c.ctx, c.who, c.r.PathValue("templateId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) UpdateInfraTemplate() http.HandlerFunc {
	return h.handle("templates.update", func(c call) error {
		req, err := decode[contracts.UpdateTemplateRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.UpdateTemplate(c.ctx, c.who, c.r.PathValue("templateId"), c.r.Header.Get(constants.HeaderIfMatch), req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListInfraTemplateVersions() http.HandlerFunc {
	return h.handle("templates.versions", func(c call) error {
		items, err := h.svc.ListTemplateVersions(c.ctx, c.who, c.r.PathValue("templateId"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(v contracts.TemplateVersionRecord) string { return v.Version }, "tpl_v")
	})
}

func (h *InfrastructureAsCodeHandler) GetInfraTemplateSchema() http.HandlerFunc {
	return h.handle("templates.schema", func(c call) error {
		out, err := h.svc.GetTemplateSchema(c.ctx, c.who, c.r.PathValue("templateId"), c.r.URL.Query().Get("version"))
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, out)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) ValidateInfraTemplateInputs() http.HandlerFunc {
	return h.handle("templates.validate", func(c call) error {
		req, err := decode[contracts.ValidateTemplateRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.ValidateTemplateInputs(c.ctx, c.who, c.r.PathValue("templateId"), req)
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, out)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) CreateInfraProject() http.HandlerFunc {
	return h.handle("projects.create", func(c call) error {
		req, err := decode[contracts.CreateProjectRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.CreateProject(c.ctx, c.who, req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusCreated, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListInfraProjects() http.HandlerFunc {
	return h.handle("projects.list", func(c call) error {
		st := strings.TrimSpace(c.r.URL.Query().Get("status"))
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("s="+st))
		if err != nil {
			return err
		}
		items, err := h.svc.ListProjects(c.ctx, c.who, st, pageReq.LastID, pageReq.Limit)
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(p contracts.InfrastructureProject) string { return p.ProjectID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.InfrastructureProject]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) GetInfraProject() http.HandlerFunc {
	return h.handle("projects.get", func(c call) error {
		out, err := h.svc.GetProject(c.ctx, c.who, c.r.PathValue("projectId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) UpdateInfraProject() http.HandlerFunc {
	return h.handle("projects.update", func(c call) error {
		req, err := decode[contracts.UpdateProjectRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.UpdateProject(c.ctx, c.who, c.r.PathValue("projectId"), c.r.Header.Get(constants.HeaderIfMatch), req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ArchiveInfraProject() http.HandlerFunc {
	return h.handle("projects.archive", func(c call) error {
		out, err := h.svc.ArchiveProject(c.ctx, c.who, c.r.PathValue("projectId"), c.r.Header.Get(constants.HeaderIfMatch))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListInfraProjectEnvironments() http.HandlerFunc {
	return h.handle("project_envs.list", func(c call) error {
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("p="+c.r.PathValue("projectId")))
		if err != nil {
			return err
		}
		items, err := h.svc.ListEnvironments(c.ctx, c.who, c.r.PathValue("projectId"), pageReq.LastID, pageReq.Limit)
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(e contracts.InfrastructureEnvironment) string { return e.EnvironmentID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.InfrastructureEnvironment]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) CreateInfraProjectEnvironment() http.HandlerFunc {
	return h.handle("project_envs.create", func(c call) error {
		req, err := decode[contracts.CreateInfraEnvironmentRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.CreateEnvironment(c.ctx, c.who, c.r.PathValue("projectId"), req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusCreated, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListInfraProjectResources() http.HandlerFunc {
	return h.handle("project_resources.list", func(c call) error {
		if _, err := h.svc.GetProject(c.ctx, c.who, c.r.PathValue("projectId")); err != nil {
			return err
		}
		return sharederrors.NewDownstreamUnavailableError(contracts.MsgProjectStateNotStored)
	})
}

func (h *InfrastructureAsCodeHandler) ListInfraProjectOutputs() http.HandlerFunc {
	return h.handle("project_outputs.list", func(c call) error {
		if _, err := h.svc.GetProject(c.ctx, c.who, c.r.PathValue("projectId")); err != nil {
			return err
		}
		return sharederrors.NewDownstreamUnavailableError(contracts.MsgProjectStateNotStored)
	})
}

func (h *InfrastructureAsCodeHandler) ListInfraProjectHistory() http.HandlerFunc {
	return h.handle("project_history.list", func(c call) error {
		items, err := h.svc.ListProjectHistory(c.ctx, c.who, c.r.PathValue("projectId"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(r contracts.TerraformProgramRun) string { return r.RunID }, "proj_hist")
	})
}

func (h *InfrastructureAsCodeHandler) ListConnectionApprovals() http.HandlerFunc {
	return h.handle("cloud_connections.approvals", func(c call) error {
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("approvals="+c.who.TenantID))
		if err != nil {
			return err
		}
		items, err := h.svc.ListPendingApprovals(c.ctx, c.who, pageReq.LastID, pageReq.Limit)
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(x contracts.CloudConnection) string { return x.ConnectionID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.CloudConnection]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) ApproveCloudConnection() http.HandlerFunc {
	return h.handle("cloud_connections.approve", func(c call) error {
		req, err := decode[contracts.ApproveConnectionRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.ApproveConnection(c.ctx, c.who, c.r.PathValue("connectionId"), c.r.Header.Get(constants.HeaderIfMatch), req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListConnectorHosts() http.HandlerFunc {
	return h.handle("connector_hosts.list", func(c call) error {
		items, err := h.svc.ListAllowedHosts(c.ctx, c.who)
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, contracts.ProgramListPage[contracts.AllowedHost]{Items: items})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) AddConnectorHost() http.HandlerFunc {
	return h.handle("connector_hosts.add", func(c call) error {
		req, err := decode[contracts.AllowedHostRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.AddAllowedHost(c.ctx, c.who, req)
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusCreated, out)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) DeleteConnectorHost() http.HandlerFunc {
	return h.handle("connector_hosts.delete", func(c call) error {
		host := c.r.PathValue("host")
		if err := h.svc.DeleteAllowedHost(c.ctx, c.who, host); err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, contracts.AllowedHostRequest{Host: host})
		return nil
	})
}
