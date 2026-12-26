/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM ROUTER EXTENSION (V.3 role 01)

 1. Role:
    - Mounts all cloud-connections, templates, terraform-modules, infrastructure-projects,
    terraform workspaces/plans/runs/drift, regions, and app infrastructure-targets routes.
 2. Invariants:
    - Closed method sets (405 with Allow); RBAC + mandatory Idempotency-Key on unsafe mutations.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func (r *InfrastructureAsCodeRouter) registerProgramRoutes(mux *http.ServeMux) {
	r.registerConnectionAndCatalogRoutes(mux)
	r.registerProjectAndWorkspaceRoutes(mux)
	r.registerPlanRunDriftAndTargetRoutes(mux)
}

func (r *InfrastructureAsCodeRouter) registerConnectionAndCatalogRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointIaCRegions, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListIacRegions())}.serve)
	mux.HandleFunc(constants.EndpointCloudConnections, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListCloudConnections()), http.MethodPost: r.mutate(constants.EndpointCloudConnections, authz.ActionWrite, r.h.CreateCloudConnection())}.serve)
	mux.HandleFunc(contracts.PathCloudConnectionTrustSetup, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.CloudConnectionTrustSetup())}.serve)
	mux.HandleFunc(contracts.PathConnectionApprovals, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListConnectionApprovals())}.serve)
	mux.HandleFunc(contracts.PathCloudConnectionApprove, verbs{http.MethodPost: r.mutate(contracts.PathCloudConnectionApprove, authz.ActionWrite, r.h.ApproveCloudConnection())}.serve)
	mux.HandleFunc(contracts.PathCloudConnectorHosts, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListConnectorHosts()), http.MethodPost: r.mutate(contracts.PathCloudConnectorHosts, authz.ActionWrite, r.h.AddConnectorHost())}.serve)
	mux.HandleFunc(contracts.PathCloudConnectorHostByName, verbs{http.MethodDelete: r.mutate(contracts.PathCloudConnectorHostByName, authz.ActionDelete, r.h.DeleteConnectorHost())}.serve)
	mux.HandleFunc(constants.EndpointCloudConnectionByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetCloudConnection()), http.MethodPatch: r.mutate(constants.EndpointCloudConnectionByID, authz.ActionWrite, r.h.UpdateCloudConnection()), http.MethodDelete: r.mutate(constants.EndpointCloudConnectionByID, authz.ActionDelete, r.h.DisconnectCloudConnection())}.serve)
	mux.HandleFunc(constants.EndpointCloudConnectionValidate, verbs{http.MethodPost: r.mutate(constants.EndpointCloudConnectionValidate, authz.ActionWrite, r.h.ValidateCloudConnection())}.serve)
	mux.HandleFunc(constants.EndpointCloudConnectionIdentity, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetCloudConnectionIdentity())}.serve)
	mux.HandleFunc(constants.EndpointCloudConnectionRegions, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListCloudConnectionRegions())}.serve)
	mux.HandleFunc(constants.EndpointCloudConnectionQuotas, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListCloudConnectionQuotas())}.serve)
	mux.HandleFunc(constants.EndpointCloudConnectionServices, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListCloudConnectionServices())}.serve)
	mux.HandleFunc(constants.EndpointTerraformModules, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListProgramModules())}.serve)
	mux.HandleFunc(constants.EndpointTerraformModuleByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetProgramModule())}.serve)
	mux.HandleFunc(constants.EndpointTerraformModuleVersions, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListProgramModuleVersions())}.serve)
	mux.HandleFunc(constants.EndpointInfraTemplates, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListInfraTemplates()), http.MethodPost: r.mutate(constants.EndpointInfraTemplates, authz.ActionWrite, r.h.CreateInfraTemplate())}.serve)
	mux.HandleFunc(constants.EndpointInfraTemplateByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetInfraTemplate()), http.MethodPatch: r.mutate(constants.EndpointInfraTemplateByID, authz.ActionWrite, r.h.UpdateInfraTemplate())}.serve)
	mux.HandleFunc(constants.EndpointInfraTemplateVersions, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListInfraTemplateVersions())}.serve)
	mux.HandleFunc(constants.EndpointInfraTemplateSchema, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetInfraTemplateSchema())}.serve)
	mux.HandleFunc(constants.EndpointInfraTemplateValidate, verbs{http.MethodPost: r.mutate(constants.EndpointInfraTemplateValidate, authz.ActionRead, r.h.ValidateInfraTemplateInputs())}.serve)
}

func (r *InfrastructureAsCodeRouter) registerProjectAndWorkspaceRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointInfraProjects, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListInfraProjects()), http.MethodPost: r.mutate(constants.EndpointInfraProjects, authz.ActionWrite, r.h.CreateInfraProject())}.serve)
	mux.HandleFunc(constants.EndpointInfraProjectByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetInfraProject()), http.MethodPatch: r.mutate(constants.EndpointInfraProjectByID, authz.ActionWrite, r.h.UpdateInfraProject()), http.MethodDelete: r.mutate(constants.EndpointInfraProjectByID, authz.ActionDelete, r.h.ArchiveInfraProject())}.serve)
	mux.HandleFunc(constants.EndpointInfraProjectEnvironments, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListInfraProjectEnvironments()), http.MethodPost: r.mutate(constants.EndpointInfraProjectEnvironments, authz.ActionWrite, r.h.CreateInfraProjectEnvironment())}.serve)
	mux.HandleFunc(constants.EndpointInfraProjectResources, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListInfraProjectResources())}.serve)
	mux.HandleFunc(constants.EndpointInfraProjectOutputs, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListInfraProjectOutputs())}.serve)
	mux.HandleFunc(constants.EndpointInfraProjectHistory, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListInfraProjectHistory())}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaces, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListTerraformWorkspaces()), http.MethodPost: r.mutate(constants.EndpointTerraformWorkspaces, authz.ActionWrite, r.h.CreateTerraformWorkspace())}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetTerraformWorkspace()), http.MethodPatch: r.mutate(constants.EndpointTerraformWorkspaceByID, authz.ActionWrite, r.h.UpdateTerraformWorkspace()), http.MethodDelete: r.mutate(constants.EndpointTerraformWorkspaceByID, authz.ActionDelete, r.h.ArchiveTerraformWorkspace())}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceVars, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListWorkspaceVariables()), http.MethodPut: r.mutate(constants.EndpointTerraformWorkspaceVars, authz.ActionWrite, r.h.PutWorkspaceVariables())}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceVarByKey, verbs{http.MethodDelete: r.mutate(constants.EndpointTerraformWorkspaceVarByKey, authz.ActionDelete, r.h.DeleteWorkspaceVariable())}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceState, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetWorkspaceStateMetadata())}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceStateVers, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListWorkspaceStateVersions())}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceRefresh, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformWorkspaceRefresh, authz.ActionWrite, r.h.TriggerWorkspaceAction("REFRESH"))}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceInit, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformWorkspaceInit, authz.ActionWrite, r.h.TriggerWorkspaceAction("INIT"))}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceValidate, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformWorkspaceValidate, authz.ActionWrite, r.h.TriggerWorkspaceAction("VALIDATE"))}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceDrift, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformWorkspaceDrift, authz.ActionWrite, r.h.TriggerWorkspaceAction("DRIFT_DETECTION"))}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspacePlan, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformWorkspacePlan, authz.ActionWrite, r.h.CreateTerraformPlan(false))}.serve)
	mux.HandleFunc(constants.EndpointTerraformWorkspaceDestroyPln, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformWorkspaceDestroyPln, authz.ActionWrite, r.h.CreateTerraformPlan(true))}.serve)
}

func (r *InfrastructureAsCodeRouter) registerPlanRunDriftAndTargetRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointTerraformPlanByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetTerraformPlan())}.serve)
	mux.HandleFunc(constants.EndpointTerraformPlanChanges, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListTerraformPlanChanges())}.serve)
	mux.HandleFunc(constants.EndpointTerraformPlanApprove, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformPlanApprove, authz.ActionWrite, r.h.ApproveTerraformPlan())}.serve)
	mux.HandleFunc(constants.EndpointTerraformPlanReject, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformPlanReject, authz.ActionWrite, r.h.RejectTerraformPlan())}.serve)
	mux.HandleFunc(constants.EndpointTerraformPlanApply, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformPlanApply, authz.ActionWrite, r.h.ApplyTerraformPlan(false))}.serve)
	mux.HandleFunc(constants.EndpointTerraformPlanDestroyApply, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformPlanDestroyApply, authz.ActionWrite, r.h.ApplyTerraformPlan(true))}.serve)
	mux.HandleFunc(constants.EndpointTerraformRunByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetTerraformRun())}.serve)
	mux.HandleFunc(constants.EndpointTerraformRunLogs, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListTerraformRunLogs())}.serve)
	mux.HandleFunc(constants.EndpointTerraformRunEvents, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListTerraformRunEvents())}.serve)
	mux.HandleFunc(constants.EndpointTerraformRunCancel, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformRunCancel, authz.ActionWrite, r.h.CancelTerraformRun())}.serve)
	mux.HandleFunc(constants.EndpointTerraformRunRetry, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformRunRetry, authz.ActionWrite, r.h.RetryTerraformRun())}.serve)
	mux.HandleFunc(constants.EndpointTerraformDriftReports, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListDriftReports())}.serve)
	mux.HandleFunc(constants.EndpointTerraformDriftReportByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetDriftReport())}.serve)
	mux.HandleFunc(constants.EndpointTerraformDriftReconcile, verbs{http.MethodPost: r.mutate(constants.EndpointTerraformDriftReconcile, authz.ActionWrite, r.h.ReconcileDriftReport())}.serve)
	mux.HandleFunc(constants.EndpointAppInfrastructureTargets, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListAppInfrastructureTargets()), http.MethodPost: r.mutate(constants.EndpointAppInfrastructureTargets, authz.ActionWrite, r.h.CreateAppInfrastructureTarget())}.serve)
	mux.HandleFunc(constants.EndpointAppInfrastructureTargetByID, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetAppInfrastructureTarget()), http.MethodDelete: r.mutate(constants.EndpointAppInfrastructureTargetByID, authz.ActionDelete, r.h.DeleteAppInfrastructureTarget())}.serve)
}

func (r *InfrastructureAsCodeRouter) programKernelRoutes() []kernel.Route {
	out := r.programCatalogKernelRoutes()
	return append(out, r.programExecKernelRoutes()...)
}

func (r *InfrastructureAsCodeRouter) programCatalogKernelRoutes() []kernel.Route {
	out := []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointIaCRegions, Handler: r.h.ListIacRegions()},
		{Method: http.MethodPost, Pattern: constants.EndpointCloudConnections, Handler: r.h.CreateCloudConnection()},
		{Method: http.MethodGet, Pattern: constants.EndpointCloudConnections, Handler: r.h.ListCloudConnections()},
		{Method: http.MethodGet, Pattern: contracts.PathCloudConnectionTrustSetup, Handler: r.h.CloudConnectionTrustSetup()},
		{Method: http.MethodGet, Pattern: contracts.PathConnectionApprovals, Handler: r.h.ListConnectionApprovals()},
		{Method: http.MethodPost, Pattern: contracts.PathCloudConnectionApprove, Handler: r.h.ApproveCloudConnection()},
		{Method: http.MethodGet, Pattern: contracts.PathCloudConnectorHosts, Handler: r.h.ListConnectorHosts()},
		{Method: http.MethodPost, Pattern: contracts.PathCloudConnectorHosts, Handler: r.h.AddConnectorHost()},
		{Method: http.MethodDelete, Pattern: contracts.PathCloudConnectorHostByName, Handler: r.h.DeleteConnectorHost()},
		{Method: http.MethodGet, Pattern: constants.EndpointCloudConnectionByID, Handler: r.h.GetCloudConnection()},
		{Method: http.MethodPatch, Pattern: constants.EndpointCloudConnectionByID, Handler: r.h.UpdateCloudConnection()},
		{Method: http.MethodDelete, Pattern: constants.EndpointCloudConnectionByID, Handler: r.h.DisconnectCloudConnection()},
		{Method: http.MethodPost, Pattern: constants.EndpointCloudConnectionValidate, Handler: r.h.ValidateCloudConnection()},
		{Method: http.MethodGet, Pattern: constants.EndpointCloudConnectionIdentity, Handler: r.h.GetCloudConnectionIdentity()},
		{Method: http.MethodGet, Pattern: constants.EndpointCloudConnectionRegions, Handler: r.h.ListCloudConnectionRegions()},
		{Method: http.MethodGet, Pattern: constants.EndpointCloudConnectionQuotas, Handler: r.h.ListCloudConnectionQuotas()},
		{Method: http.MethodGet, Pattern: constants.EndpointCloudConnectionServices, Handler: r.h.ListCloudConnectionServices()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformModules, Handler: r.h.ListProgramModules()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformModuleByID, Handler: r.h.GetProgramModule()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformModuleVersions, Handler: r.h.ListProgramModuleVersions()},
	}
	return append(out, r.programTemplateProjectKernelRoutes()...)
}

func (r *InfrastructureAsCodeRouter) programTemplateProjectKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointInfraTemplates, Handler: r.h.ListInfraTemplates()},
		{Method: http.MethodPost, Pattern: constants.EndpointInfraTemplates, Handler: r.h.CreateInfraTemplate()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraTemplateByID, Handler: r.h.GetInfraTemplate()},
		{Method: http.MethodPatch, Pattern: constants.EndpointInfraTemplateByID, Handler: r.h.UpdateInfraTemplate()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraTemplateVersions, Handler: r.h.ListInfraTemplateVersions()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraTemplateSchema, Handler: r.h.GetInfraTemplateSchema()},
		{Method: http.MethodPost, Pattern: constants.EndpointInfraTemplateValidate, Handler: r.h.ValidateInfraTemplateInputs()},
		{Method: http.MethodPost, Pattern: constants.EndpointInfraProjects, Handler: r.h.CreateInfraProject()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraProjects, Handler: r.h.ListInfraProjects()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraProjectByID, Handler: r.h.GetInfraProject()},
		{Method: http.MethodPatch, Pattern: constants.EndpointInfraProjectByID, Handler: r.h.UpdateInfraProject()},
		{Method: http.MethodDelete, Pattern: constants.EndpointInfraProjectByID, Handler: r.h.ArchiveInfraProject()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraProjectEnvironments, Handler: r.h.ListInfraProjectEnvironments()},
		{Method: http.MethodPost, Pattern: constants.EndpointInfraProjectEnvironments, Handler: r.h.CreateInfraProjectEnvironment()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraProjectResources, Handler: r.h.ListInfraProjectResources()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraProjectOutputs, Handler: r.h.ListInfraProjectOutputs()},
		{Method: http.MethodGet, Pattern: constants.EndpointInfraProjectHistory, Handler: r.h.ListInfraProjectHistory()},
	}
}

func (r *InfrastructureAsCodeRouter) programExecKernelRoutes() []kernel.Route {
	out := []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformWorkspaces, Handler: r.h.CreateTerraformWorkspace()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformWorkspaces, Handler: r.h.ListTerraformWorkspaces()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformWorkspaceByID, Handler: r.h.GetTerraformWorkspace()},
		{Method: http.MethodPatch, Pattern: constants.EndpointTerraformWorkspaceByID, Handler: r.h.UpdateTerraformWorkspace()},
		{Method: http.MethodDelete, Pattern: constants.EndpointTerraformWorkspaceByID, Handler: r.h.ArchiveTerraformWorkspace()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformWorkspaceVars, Handler: r.h.ListWorkspaceVariables()},
		{Method: http.MethodPut, Pattern: constants.EndpointTerraformWorkspaceVars, Handler: r.h.PutWorkspaceVariables()},
		{Method: http.MethodDelete, Pattern: constants.EndpointTerraformWorkspaceVarByKey, Handler: r.h.DeleteWorkspaceVariable()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformWorkspaceState, Handler: r.h.GetWorkspaceStateMetadata()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformWorkspaceStateVers, Handler: r.h.ListWorkspaceStateVersions()},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformWorkspaceRefresh, Handler: r.h.TriggerWorkspaceAction("REFRESH")},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformWorkspaceInit, Handler: r.h.TriggerWorkspaceAction("INIT")},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformWorkspaceValidate, Handler: r.h.TriggerWorkspaceAction("VALIDATE")},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformWorkspaceDrift, Handler: r.h.TriggerWorkspaceAction("DRIFT_DETECTION")},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformWorkspacePlan, Handler: r.h.CreateTerraformPlan(false)},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformWorkspaceDestroyPln, Handler: r.h.CreateTerraformPlan(true)},
	}
	return append(out, r.programPlanRunKernelRoutes()...)
}

func (r *InfrastructureAsCodeRouter) programPlanRunKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformPlanByID, Handler: r.h.GetTerraformPlan()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformPlanChanges, Handler: r.h.ListTerraformPlanChanges()},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformPlanApprove, Handler: r.h.ApproveTerraformPlan()},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformPlanReject, Handler: r.h.RejectTerraformPlan()},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformPlanApply, Handler: r.h.ApplyTerraformPlan(false)},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformPlanDestroyApply, Handler: r.h.ApplyTerraformPlan(true)},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformRunByID, Handler: r.h.GetTerraformRun()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformRunLogs, Handler: r.h.ListTerraformRunLogs()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformRunEvents, Handler: r.h.ListTerraformRunEvents()},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformRunCancel, Handler: r.h.CancelTerraformRun()},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformRunRetry, Handler: r.h.RetryTerraformRun()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformDriftReports, Handler: r.h.ListDriftReports()},
		{Method: http.MethodGet, Pattern: constants.EndpointTerraformDriftReportByID, Handler: r.h.GetDriftReport()},
		{Method: http.MethodPost, Pattern: constants.EndpointTerraformDriftReconcile, Handler: r.h.ReconcileDriftReport()},
		{Method: http.MethodGet, Pattern: constants.EndpointAppInfrastructureTargets, Handler: r.h.ListAppInfrastructureTargets()},
		{Method: http.MethodPost, Pattern: constants.EndpointAppInfrastructureTargets, Handler: r.h.CreateAppInfrastructureTarget()},
		{Method: http.MethodGet, Pattern: constants.EndpointAppInfrastructureTargetByID, Handler: r.h.GetAppInfrastructureTarget()},
		{Method: http.MethodDelete, Pattern: constants.EndpointAppInfrastructureTargetByID, Handler: r.h.DeleteAppInfrastructureTarget()},
	}
}
