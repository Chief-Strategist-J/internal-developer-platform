import type { LogPage } from "../models/server-deployment.model";
import {
  DISCOVERY_PATHS,
  type Activity,
  type CursorPage,
  type CursorQuery,
  type DiscoveryJob,
  type DiscoverySection,
  type Inventory,
  type Job,
  type RemoteCommand,
  type RotateKeyRequest,
  type SectionSummary,
  type ValidationResult
} from "../models/server-deployment.discovery.model";
import {
  MONITORING_PATHS,
  type Application,
  type ApplicationPorts,
  type ApplicationTechnology,
  type ComponentSpec,
  type GeneratePlanRequest,
  type HealthCheck,
  type LogSummary,
  type Integration,
  type ModifyPlanRequest,
  type Plan,
  type SaveCheckRequest,
  type SaveIntegrationRequest
} from "../models/server-deployment.monitoring.model";
import {
  OPS_PATHS,
  type AdoptRequest,
  type ChangeComponentRequest,
  type Component,
  type ComponentState,
  type Connection,
  type ConnectionRequest,
  type EnrollRequest,
  type Enrollment,
  type EnrollmentRequest,
  type HostKeyRequest,
  type RegisterComponentRequest,
  type RuntimeLog
} from "../models/server-deployment.agents.model";
import type { TestResult } from "../models/server-deployment.model";
import { ServerDeploymentHttpAdapter } from "./server-deployment.adapter";

/**
 * Typed client for the extended server-deployment REST API surface.
 * Reuses ServerDeploymentHttpAdapter for auth, idempotency keys, If-Match, and problem parsing.
 */
export class ServerDeploymentOpsAdapter {
  constructor(private readonly http: ServerDeploymentHttpAdapter) {}

  // ---- Discovery & Inventory ----

  public listDiscoveries(serverId: string, query?: CursorQuery): Promise<CursorPage<DiscoveryJob>> {
    return this.http.cursorPage<DiscoveryJob>(DISCOVERY_PATHS.discovery(serverId), query);
  }

  public startDiscovery(serverId: string): Promise<DiscoveryJob> {
    return this.http.postEmpty<DiscoveryJob>(DISCOVERY_PATHS.discovery(serverId));
  }

  public validateDiscovery(serverId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(DISCOVERY_PATHS.discoveryValidate(serverId));
  }

  public getDiscovery(serverId: string, jobId: string): Promise<DiscoveryJob> {
    return this.http.read<DiscoveryJob>(DISCOVERY_PATHS.discoveryJob(serverId, jobId));
  }

  public retryDiscovery(serverId: string, jobId: string): Promise<DiscoveryJob> {
    return this.http.postEmpty<DiscoveryJob>(DISCOVERY_PATHS.discoveryRetry(serverId, jobId));
  }

  public validateRetryDiscovery(serverId: string, jobId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(DISCOVERY_PATHS.discoveryRetryValidate(serverId, jobId));
  }

  public cancelDiscovery(serverId: string, jobId: string): Promise<DiscoveryJob> {
    return this.http.postEmpty<DiscoveryJob>(DISCOVERY_PATHS.discoveryCancel(serverId, jobId));
  }

  public validateCancelDiscovery(serverId: string, jobId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(DISCOVERY_PATHS.discoveryCancelValidate(serverId, jobId));
  }

  public getDiscoveryCapabilities(serverId: string, jobId: string): Promise<SectionSummary[]> {
    return this.http.read<SectionSummary[]>(DISCOVERY_PATHS.discoveryCapabilities(serverId, jobId));
  }

  public getDiscoveryPermissions(serverId: string, jobId: string): Promise<SectionSummary[]> {
    return this.http.read<SectionSummary[]>(DISCOVERY_PATHS.discoveryPermissions(serverId, jobId));
  }

  public getDiscoveryWarnings(serverId: string, jobId: string): Promise<SectionSummary[]> {
    return this.http.read<SectionSummary[]>(DISCOVERY_PATHS.discoveryWarnings(serverId, jobId));
  }

  public getDiscoveryAudit(serverId: string, jobId: string, query?: CursorQuery): Promise<CursorPage<Activity>> {
    return this.http.cursorPage<Activity>(DISCOVERY_PATHS.discoveryAudit(serverId, jobId), query);
  }

  public getInventory(serverId: string): Promise<Inventory> {
    return this.http.read<Inventory>(DISCOVERY_PATHS.inventory(serverId));
  }

  public getInventorySection(serverId: string, section: string): Promise<DiscoverySection> {
    return this.http.read<DiscoverySection>(DISCOVERY_PATHS.inventorySection(serverId, section));
  }

  public getRuntimes(serverId: string): Promise<SectionSummary[]> {
    return this.http.read<SectionSummary[]>(DISCOVERY_PATHS.runtimes(serverId));
  }

  // ---- Server Activity & Credential Rotation ----

  public listServerActivity(serverId: string, query?: CursorQuery): Promise<CursorPage<Activity>> {
    return this.http.cursorPage<Activity>(DISCOVERY_PATHS.activity(serverId), query);
  }

  public rotateCredentials(serverId: string, req: RotateKeyRequest): Promise<{ id: string; fingerprint: string; trusted: boolean }> {
    return this.http.post(DISCOVERY_PATHS.rotate(serverId), req);
  }

  public validateRotateCredentials(serverId: string, req: RotateKeyRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(DISCOVERY_PATHS.rotateValidate(serverId), req);
  }

  // ---- Jobs ----

  public listJobs(query?: CursorQuery): Promise<CursorPage<Job>> {
    return this.http.cursorPage<Job>(DISCOVERY_PATHS.jobs, query);
  }

  public getJob(jobId: string): Promise<Job> {
    return this.http.read<Job>(DISCOVERY_PATHS.job(jobId));
  }

  public getJobLogs(jobId: string): Promise<RuntimeLog> {
    return this.http.read<RuntimeLog>(DISCOVERY_PATHS.jobLogs(jobId));
  }

  public listJobEvents(jobId: string, query?: CursorQuery): Promise<CursorPage<Activity>> {
    return this.http.cursorPage<Activity>(DISCOVERY_PATHS.jobEvents(jobId), query);
  }

  public cancelJob(jobId: string): Promise<Job> {
    return this.http.postEmpty<Job>(DISCOVERY_PATHS.jobCancel(jobId));
  }

  public validateCancelJob(jobId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(DISCOVERY_PATHS.jobCancelValidate(jobId));
  }

  public retryJob(jobId: string): Promise<Job> {
    return this.http.postEmpty<Job>(DISCOVERY_PATHS.jobRetry(jobId));
  }

  public validateRetryJob(jobId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(DISCOVERY_PATHS.jobRetryValidate(jobId));
  }

  // ---- Monitoring Integrations ----

  public listIntegrations(query?: CursorQuery): Promise<CursorPage<Integration>> {
    return this.http.cursorPage<Integration>(MONITORING_PATHS.integrations, query);
  }

  public getIntegration(name: string): Promise<Integration> {
    return this.http.read<Integration>(MONITORING_PATHS.integration(name));
  }

  /** Sends If-Match when updating an existing integration (`version > 0`). */
  public saveIntegration(name: string, req: SaveIntegrationRequest, version?: number): Promise<Integration> {
    const options = version !== undefined && version > 0 ? { ifMatch: version } : undefined;
    return this.http.put<Integration>(MONITORING_PATHS.integration(name), req, options);
  }

  public deleteIntegration(name: string, version: number): Promise<{ id: string }> {
    return this.http.remove<{ id: string }>(MONITORING_PATHS.integration(name), { ifMatch: version });
  }

  // ---- Monitoring Plans ----

  public generatePlan(req: GeneratePlanRequest): Promise<Plan> {
    return this.http.post<Plan>(MONITORING_PATHS.planGenerate, req);
  }

  public validateGeneratePlan(req: GeneratePlanRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(MONITORING_PATHS.planGenerateValidate, req);
  }

  public listPlans(query?: CursorQuery): Promise<CursorPage<Plan>> {
    return this.http.cursorPage<Plan>(MONITORING_PATHS.plans, query);
  }

  public getPlan(planId: string): Promise<Plan> {
    return this.http.read<Plan>(MONITORING_PATHS.plan(planId));
  }

  public modifyPlan(planId: string, req: ModifyPlanRequest, version: number): Promise<Plan> {
    return this.http.patch<Plan>(MONITORING_PATHS.plan(planId), req, { ifMatch: version });
  }

  public getPlanExecution(planId: string): Promise<Plan> {
    return this.http.read<Plan>(MONITORING_PATHS.planExecution(planId));
  }

  public validatePlan(planId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(MONITORING_PATHS.planValidate(planId));
  }

  public approvePlan(planId: string, version: number): Promise<Plan> {
    return this.http.postEmpty<Plan>(MONITORING_PATHS.planApprove(planId), { ifMatch: version });
  }

  public validateApprovePlan(planId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(MONITORING_PATHS.planApproveValidate(planId));
  }

  public rejectPlan(planId: string, version: number): Promise<Plan> {
    return this.http.postEmpty<Plan>(MONITORING_PATHS.planReject(planId), { ifMatch: version });
  }

  public validateRejectPlan(planId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(MONITORING_PATHS.planRejectValidate(planId));
  }

  public executePlan(planId: string, version: number): Promise<Plan> {
    return this.http.postEmpty<Plan>(MONITORING_PATHS.planExecute(planId), { ifMatch: version });
  }

  public validateExecutePlan(planId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(MONITORING_PATHS.planExecuteValidate(planId));
  }

  public rollbackPlan(planId: string, version: number): Promise<Plan> {
    return this.http.postEmpty<Plan>(MONITORING_PATHS.planRollback(planId), { ifMatch: version });
  }

  public validateRollbackPlan(planId: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(MONITORING_PATHS.planRollbackValidate(planId));
  }

  // ---- Server Applications & Health Checks ----

  public getLogSummary(serverId: string): Promise<LogSummary> {
    return this.http.read<LogSummary>(MONITORING_PATHS.logSummary(serverId));
  }

  public searchLogs(serverId: string, source: string, q: string): Promise<LogPage> {
    return this.http.read<LogPage>(MONITORING_PATHS.logSearch(serverId, source, q));
  }

  public listApplications(serverId: string, query?: CursorQuery): Promise<CursorPage<Application>> {
    return this.http.cursorPage<Application>(MONITORING_PATHS.applications(serverId), query);
  }

  public getApplication(serverId: string, appId: string): Promise<Application> {
    return this.http.read<Application>(MONITORING_PATHS.application(serverId, appId));
  }

  public getApplicationProcesses(serverId: string, appId: string): Promise<string[]> {
    return this.http.read<string[]>(MONITORING_PATHS.applicationProcesses(serverId, appId));
  }

  public getApplicationPorts(serverId: string, appId: string): Promise<ApplicationPorts> {
    return this.http.read<ApplicationPorts>(MONITORING_PATHS.applicationPorts(serverId, appId));
  }

  public getApplicationLogSources(serverId: string, appId: string): Promise<string[]> {
    return this.http.read<string[]>(MONITORING_PATHS.applicationLogSources(serverId, appId));
  }

  public getApplicationTechnology(serverId: string, appId: string): Promise<ApplicationTechnology> {
    return this.http.read<ApplicationTechnology>(MONITORING_PATHS.applicationTechnology(serverId, appId));
  }

  public getApplicationDependencies(serverId: string, appId: string): Promise<string[]> {
    return this.http.read<string[]>(MONITORING_PATHS.applicationDependencies(serverId, appId));
  }

  public listHealthChecks(serverId: string, appId: string, query?: CursorQuery): Promise<CursorPage<HealthCheck>> {
    return this.http.cursorPage<HealthCheck>(MONITORING_PATHS.healthChecks(serverId, appId), query);
  }

  public createHealthCheck(serverId: string, appId: string, req: SaveCheckRequest): Promise<HealthCheck> {
    return this.http.post<HealthCheck>(MONITORING_PATHS.healthChecks(serverId, appId), req);
  }

  public validateHealthCheck(serverId: string, appId: string, req: SaveCheckRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(MONITORING_PATHS.healthChecksValidate(serverId, appId), req);
  }

  // ---- Connections, Disconnect, SSH & Adopt ----

  public disconnectServer(serverId: string): Promise<Connection> {
    return this.http.postEmpty<Connection>(OPS_PATHS.disconnect(serverId));
  }

  /** Note: backend returns a Connection preview rather than `{ valid: true }`. */
  public validateDisconnectServer(serverId: string): Promise<Connection> {
    return this.http.validate<Connection>(OPS_PATHS.disconnectValidate(serverId));
  }

  public getConnection(id: string): Promise<Connection> {
    return this.http.read<Connection>(OPS_PATHS.connection(id));
  }

  public deleteConnection(id: string): Promise<Connection> {
    return this.http.remove<Connection>(OPS_PATHS.connection(id));
  }

  public getConnectionHealth(id: string): Promise<TestResult> {
    return this.http.read<TestResult>(OPS_PATHS.connectionHealth(id));
  }

  public getConnectionPermissions(id: string): Promise<SectionSummary[]> {
    return this.http.read<SectionSummary[]>(OPS_PATHS.connectionPermissions(id));
  }

  public reconnectConnection(id: string): Promise<TestResult> {
    return this.http.postEmpty<TestResult>(OPS_PATHS.connectionReconnect(id));
  }

  public testSshConnection(req: ConnectionRequest): Promise<TestResult> {
    return this.http.post<TestResult>(OPS_PATHS.sshTest, req);
  }

  public validateSshHostKey(req: HostKeyRequest): Promise<TestResult> {
    return this.http.post<TestResult>(OPS_PATHS.sshValidateHostKey, req);
  }

  public adoptAgent(req: AdoptRequest): Promise<Component> {
    return this.http.post<Component>(OPS_PATHS.adopt, req);
  }

  public validateAdoptAgent(req: AdoptRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.adoptValidate, req);
  }

  // ---- Agents ----

  public listAgents(query?: CursorQuery): Promise<CursorPage<Component>> {
    return this.http.cursorPage<Component>(OPS_PATHS.agents, query);
  }

  public getAgent(id: string): Promise<Component> {
    return this.http.read<Component>(OPS_PATHS.agent(id));
  }

  public getAgentAudit(id: string, query?: CursorQuery): Promise<CursorPage<RemoteCommand>> {
    return this.http.cursorPage<RemoteCommand>(OPS_PATHS.agentAudit(id), query);
  }

  public getAgentHealth(id: string): Promise<ComponentState> {
    return this.http.read<ComponentState>(OPS_PATHS.agentHealth(id));
  }

  public getAgentVersion(id: string): Promise<Component> {
    return this.http.read<Component>(OPS_PATHS.agentVersion(id));
  }

  public getAgentConfig(id: string): Promise<ComponentSpec> {
    return this.http.read<ComponentSpec>(OPS_PATHS.agentConfig(id));
  }

  public updateAgentConfig(id: string, req: ChangeComponentRequest): Promise<Plan> {
    return this.http.post<Plan>(OPS_PATHS.agentConfig(id), req);
  }

  public validateUpdateAgentConfig(id: string, req: ChangeComponentRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.agentConfigValidate(id), req);
  }

  public restartAgent(id: string, req?: ChangeComponentRequest): Promise<Plan> {
    return req ? this.http.post<Plan>(OPS_PATHS.agentRestart(id), req) : this.http.postEmpty<Plan>(OPS_PATHS.agentRestart(id));
  }

  public validateRestartAgent(id: string, req?: ChangeComponentRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.agentRestartValidate(id), req);
  }

  public upgradeAgent(id: string, req: ChangeComponentRequest): Promise<Plan> {
    return this.http.post<Plan>(OPS_PATHS.agentUpgrade(id), req);
  }

  public validateUpgradeAgent(id: string, req: ChangeComponentRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.agentUpgradeValidate(id), req);
  }

  public uninstallAgent(id: string, req?: ChangeComponentRequest): Promise<Plan> {
    return req ? this.http.post<Plan>(OPS_PATHS.agentUninstall(id), req) : this.http.postEmpty<Plan>(OPS_PATHS.agentUninstall(id));
  }

  public validateUninstallAgent(id: string, req?: ChangeComponentRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.agentUninstallValidate(id), req);
  }

  public revokeAgent(id: string): Promise<Component> {
    return this.http.postEmpty<Component>(OPS_PATHS.agentRevoke(id));
  }

  public validateRevokeAgent(id: string): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.agentRevokeValidate(id));
  }

  public createEnrollmentToken(req: EnrollmentRequest): Promise<Enrollment> {
    return this.http.post<Enrollment>(OPS_PATHS.enrollmentTokens, req);
  }

  public validateEnrollmentToken(req: EnrollmentRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.enrollmentTokensValidate, req);
  }

  public registerAgent(req: EnrollRequest): Promise<Component> {
    return this.http.post<Component>(OPS_PATHS.agentRegister, req);
  }

  public validateRegisterAgent(req: EnrollRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.agentRegisterValidate, req);
  }

  // ---- Collectors ----

  public listCollectors(query?: CursorQuery): Promise<CursorPage<Component>> {
    return this.http.cursorPage<Component>(OPS_PATHS.collectors, query);
  }

  public createCollector(req: RegisterComponentRequest): Promise<Plan> {
    return this.http.post<Plan>(OPS_PATHS.collectors, req);
  }

  public validateCreateCollector(req: RegisterComponentRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.collectorsValidate, req);
  }

  public getCollector(id: string): Promise<Component> {
    return this.http.read<Component>(OPS_PATHS.collector(id));
  }

  public getCollectorAudit(id: string, query?: CursorQuery): Promise<CursorPage<RemoteCommand>> {
    return this.http.cursorPage<RemoteCommand>(OPS_PATHS.collectorAudit(id), query);
  }

  public getCollectorStatus(id: string): Promise<ComponentState> {
    return this.http.read<ComponentState>(OPS_PATHS.collectorStatus(id));
  }

  public getCollectorConfig(id: string): Promise<ComponentSpec> {
    return this.http.read<ComponentSpec>(OPS_PATHS.collectorConfig(id));
  }

  public getCollectorTargets(id: string): Promise<Component> {
    return this.http.read<Component>(OPS_PATHS.collectorTargets(id));
  }

  public getCollectorErrors(id: string): Promise<RuntimeLog> {
    return this.http.read<RuntimeLog>(OPS_PATHS.collectorErrors(id));
  }

  /** Note: backend returns ComponentState rather than `{ valid: true }`. */
  public validateCollector(id: string): Promise<ComponentState> {
    return this.http.validate<ComponentState>(OPS_PATHS.collectorValidate(id));
  }

  public configureCollector(id: string, req: ChangeComponentRequest): Promise<Plan> {
    return this.http.post<Plan>(OPS_PATHS.collectorConfigure(id), req);
  }

  public validateConfigureCollector(id: string, req: ChangeComponentRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.collectorConfigureValidate(id), req);
  }

  public restartCollector(id: string, req?: ChangeComponentRequest): Promise<Plan> {
    return req ? this.http.post<Plan>(OPS_PATHS.collectorRestart(id), req) : this.http.postEmpty<Plan>(OPS_PATHS.collectorRestart(id));
  }

  public validateRestartCollector(id: string, req?: ChangeComponentRequest): Promise<ValidationResult> {
    return this.http.validate<ValidationResult>(OPS_PATHS.collectorRestartValidate(id), req);
  }

  // ---- Audit ----

  public listRemoteCommands(query?: CursorQuery): Promise<CursorPage<RemoteCommand>> {
    return this.http.cursorPage<RemoteCommand>(DISCOVERY_PATHS.remoteCommands, query);
  }

  public listMonitoringChanges(query?: CursorQuery): Promise<CursorPage<Activity>> {
    return this.http.cursorPage<Activity>(DISCOVERY_PATHS.monitoringChanges, query);
  }
}
