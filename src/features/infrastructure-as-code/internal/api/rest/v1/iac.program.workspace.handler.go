/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM WORKSPACES, PLANS, RUNS & TARGETS HANDLERS (V.3 role 02)

 1. Role:
    - Exposes HTTP handlers for /terraform/workspaces*, /terraform/plans*,
    /terraform/runs*, /terraform/drift-reports*, and /apps/{appId}/infrastructure-targets*.
 2. Invariants:
    - Uses h.handle, strict JSON decoding, cursor pagination (400 on limit > max), and ETag/If-Match headers.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package restv1

import (
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

func (h *InfrastructureAsCodeHandler) CreateTerraformWorkspace() http.HandlerFunc {
	return h.handle("workspaces.create", func(c call) error {
		req, err := decode[contracts.CreateWorkspaceRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.CreateWorkspace(c.ctx, c.who, req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusCreated, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListTerraformWorkspaces() http.HandlerFunc {
	return h.handle("workspaces.list", func(c call) error {
		q := c.r.URL.Query()
		projID, envID := strings.TrimSpace(q.Get("projectId")), strings.TrimSpace(q.Get("environmentId"))
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("p="+projID, "e="+envID))
		if err != nil {
			return err
		}
		items, err := h.svc.ListWorkspaces(c.ctx, c.who, contracts.WorkspaceListFilter{ProjectID: projID, EnvironmentID: envID, LastID: pageReq.LastID, Limit: pageReq.Limit})
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(w contracts.TerraformWorkspace) string { return w.WorkspaceID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.TerraformWorkspace]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) GetTerraformWorkspace() http.HandlerFunc {
	return h.handle("workspaces.get", func(c call) error {
		out, err := h.svc.GetWorkspace(c.ctx, c.who, c.r.PathValue("workspaceId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) UpdateTerraformWorkspace() http.HandlerFunc {
	return h.handle("workspaces.update", func(c call) error {
		req, err := decode[contracts.UpdateWorkspaceRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.UpdateWorkspace(c.ctx, c.who, c.r.PathValue("workspaceId"), c.r.Header.Get(constants.HeaderIfMatch), req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ArchiveTerraformWorkspace() http.HandlerFunc {
	return h.handle("workspaces.archive", func(c call) error {
		out, err := h.svc.ArchiveWorkspace(c.ctx, c.who, c.r.PathValue("workspaceId"), c.r.Header.Get(constants.HeaderIfMatch))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListWorkspaceVariables() http.HandlerFunc {
	return h.handle("workspaces.vars.list", func(c call) error {
		items, err := h.svc.ListWorkspaceVariables(c.ctx, c.who, c.r.PathValue("workspaceId"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(v contracts.WorkspaceVariable) string { return v.Key }, "ws_vars")
	})
}

func (h *InfrastructureAsCodeHandler) PutWorkspaceVariables() http.HandlerFunc {
	return h.handle("workspaces.vars.put", func(c call) error {
		req, err := decode[contracts.SetWorkspaceVariablesRequest](c)
		if err != nil {
			return err
		}
		items, err := h.svc.PutWorkspaceVariables(c.ctx, c.who, c.r.PathValue("workspaceId"), req)
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, contracts.ProgramListPage[contracts.WorkspaceVariable]{Items: items})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) DeleteWorkspaceVariable() http.HandlerFunc {
	return h.handle("workspaces.vars.delete", func(c call) error {
		if err := h.svc.DeleteWorkspaceVariable(c.ctx, c.who, c.r.PathValue("workspaceId"), c.r.PathValue("key")); err != nil {
			return err
		}
		c.w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) GetWorkspaceStateMetadata() http.HandlerFunc {
	return h.handle("workspaces.state.get", func(c call) error {
		out, err := h.svc.GetWorkspaceStateMetadata(c.ctx, c.who, c.r.PathValue("workspaceId"))
		if err != nil {
			return err
		}
		middleware.WriteSuccessEnvelope(c.w, c.r, http.StatusOK, out)
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) ListWorkspaceStateVersions() http.HandlerFunc {
	return h.handle("workspaces.state.versions", func(c call) error {
		st, err := h.svc.GetWorkspaceStateMetadata(c.ctx, c.who, c.r.PathValue("workspaceId"))
		if err != nil {
			return err
		}
		return paginate(c, []contracts.WorkspaceStateMetadata{st}, func(s contracts.WorkspaceStateMetadata) string { return strconv.Itoa(s.StateVersion) }, "ws_sv")
	})
}

func (h *InfrastructureAsCodeHandler) TriggerWorkspaceAction(kind string) http.HandlerFunc {
	return h.handle("workspaces."+strings.ToLower(kind), func(c call) error {
		run, _, err := h.svc.CreatePlanOrAction(c.ctx, c.who, c.r.PathValue("workspaceId"), kind)
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, run, run.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) CreateTerraformPlan(destroy bool) http.HandlerFunc {
	kind := "PLAN"
	if destroy {
		kind = "DESTROY_PLAN"
	}
	return h.handle("workspaces.plan."+strings.ToLower(kind), func(c call) error {
		if c.r.ContentLength > 0 {
			if _, err := decode[contracts.CreatePlanBody](c); err != nil {
				return err
			}
		}
		_, plan, err := h.svc.CreatePlanOrAction(c.ctx, c.who, c.r.PathValue("workspaceId"), kind)
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, plan, plan.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) GetTerraformPlan() http.HandlerFunc {
	return h.handle("plans.get", func(c call) error {
		out, err := h.svc.GetPlan(c.ctx, c.who, c.r.PathValue("planId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListTerraformPlanChanges() http.HandlerFunc {
	return h.handle("plans.changes", func(c call) error {
		items, err := h.svc.GetPlanChanges(c.ctx, c.who, c.r.PathValue("planId"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(x contracts.TerraformPlanChange) string { return x.ChangeID }, "plan_ch")
	})
}

func (h *InfrastructureAsCodeHandler) ApproveTerraformPlan() http.HandlerFunc {
	return h.handle("plans.approve", func(c call) error {
		var body contracts.ApprovePlanBody
		if c.r.ContentLength > 0 {
			var err error
			if body, err = decode[contracts.ApprovePlanBody](c); err != nil {
				return err
			}
		}
		out, err := h.svc.ApproveOrRejectPlan(c.ctx, c.who, c.r.PathValue("planId"), c.r.Header.Get(constants.HeaderIfMatch), contracts.PlanDecision{Approve: true, Reason: body.Comment})
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) RejectTerraformPlan() http.HandlerFunc {
	return h.handle("plans.reject", func(c call) error {
		body, err := decode[contracts.RejectPlanBody](c)
		if err != nil {
			return err
		}
		out, err := h.svc.ApproveOrRejectPlan(c.ctx, c.who, c.r.PathValue("planId"), c.r.Header.Get(constants.HeaderIfMatch), contracts.PlanDecision{Approve: false, Reason: body.Reason})
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ApplyTerraformPlan(destroy bool) http.HandlerFunc {
	return h.handle("plans.apply", func(c call) error {
		if c.r.ContentLength > 0 {
			if _, err := decode[contracts.ApplyPlanBody](c); err != nil {
				return err
			}
		}
		out, err := h.svc.ApplyPlan(c.ctx, c.who, c.r.PathValue("planId"), c.r.Header.Get(constants.HeaderIfMatch), destroy)
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) GetTerraformRun() http.HandlerFunc {
	return h.handle("runs.get", func(c call) error {
		out, err := h.svc.GetProgramRun(c.ctx, c.who, c.r.PathValue("runId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListTerraformRunLogs() http.HandlerFunc {
	return h.handle("runs.logs", func(c call) error {
		items, err := h.svc.ListRunLogs(c.ctx, c.who, c.r.PathValue("runId"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(l contracts.TerraformRunLogLine) string { return strconv.FormatInt(l.Sequence, 10) }, "run_logs")
	})
}

func (h *InfrastructureAsCodeHandler) ListTerraformRunEvents() http.HandlerFunc {
	return h.handle("runs.events", func(c call) error {
		items, err := h.svc.ListRunEvents(c.ctx, c.who, c.r.PathValue("runId"))
		if err != nil {
			return err
		}
		return paginate(c, items, func(e contracts.TerraformRunEvent) string { return e.EventID }, "run_evts")
	})
}

func (h *InfrastructureAsCodeHandler) CancelTerraformRun() http.HandlerFunc {
	return h.handle("runs.cancel", func(c call) error {
		out, err := h.svc.CancelProgramRun(c.ctx, c.who, c.r.PathValue("runId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) RetryTerraformRun() http.HandlerFunc {
	return h.handle("runs.retry", func(c call) error {
		out, err := h.svc.RetryProgramRun(c.ctx, c.who, c.r.PathValue("runId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListDriftReports() http.HandlerFunc {
	return h.handle("drift.list", func(c call) error {
		wsID := strings.TrimSpace(c.r.URL.Query().Get("workspaceId"))
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("ws="+wsID))
		if err != nil {
			return err
		}
		items, err := h.svc.ListDriftReports(c.ctx, c.who, wsID, pageReq.LastID, pageReq.Limit)
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(d contracts.DriftReportRecord) string { return d.ReportID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.DriftReportRecord]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) GetDriftReport() http.HandlerFunc {
	return h.handle("drift.get", func(c call) error {
		out, err := h.svc.GetDriftReport(c.ctx, c.who, c.r.PathValue("reportId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ReconcileDriftReport() http.HandlerFunc {
	return h.handle("drift.reconcile", func(c call) error {
		body, err := decode[contracts.ReconcileDriftBody](c)
		if err != nil {
			return err
		}
		out, err := h.svc.ReconcileDriftReport(c.ctx, c.who, c.r.PathValue("reportId"), body)
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListAppInfrastructureTargets() http.HandlerFunc {
	return h.handle("app_targets.list", func(c call) error {
		appID := c.r.PathValue("appId")
		pageReq, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash("app="+appID))
		if err != nil {
			return err
		}
		items, err := h.svc.ListInfraTargets(c.ctx, c.who, appID, pageReq.LastID, pageReq.Limit)
		if err != nil {
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(c.r, pageReq, items, func(t contracts.InfrastructureTarget) string { return t.TargetID })
		middleware.WriteSuccessEnvelope(c.w, pagedReq, http.StatusOK, contracts.ProgramListPage[contracts.InfrastructureTarget]{Items: paged})
		return nil
	})
}

func (h *InfrastructureAsCodeHandler) CreateAppInfrastructureTarget() http.HandlerFunc {
	return h.handle("app_targets.create", func(c call) error {
		req, err := decode[contracts.CreateInfraTargetRequest](c)
		if err != nil {
			return err
		}
		out, err := h.svc.CreateInfraTarget(c.ctx, c.who, c.r.PathValue("appId"), req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusCreated, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) GetAppInfrastructureTarget() http.HandlerFunc {
	return h.handle("app_targets.get", func(c call) error {
		out, err := h.svc.GetInfraTarget(c.ctx, c.who, c.r.PathValue("appId"), c.r.PathValue("targetId"))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) DeleteAppInfrastructureTarget() http.HandlerFunc {
	return h.handle("app_targets.delete", func(c call) error {
		if err := h.svc.DeleteInfraTarget(c.ctx, c.who, c.r.PathValue("appId"), c.r.PathValue("targetId"), c.r.Header.Get(constants.HeaderIfMatch)); err != nil {
			return err
		}
		c.w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
