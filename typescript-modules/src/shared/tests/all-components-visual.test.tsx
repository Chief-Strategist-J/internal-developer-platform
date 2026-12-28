import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Drawer, MantineProvider, Modal, createTheme } from "@mantine/core";
import { BuildWorkflowProposalAction } from "../../app/build-workflow-proposal";
import { ConnectGitHub } from "../../app/connect-github";
import { ConnectInfra } from "../../app/connect-infra";
import { FeatureStatus, FeatureStatusBadge } from "../../app/feature-status";
import { FEATURES } from "../../app/flows";
import { MasterDataPage } from "../../app/master-data";
import { ServicePicker } from "../../app/service-picker";
import { SourcePicker } from "../../app/source-picker";
import { StrategyPicker } from "../../app/strategy-picker";
import { AutomatedRollbackHttpAdapter, AutomatedRollbackViewComponent } from "../../features/automated-rollback/index";
import { RollbackStatus } from "../../features/automated-rollback/ui/automated-rollback.status";
import { ClusterManagementHttpAdapter } from "../../features/cluster-overview/adapter/cluster-management.adapter";
import { ClusterOverviewHttpAdapter } from "../../features/cluster-overview/adapter/cluster-overview.adapter";
import { DockerHostHttpAdapter } from "../../features/cluster-overview/adapter/docker-host.adapter";
import type { ClusterWire } from "../../features/cluster-overview/models/cluster-management.model";
import type { DockerHostWire } from "../../features/cluster-overview/models/docker-host.model";
import {
  CreateConfigMapDialog,
  CreateNamespaceDialog as CreateManagedNamespaceDialog,
  CreateServiceDialog as CreateManagedServiceDialog,
  CreateWorkloadDialog,
  DrainDialog,
  EditClusterDialog,
  EditConfigMapDialog,
  EditNamespaceDialog,
  EditServiceDialog,
  EditWorkloadDialog,
  ExecDialog,
  LogsDialog,
  RegisterClusterDialog,
  RollbackDialog,
  SaveDialog,
  ScaleDialog,
  SecretDialog,
  ViewerDialog
} from "../../features/cluster-overview/ui/cluster-management.forms";
import { CreateClaimDialog, CreateNamespaceDialog as CreateOverviewNamespaceDialog, DryRunDialog } from "../../features/cluster-overview/ui/cluster-overview.dialogs";
import { FootprintTab } from "../../features/cluster-overview/ui/cluster-overview.footprint";
import { ClusterOverviewView } from "../../features/cluster-overview/ui/cluster-overview.view";
import {
  ConnectHostDialog,
  ContainerLogsDialog,
  CreateContainerDialog,
  CreateNetworkDialog,
  CreateVolumeDialog,
  DeleteVolumeDialog,
  EditHostDialog,
  KillDialog,
  NetworkAttachDialog,
  PullImageDialog,
  RegisterHostDialog,
  RenameDialog,
  TimeoutDialog
} from "../../features/cluster-overview/ui/docker-host.forms";
import { DockerSettingsPanel } from "../../features/cluster-overview/ui/docker-host.settings";
import { buildDeliveryInfraConsoles } from "../../features/delivery-infra.consoles";
import { buildSecurityOpsConsoles } from "../../features/security-ops.consoles";
import {
  DeploymentOrchestratorController,
  DeploymentOrchestratorHttpAdapter,
  DeploymentOrchestratorState,
  DeploymentOrchestratorViewComponent
} from "../../features/deployment-orchestrator/index";
import {
  NO_SOURCE,
  NO_STRATEGY,
  type DeploymentRunModel,
  type PipelineStageStatus
} from "../../features/deployment-orchestrator/models/deployment-orchestrator.model";
import { BuildProcessPipeline } from "../../features/deployment-orchestrator/ui/build-process-pipeline";
import { BuildSettingsPanel } from "../../features/deployment-orchestrator/ui/build-settings-panel";
import { RunDetails } from "../../features/deployment-orchestrator/ui/run-details";
import { PlanFormFields } from "../../features/deployment-strategies/index";
import { EMPTY_PLAN_FORM } from "../../features/deployment-strategies/models/deployment-strategies.plan-form";
import { EnvironmentManagementHttpAdapter } from "../../features/environment-management/adapter/environment-management.adapter";
import { PreviewEdgeSettingsForm } from "../../features/environment-management/ui/preview-edge-settings";
import { IaCSourceControlPanel } from "../../features/infrastructure-as-code/ui/iac-source-control.panel";
import { RoleBasedAccessControlController } from "../../features/role-based-access-control/controller/role-based-access-control.controller";
import { RoleBasedAccessControlHttpAdapter } from "../../features/role-based-access-control/adapter/role-based-access-control.adapter";
import { RoleBasedAccessControlState } from "../../features/role-based-access-control/state/role-based-access-control.state";
import { RoleBasedAccessControlViewComponent } from "../../features/role-based-access-control/index";
import { GcpConnectionPanel } from "../../features/self-service-provisioning/index";
import { SelfServiceProvisioningHttpAdapter } from "../../features/self-service-provisioning/adapter/self-service-provisioning.adapter";
import {
  ServiceCatalogController,
  ServiceCatalogHttpAdapter,
  ServiceCatalogState,
  ServiceCatalogViewComponent
} from "../../features/service-catalog/index";
import { SourceControlIntegrationViewComponent } from "../../features/source-control-integration/index";
import { theme } from "../theme/theme";
import { AppActionIcon, AppButton } from "../ui/action-button";
import { AddRecord } from "../ui/add-record";
import { CreateReasonDialog, CreateRecordDialog } from "../ui/create-dialog";
import { DevTools } from "../ui/dev-tools";
import { FeaturePage } from "../ui/feature-page";
import { HowTo, guideFor } from "../ui/how-to";
import { InfoHint, LabelWithHint } from "../ui/info-hint";
import {
  AppAutocomplete,
  AppCheckbox,
  AppCheckboxGroup,
  AppJsonInput,
  AppNumberInput,
  AppSegmentedControl,
  AppSelect,
  AppSwitch,
  AppTagsInput,
  AppTextarea,
  AppTextInput
} from "../ui/inputs";
import { AppSecretInput } from "../ui/inputs/secret-input";
import { LiveData } from "../ui/live-data";
import { NoticeAlert, ProblemAlert } from "../ui/problem-alert";
import { RefInput } from "../ui/ref-input";
import { SectionCard } from "../ui/section-card";
import { SectionHeader } from "../ui/section-header";
import { SettingsPanel } from "../ui/settings-panel";
import { StatusBandSkeleton, SummaryCardsSkeleton, TableSkeleton } from "../ui/shimmer";
import { SignInRequired } from "../ui/sign-in-required";
import { StatusTimeline } from "../ui/status-timeline";

const visualTheme = createTheme({
  ...theme,
  components: {
    ...theme.components,
    Modal: {
      ...theme.components?.Modal,
      defaultProps: {
        ...(theme.components?.Modal?.defaultProps ?? {}),
        withinPortal: false
      }
    },
    Drawer: {
      ...theme.components?.Drawer,
      defaultProps: {
        ...(theme.components?.Drawer?.defaultProps ?? {}),
        withinPortal: false
      }
    }
  }
});

function render(node: React.ReactElement): string {
  return renderToStaticMarkup(React.createElement(MantineProvider, { theme: visualTheme }, node));
}

function assertCleanComponentMarkup(html: string, name: string): void {
  assert.ok(html.length > 0, `${name} produced empty markup`);
  assert.ok(!/mantine-SimpleGrid-root[^>]*>\s*<style/.test(html), `${name} rendered <style> inside SimpleGrid`);
  assert.ok(!html.includes("--badge-color:var(--mantine-color-blue-"), `${name} rendered off-theme blue badge`);
  assert.ok(!html.includes("box-shadow:var(--mantine-shadow-"), `${name} rendered non-flat box-shadow`);
}

function makeSampleRun(overrides: Partial<DeploymentRunModel> = {}): DeploymentRunModel {
  return {
    id: "run-visual-1",
    tenant_id: "default",
    service_name: "orders-api",
    namespace: "prod",
    environment: "production",
    image_repository: "ghcr.io/acme/orders-api",
    image_digest: "sha256:abcdef0123456789abcdef0123456789",
    port: 8080,
    replicas: 2,
    strategy: "rolling",
    strategy_id: "plan-1",
    status: "READY",
    repository_owner: "acme",
    repository_name: "orders",
    repository_url: "https://github.com/acme/orders",
    ref: "main",
    commit_sha: "0123456789abcdef0123456789abcdef01234567",
    commit_message: "feat: release orders",
    commit_author: "dev@acme.test",
    dockerfile_path: "Dockerfile",
    context_dir: ".",
    build_mode: "server",
    build_provider: "local-host",
    endpoint_url: "https://orders.example.test",
    triggered_by: "user@acme.test",
    stages: [{ stage: "build", status: "PASSED", message: "step 1 ok", started_at: "2026-01-01T00:00:01Z", finished_at: "2026-01-01T00:00:05Z", duration_ms: 4000 }],
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:01:00Z",
    ...overrides
  };
}

test("All shared UI components, inputs, app pickers, and panels render cleanly", () => {
  const envApi = new EnvironmentManagementHttpAdapter("");
  const sharedNodes: ReadonlyArray<readonly [string, React.ReactElement]> = [
    ["AppButton:primary", React.createElement(AppButton, { intent: "primary" }, "Deploy")],
    ["AppButton:danger", React.createElement(AppButton, { intent: "danger", lifecycle: "loading", loadingText: "Working…" }, "Delete")],
    ["AppActionIcon", React.createElement(AppActionIcon, { "aria-label": "Refresh" }, "R")],
    ["AppTextInput", React.createElement(AppTextInput, { label: "Name", clearable: true, value: "orders", onChange: () => undefined })],
    ["AppAutocomplete", React.createElement(AppAutocomplete, { label: "Region", data: ["us-central1"], value: "us-central1", onChange: () => undefined })],
    ["AppSecretInput", React.createElement(AppSecretInput, { label: "Token", value: "sec", onChange: () => undefined })],
    ["AppJsonInput", React.createElement(AppJsonInput, { label: "Payload", value: "{\"ok\":true}", onChange: () => undefined })],
    ["AppSelect", React.createElement(AppSelect, { label: "Env", data: ["prod"], value: "prod", onChange: () => undefined })],
    ["AppNumberInput", React.createElement(AppNumberInput, { label: "Port", showStepper: true, value: 8080, onChange: () => undefined })],
    ["AppTagsInput", React.createElement(AppTagsInput, { label: "Regions", value: ["us-central1"], onChange: () => undefined })],
    ["AppTextarea", React.createElement(AppTextarea, { label: "Notes", showCount: true, value: "ok", onChange: () => undefined })],
    ["AppSwitch", React.createElement(AppSwitch, { label: "Dry run", checked: true, onChange: () => undefined })],
    ["AppCheckbox", React.createElement(AppCheckbox, { label: "Wait", checked: true, onChange: () => undefined })],
    [
      "AppCheckboxGroup",
      React.createElement(AppCheckboxGroup, {
        label: "Scopes",
        value: ["read"],
        onChange: () => undefined,
        children: React.createElement(AppCheckbox, { value: "read", label: "Read", onChange: () => undefined })
      })
    ],
    ["AppSegmentedControl", React.createElement(AppSegmentedControl, { data: ["A", "B"], value: "A", onChange: () => undefined })],
    ["RefInput", React.createElement(RefInput, { label: "Service ID", value: "orders", onChange: () => undefined })],
    ["SectionCard", React.createElement(SectionCard, { title: "Deployments", subtitle: "Active rollout summary", icon: React.createElement("span", null, "D"), count: 2, badge: React.createElement("span", null, "Live"), actions: React.createElement(AppButton, { compact: true }, "Refresh"), accentColor: "olive", paddedBody: false, height: "100%", children: React.createElement("div", null, "Body") })],
    ["SectionHeader", React.createElement(SectionHeader, { title: "Runs", count: 1 })],
    ["InfoHint", React.createElement(InfoHint, { subject: "Help", text: "Details" })],
    ["LabelWithHint", React.createElement(LabelWithHint, { label: "Service", hint: "Hint" })],
    ["SignInRequired", React.createElement(SignInRequired, { title: "Sign in", onSignIn: () => undefined })],
    ["ProblemAlert:error", React.createElement(ProblemAlert, { problem: { title: "Error", detail: "Failed", code: "ERR_BAD", traceId: "t-1", requestId: "r-1" } })],
    ["ProblemAlert:kill-switch", React.createElement(ProblemAlert, { problem: { title: "Paused", detail: "Kill switch active", code: "kill_switch_blocked" } })],
    ["NoticeAlert:ok", React.createElement(NoticeAlert, { notice: { ok: true, text: "Saved" } })],
    ["NoticeAlert:err", React.createElement(NoticeAlert, { notice: { ok: false, text: "Denied", code: "ERR_DENIED", traceId: "tr-2" } })],
    ["TableSkeleton", React.createElement(TableSkeleton, { rows: 2, columns: 3 })],
    ["SummaryCardsSkeleton", React.createElement(SummaryCardsSkeleton, { count: 3 })],
    ["StatusBandSkeleton", React.createElement(StatusBandSkeleton)],
    [
      "SettingsPanel:populated",
      React.createElement(SettingsPanel, {
        specs: [
          { key: "mode", label: "Enforcement mode", help: "Controls enforcement", group: "General", kind: "text", fallback: "warn", limit: "warn | enforce" },
          { key: "regions", label: "Allowed regions", help: "Target regions", group: "General", kind: "list", fallback: "us-central1" },
          { key: "timeout_seconds", label: "Timeout seconds", help: "Max wait", group: "Timing", kind: "number", fallback: "60", limit: "1..3600" },
          { key: "custom_prefix", label: "Custom prefix", help: "Prefix value", group: "Timing", kind: "text", fallback: "idp" }
        ],
        live: {
          version: 2,
          settings: {
            mode: { value: "warn", source: "tenant" },
            timeout_seconds: { value: 120, source: "platform" }
          }
        },
        note: "Settings preview",
        onSave: async () => true
      })
    ],
    [
      "StatusTimeline:mixed",
      React.createElement(StatusTimeline, {
        headline: "Rollout readiness",
        items: [
          { title: "Source linked", state: "done", detail: "GitHub connected" },
          { title: "Build queued", state: "now", detail: "Waiting for runner", actions: [{ label: "Configure", onClick: () => undefined }] },
          { title: "Deploy pending", state: "todo", detail: "Awaiting build", actions: [{ label: "Open guide", subtle: true, onClick: () => undefined }] },
          { title: "Gate blocked", state: "failed", detail: "Sign in required" }
        ]
      })
    ],
    ["FeatureStatusBadge:planned", React.createElement(FeatureStatusBadge, { planned: true, sourcesCount: 0, token: "", loading: false, checks: null, unset: 0 })],
    ["FeatureStatusBadge:signed-out", React.createElement(FeatureStatusBadge, { planned: false, sourcesCount: 1, token: "", loading: false, checks: null, unset: 0 })],
    ["FeatureStatusBadge:error", React.createElement(FeatureStatusBadge, { planned: false, sourcesCount: 1, token: "tok", loading: false, checks: [{ label: "Runs", count: 0, error: "HTTP 500" }], unset: 0 })],
    ["FeatureStatusBadge:ready", React.createElement(FeatureStatusBadge, { planned: false, sourcesCount: 1, token: "tok", loading: false, checks: [{ label: "Runs", count: 3 }], unset: 0 })],
    ["FeatureStatus", React.createElement(FeatureStatus, { name: "Deployments", planned: false, sources: [{ label: "Runs", path: "/api/v1/deployments" }], token: "tok", unset: 1, hasConsole: true, goTo: () => undefined, onSignIn: () => undefined, checks: [{ label: "Runs", count: 3 }, { label: "Clusters", count: 0, error: "HTTP 503" }], loading: false, onReload: () => undefined })],
    ["LiveData:signed-out", React.createElement(LiveData, { sources: [{ label: "Runs", path: "/api/v1/deployments" }], token: "" })],
    ["LiveData:signed-in", React.createElement(LiveData, { sources: [{ label: "Runs", path: "/api/v1/deployments" }], token: "tok" })],
    ["HowTo", React.createElement(HowTo, { tasks: guideFor("deployment-orchestrator"), token: "tok", views: [] })],
    ["MasterDataPage", React.createElement(MasterDataPage)],
    ["ConnectGitHub", React.createElement(ConnectGitHub, { token: "tok", baseUrl: "" })],
    ["ConnectInfra", React.createElement(ConnectInfra, { token: "tok", baseUrl: "" })],
    ["DevTools", React.createElement(DevTools)],
    ["AddRecord:/api/v1/deployments", React.createElement(AddRecord, { path: "/api/v1/deployments", token: "tok", open: true })],
    ["AddRecord:/v1/environments", React.createElement(AddRecord, { path: "/v1/environments", token: "tok", open: true })],
    ["AddRecord:/api/v1/services", React.createElement(AddRecord, { path: "/api/v1/services", token: "tok", open: true })],
    ["PlanFormFields", React.createElement(PlanFormFields, { values: EMPTY_PLAN_FORM, onChange: () => undefined })],
    ["SourcePicker", React.createElement(SourcePicker, { token: "", value: NO_SOURCE, onChange: () => undefined })],
    ["ServicePicker:selected", React.createElement(ServicePicker, { token: "", value: { ...NO_SOURCE, commitSha: "abc12345", dockerfilePath: "Dockerfile" }, onChange: () => undefined })],
    ["StrategyPicker", React.createElement(StrategyPicker, { token: "", baseUrl: "", value: NO_STRATEGY, onChange: () => undefined })],
    ["BuildWorkflowProposalAction", React.createElement(BuildWorkflowProposalAction, { token: "", repositoryId: "r1", baseBranch: "main" })],
    ["PreviewEdgeSettingsForm", React.createElement(PreviewEdgeSettingsForm, { api: envApi, token: "tok" })],
    ["GcpConnectionPanel:empty", React.createElement(GcpConnectionPanel, { connection: null, busy: false, onRefresh: () => undefined, onSave: async () => true })],
    [
      "GcpConnectionPanel:connected",
      React.createElement(GcpConnectionPanel, {
        connection: {
          tenantId: "tenant-1",
          projectId: "proj-1",
          apiBaseUrl: "https://container.googleapis.com",
          credentialRef: "secret-gcp-cred",
          pollIntervalSeconds: 5,
          operationTimeoutSeconds: 300,
          version: 1,
          createdAt: "2026-01-01T00:00:00Z",
          updatedAt: "2026-01-01T00:00:00Z"
        },
        busy: false,
        onRefresh: () => undefined,
        onSave: async () => true
      })
    ],
    [
      "IaCSourceControlPanel",
      React.createElement(IaCSourceControlPanel, {
        connections: [],
        iacRepos: [],
        remoteRepos: [],
        busy: false,
        onVerify: () => undefined,
        onSelectConnection: () => undefined,
        onRegister: async () => true
      })
    ],
    [
      "BuildSettingsPanel",
      React.createElement(BuildSettingsPanel, {
        settings: {
          version: 1,
          guides: [],
          items: [
            {
              key: "registry_prefix",
              title: "Registry prefix",
              group: "registry",
              level: "critical",
              met: false,
              value: "",
              source: "tenant",
              editable: true,
              why: "Stores built images",
              fix: "Set prefix",
              options: [{ value: "ghcr.io/acme", label: "Use ghcr.io/acme" }]
            },
            {
              key: "runner_mode",
              title: "Build runner",
              group: "runner",
              level: "optional",
              met: true,
              value: "local-host",
              source: "platform",
              editable: false,
              why: "Executes container builds",
              fix: "Configure cluster runner",
              readOnlyReason: "Managed by platform administrator"
            }
          ]
        },
        onSave: async () => ""
      })
    ]
  ];

  for (const [name, node] of sharedNodes) {
    assertCleanComponentMarkup(render(node), name);
  }
});

test("BuildProcessPipeline, RunDetails, and RollbackStatus render all stage statuses, logs, and event states cleanly", () => {
  const statuses: readonly PipelineStageStatus[] = ["PASSED", "RUNNING", "QUEUED", "FAILED", "BLOCKED", "SKIPPED", "PENDING"];
  for (const status of statuses) {
    const run = makeSampleRun({
      status: status === "RUNNING" ? "BUILDING" : status === "FAILED" ? "FAILED" : "READY",
      build_mode: status === "QUEUED" ? "ci" : status === "SKIPPED" ? "local" : "server",
      ci_run_id: status === "QUEUED" ? "9988" : undefined,
      ci_run_url: status === "QUEUED" ? "https://github.com/acme/orders/actions/runs/9988" : undefined,
      failure_reason: status === "FAILED" ? "build exited 1" : undefined,
      stages: [
        { stage: "source_fetch", status, duration_ms: 300 },
        { stage: "build", status, message: status === "FAILED" ? "line 1\nerror line" : "ok", duration_ms: 1500 },
        { stage: "image_gate", status: status === "SKIPPED" ? "PASSED" : status, message: status === "SKIPPED" ? "scan skipped" : undefined, duration_ms: 100 },
        { stage: "provision-and-rollout", status, duration_ms: 800 }
      ]
    });
    assertCleanComponentMarkup(render(React.createElement(BuildProcessPipeline, { run })), `BuildProcessPipeline:${status}`);
    assertCleanComponentMarkup(render(React.createElement(RunDetails, { run })), `RunDetails:${status}`);
  }

  const rollbackApi = new AutomatedRollbackHttpAdapter("");
  const baseRollbackProps = {
    api: rollbackApi,
    reload: async () => undefined,
    notify: () => undefined,
    goTo: () => undefined,
    onSignIn: () => undefined
  };
  assertCleanComponentMarkup(render(React.createElement(RollbackStatus, { ...baseRollbackProps, token: "", events: [] })), "RollbackStatus:signed-out");
  assertCleanComponentMarkup(render(React.createElement(RollbackStatus, { ...baseRollbackProps, token: "tok", events: [] })), "RollbackStatus:empty");
  assertCleanComponentMarkup(
    render(
      React.createElement(RollbackStatus, {
        ...baseRollbackProps,
        token: "tok",
        events: [
          {
            publicId: "rb-1",
            serviceName: "orders-api",
            rolloutId: "ro-1",
            abortedSha: "1111111",
            targetSha: "2222222",
            mode: "CANARY_ABORT",
            status: "ROLLED_BACK",
            reason: "ERR_500: elevated error rate",
            revertPrUrl: "https://github.com/acme/orders/pull/12",
            createdAt: "2026-01-01T00:00:00Z",
            version: 1
          }
        ]
      })
    ),
    "RollbackStatus:populated"
  );
});

test("Every portal feature screen component and FeaturePage wrapper renders cleanly", () => {
  const rbacState = new RoleBasedAccessControlState();
  const rbacController = new RoleBasedAccessControlController(rbacState, new RoleBasedAccessControlHttpAdapter(""));

  const catalogState = new ServiceCatalogState();
  const catalogController = new ServiceCatalogController(catalogState, new ServiceCatalogHttpAdapter(""));

  const deployState = new DeploymentOrchestratorState();
  const sampleRun = makeSampleRun();
  deployState.activeRun = sampleRun;
  deployState.runs = [sampleRun];
  const deployController = new DeploymentOrchestratorController(deployState, new DeploymentOrchestratorHttpAdapter(""));

  const baseProps = { token: "tok", baseUrl: "", onSignIn: () => undefined };
  const signedOutProps = { token: "", baseUrl: "", onSignIn: () => undefined };

  const overviewApi = new ClusterOverviewHttpAdapter("", "tok");
  const clusterApi = new ClusterManagementHttpAdapter("", "tok", "cluster-1");
  const dockerApi = new DockerHostHttpAdapter("", "tok");
  const sspApi = new SelfServiceProvisioningHttpAdapter("");

  const sampleCluster: ClusterWire = {
    id: "cluster-1",
    name: "prod-gke",
    displayName: "Prod GKE",
    description: "Primary cluster",
    environment: "production",
    location: "us-central1",
    provider: "GKE",
    serverVersion: "1.30.0",
    platform: "linux/amd64",
    reachable: true,
    status: "HEALTHY",
    labels: { env: "prod" },
    annotations: {},
    version: 1,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-01T00:00:00Z"
  };
  const sampleHost: DockerHostWire = {
    tenantId: "tenant-1",
    id: "host-1",
    name: "build-host-1",
    status: "CONNECTED",
    endpoint: { type: "UNIX_SOCKET", address: "/var/run/docker.sock" },
    labels: { role: "builder" },
    version: 1,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-01T00:00:00Z"
  };
  const okResult = async <T,>(data: T): Promise<{ ok: true; data: T }> => ({ ok: true as const, data });

  const screens: ReadonlyArray<readonly [string, React.ReactElement]> = [
    ["cluster-overview:signed-out", React.createElement(ClusterOverviewView, { ...signedOutProps, repositoryNames: async () => ({}) })],
    ["cluster-overview:signed-in", React.createElement(ClusterOverviewView, { ...baseProps, repositoryNames: async () => ({}) })],
    ["cluster-overview:footprint", React.createElement(FootprintTab, { api: overviewApi, namespace: "prod", namespaces: [], version: 1, focus: { runId: "run-1", service: "orders-api", namespace: "prod" } })],
    ["cluster-overview:docker-settings", React.createElement(DockerSettingsPanel, { api: dockerApi })],
    [
      "deployment-orchestrator:signed-out",
      React.createElement(DeploymentOrchestratorViewComponent, {
        state: deployState,
        controller: deployController,
        token: "",
        sourcePicker: (value, onChange) => React.createElement(SourcePicker, { token: "", value, onChange }),
        strategyPicker: (value, onChange) => React.createElement(StrategyPicker, { token: "", baseUrl: "", value, onChange })
      })
    ],
    [
      "deployment-orchestrator:signed-in",
      React.createElement(DeploymentOrchestratorViewComponent, {
        state: deployState,
        controller: deployController,
        token: "tok",
        sourcePicker: (value, onChange) => React.createElement(SourcePicker, { token: "tok", value, onChange }),
        buildWorkflowAction: (source) => React.createElement(BuildWorkflowProposalAction, { token: "tok", repositoryId: source.repositoryId || "r1", baseBranch: source.ref || "main" }),
        strategyPicker: (value, onChange) => React.createElement(StrategyPicker, { token: "tok", baseUrl: "", value, onChange }),
        onViewInKubernetes: () => undefined,
        rollbackTarget: async () => ({ canRollBack: true, reason: "", current: null, target: null })
      })
    ],
    ["automated-rollback:signed-out", React.createElement(AutomatedRollbackViewComponent, signedOutProps)],
    [
      "automated-rollback:signed-in",
      React.createElement(AutomatedRollbackViewComponent, {
        ...baseProps,
        deployRuns: [{ id: "run-1", label: "orders-api · production" }]
      })
    ],
    ...Object.entries(buildDeliveryInfraConsoles({ ...baseProps, deployRuns: [{ id: "run-1", label: "orders-api · production", workloadId: "orders-api", targetImage: "ghcr.io/acme/orders:1" }] })).map(
      ([k, v]) => [`delivery-infra:${k}`, v as React.ReactElement] as const
    ),
    ...Object.entries(buildSecurityOpsConsoles(baseProps)).map(
      ([k, v]) => [`security-ops:${k}`, v as React.ReactElement] as const
    ),
    ["source-control-integration:signed-out", React.createElement(SourceControlIntegrationViewComponent, signedOutProps)],
    ["source-control-integration:signed-in", React.createElement(SourceControlIntegrationViewComponent, baseProps)],
    ["role-based-access-control", React.createElement(RoleBasedAccessControlViewComponent, { state: rbacState, controller: rbacController })],
    ["service-catalog:signed-out", React.createElement(ServiceCatalogViewComponent, { state: catalogState, controller: catalogController, token: "" })],
    ["service-catalog:signed-in", React.createElement(ServiceCatalogViewComponent, { state: catalogState, controller: catalogController, token: "tok" })]
  ];

  for (const [name, node] of screens) {
    assertCleanComponentMarkup(render(node), name);
  }

  for (const def of FEATURES) {
    for (const tab of ["console", "flow", "history", "settings", "status", "extra"] as const) {
      const pageHtml = render(
        React.createElement(FeaturePage, {
          featureId: def.id,
          crumb: `${def.category} / ${def.name}`,
          title: def.name,
          subtitle: def.summary,
          specs: [],
          console: React.createElement("span", null, `${def.name} console`),
          history: React.createElement(LiveData, { sources: [{ label: def.name, path: "/api/v1/deployments" }], token: "tok" }),
          extraTabs: [{ id: "extra", label: "Overview", content: React.createElement(AddRecord, { path: "/api/v1/deployments", token: "tok", open: true }) }],
          settings: React.createElement(SettingsPanel, { specs: [], live: null, onSave: async () => true }),
          status: React.createElement(StatusTimeline, {
            headline: def.name,
            items: [{ title: "Ready", state: "done", detail: "Active" }]
          }),
          token: "tok",
          onSignIn: () => undefined,
          flowVisible: true,
          tab,
          onTab: () => undefined
        })
      );
      assertCleanComponentMarkup(pageHtml, `FeaturePage:${def.id}:${tab}`);
    }
  }

  const dialogNodes: ReadonlyArray<readonly [string, React.ReactElement]> = [
    ["CreateRecordDialog", React.createElement(CreateRecordDialog, { opened: true, onClose: () => undefined, title: "Create Service", path: "/api/v1/services", token: "tok", onCreated: () => undefined })],
    ["CreateReasonDialog", React.createElement(CreateReasonDialog, { opened: true, onClose: () => undefined, title: "Add Reason", labels: { code: "Code", label: "Label", category: "Category", submit: "Create", cancel: "Cancel" }, token: "tok", existingCodes: [], onCreated: () => undefined })],
    ["DryRunDialog", React.createElement(DryRunDialog, { opened: true, title: "Dry Run", hint: "Verify changes", values: { name: "demo" }, complete: true, check: () => okResult({ kind: "Namespace", name: "demo", created: false, accepted: true, dryRun: true, warnings: [] }), create: () => okResult({ kind: "Namespace", name: "demo", created: true, accepted: true, dryRun: false, warnings: [] }), onClose: () => undefined, onCreated: () => undefined, children: React.createElement(AppTextInput, { label: "Name", value: "demo", onChange: () => undefined }) })],
    ["CreateOverviewNamespaceDialog", React.createElement(CreateOverviewNamespaceDialog, { api: overviewApi, opened: true, onClose: () => undefined, onCreated: () => undefined })],
    ["CreateClaimDialog", React.createElement(CreateClaimDialog, { api: overviewApi, namespaces: ["default", "prod"], defaultNamespace: "default", opened: true, onClose: () => undefined, onCreated: () => undefined })],
    ["SaveDialog", React.createElement(SaveDialog, { opened: true, title: "Save Item", hint: "Hint", complete: true, submit: () => okResult({}), onClose: () => undefined, onDone: () => undefined, children: React.createElement(AppTextInput, { label: "Field", value: "v", onChange: () => undefined }) })],
    ["EditClusterDialog", React.createElement(EditClusterDialog, { api: clusterApi, opened: true, onClose: () => undefined, onDone: () => undefined, current: sampleCluster, etag: "\"1\"" })],
    ["CreateManagedNamespaceDialog", React.createElement(CreateManagedNamespaceDialog, { api: clusterApi, opened: true, onClose: () => undefined, onDone: () => undefined })],
    ["EditNamespaceDialog", React.createElement(EditNamespaceDialog, { opened: true, title: "Edit Namespace", onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["CreateWorkloadDialog", React.createElement(CreateWorkloadDialog, { api: clusterApi, opened: true, onClose: () => undefined, onDone: () => undefined, namespaces: ["default"], defaultNamespace: "default" })],
    ["EditWorkloadDialog", React.createElement(EditWorkloadDialog, { opened: true, onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["ScaleDialog", React.createElement(ScaleDialog, { opened: true, onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["CreateManagedServiceDialog", React.createElement(CreateManagedServiceDialog, { api: clusterApi, opened: true, onClose: () => undefined, onDone: () => undefined, namespaces: ["default"], defaultNamespace: "default" })],
    ["EditServiceDialog", React.createElement(EditServiceDialog, { opened: true, onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["CreateConfigMapDialog", React.createElement(CreateConfigMapDialog, { api: clusterApi, opened: true, onClose: () => undefined, onDone: () => undefined, namespaces: ["default"], defaultNamespace: "default" })],
    ["EditConfigMapDialog", React.createElement(EditConfigMapDialog, { opened: true, onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["SecretDialog", React.createElement(SecretDialog, { api: clusterApi, opened: true, onClose: () => undefined, onDone: () => undefined, namespaces: ["default"], defaultNamespace: "default" })],
    ["ViewerDialog", React.createElement(ViewerDialog, { view: { title: "Inspect", hint: "Details", load: () => okResult({ name: "pod-1" }) }, onClose: () => undefined })],
    ["LogsDialog", React.createElement(LogsDialog, { api: clusterApi, pod: { namespace: "default", podName: "orders-1" }, onClose: () => undefined })],
    ["RegisterClusterDialog", React.createElement(RegisterClusterDialog, { ssp: sspApi, token: "tok", opened: true, onClose: () => undefined, onDone: () => undefined })],
    ["DrainDialog", React.createElement(DrainDialog, { opened: true, onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["RollbackDialog", React.createElement(RollbackDialog, { opened: true, onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["ExecDialog", React.createElement(ExecDialog, { api: clusterApi, pod: { namespace: "default", podName: "orders-1" }, onClose: () => undefined })],
    ["RegisterHostDialog", React.createElement(RegisterHostDialog, { api: dockerApi, opened: true, onClose: () => undefined, onDone: () => undefined })],
    ["EditHostDialog", React.createElement(EditHostDialog, { api: dockerApi, host: sampleHost, opened: true, onClose: () => undefined, onDone: () => undefined })],
    ["ConnectHostDialog", React.createElement(ConnectHostDialog, { opened: true, onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["CreateContainerDialog", React.createElement(CreateContainerDialog, { api: dockerApi, hostId: "host-1", opened: true, onClose: () => undefined, onDone: () => undefined })],
    ["TimeoutDialog", React.createElement(TimeoutDialog, { opened: true, title: "Stop Container", hint: "Graceful timeout", onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["KillDialog", React.createElement(KillDialog, { opened: true, onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["RenameDialog", React.createElement(RenameDialog, { opened: true, current: "web-1", onClose: () => undefined, onDone: () => undefined, submit: () => okResult({}) })],
    ["ContainerLogsDialog", React.createElement(ContainerLogsDialog, { api: dockerApi, hostId: "host-1", container: "web-1", onClose: () => undefined })],
    ["CreateNetworkDialog", React.createElement(CreateNetworkDialog, { api: dockerApi, hostId: "host-1", opened: true, onClose: () => undefined, onDone: () => undefined })],
    ["NetworkAttachDialog:connect", React.createElement(NetworkAttachDialog, { api: dockerApi, hostId: "host-1", network: { id: "net-1", name: "bridge-1" }, mode: "connect", onClose: () => undefined, onDone: () => undefined })],
    ["NetworkAttachDialog:disconnect", React.createElement(NetworkAttachDialog, { api: dockerApi, hostId: "host-1", network: { id: "net-1", name: "bridge-1" }, mode: "disconnect", onClose: () => undefined, onDone: () => undefined })],
    ["CreateVolumeDialog", React.createElement(CreateVolumeDialog, { api: dockerApi, hostId: "host-1", opened: true, onClose: () => undefined, onDone: () => undefined })],
    ["DeleteVolumeDialog", React.createElement(DeleteVolumeDialog, { api: dockerApi, hostId: "host-1", volume: { id: "vol-1", name: "data-1" }, onClose: () => undefined, onDone: () => undefined })],
    ["PullImageDialog", React.createElement(PullImageDialog, { api: dockerApi, hostId: "host-1", opened: true, onClose: () => undefined, onDone: () => undefined, onOutcome: () => undefined })]
  ];

  for (const [name, node] of dialogNodes) {
    const html = render(node);
    assertCleanComponentMarkup(html, `Dialog:${name}`);
    assert.ok(html.includes('role="dialog"'), `Dialog:${name} missing role="dialog"`);
    assert.ok(html.includes("--bg-surface-elevated"), `Dialog:${name} missing highlighted header`);
  }
});

test("Modal and Drawer theme contracts render centered, bordered, highlighted headers", () => {
  const modalHtml = render(
    React.createElement(
      Modal,
      { opened: true, onClose: () => undefined, title: "Confirm action", withinPortal: false },
      React.createElement("div", null, "Body")
    )
  );
  assert.ok(modalHtml.includes("Confirm action"));
  assert.ok(modalHtml.includes("--bg-surface-elevated"));
  assert.ok(modalHtml.includes("font-weight:600"));

  const drawerHtml = render(
    React.createElement(
      Drawer,
      { opened: true, onClose: () => undefined, title: "Inspect details", withinPortal: false },
      React.createElement("div", null, "Drawer body")
    )
  );
  assert.ok(drawerHtml.includes("Inspect details"));
  assert.ok(drawerHtml.includes("--bg-surface-elevated"));
  assert.ok(drawerHtml.includes("font-weight:600"));
});
