"use client";

import { FormPage } from "../../../shared/ui/form-page";
import React, { useEffect, useRef, useState } from "react";
import { Alert, Anchor, Badge, Box, Code, Fieldset, Group, Input, Paper, SimpleGrid, Stack, Table, Tabs, Text, ThemeIcon, VisuallyHidden, Title } from "@mantine/core";
import { IconAlertTriangle, IconExternalLink, IconChevronLeft, IconChevronRight, IconHistory, IconLock, IconRefresh, IconRocket, IconTimeline } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { useBackendList } from "../../../shared/use-backend-list";
import { AppButton } from "../../../shared/ui/action-button";
import { ClusterSelect } from "../../../shared/ui/cluster-select";
import { CreateRecordDialog } from "../../../shared/ui/create-dialog";
import { InfoHint, LabelWithHint } from "../../../shared/ui/info-hint";
import { AppNumberInput, AppSelect } from "../../../shared/ui/inputs";
import { ProblemAlert, NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { CREATE_OPTION_VALUE, withCreateOption } from "../../../shared/utils.create";
import { keyForAttempt } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import { show, tone, word } from "../../../shared/utils.plain";
import { safeHttpUrl } from "../../../shared/utils.url";
import { RepositoryApproval } from "../../identity-integration/index";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { DEPLOYMENT_CREATE_LABELS, DEPLOYMENT_HINTS, DEPLOYMENT_KUBERNETES_LINK, DEPLOYMENT_PIPELINE, DEPLOYMENT_POLLING, DEPLOYMENT_REQUEST_PROBLEMS, DEPLOYMENT_ROLLBACK, DEPLOYMENT_RUN_ACTIONS, DEPLOYMENT_TABS } from "../models/deployment-orchestrator.descriptions";
import { BUILD_MODE_NOTES, BUILD_WORKFLOW_MISSING_CODE, COMMIT_SHA_DISPLAY_LENGTH, DEFAULT_BUILD_MODE, NO_SOURCE, NO_STRATEGY, POLL_MAX_CONSECUTIVE_ERRORS, PREMIUM_BADGE_LABEL, buildModeChoices, buildModeUnavailableReason, buildRequestProblem, buildSourcePayload, canViewInKubernetes, initialBuildMode, isCiDispatchFailure, isPlatformBuild, isTerminalRunStatus, nextPollDelayMs, pollDecision, prefillFromDockerfile, rebuildSourceOf, restartRequest, rollbackReasonError, runPhaseNotice, runDetailEntries, runElapsedMs, formatDurationMs, strategyPayload, type BuildMode, type BuildOptionsWire, type BuildSettingsWire, type DeploymentRunModel, type KubernetesFocusRequest, type RollbackTargetLoader, type RollbackTargetView, type Source, type StrategySelection } from "../models/deployment-orchestrator.model";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";
import { BuildProcessPipeline } from "./build-process-pipeline";
import { OrchestratorSectionCard } from "./orchestrator-panel";
import { RunDetails } from "./run-details";
import { RunRuntime } from "./run-runtime";
import { BuildSettingsPanel } from "./build-settings-panel";
import { AppDeploymentsPanel } from "./app-deployments-panel";
import { PickList, StepHeader } from "./app-deployment-steps";

const DEPLOY_ATTEMPT = "deploy";
const DIGEST_PREVIEW_LENGTH = 19;
type OrchestratorTab = "deploy" | "process" | "history";

interface DeploymentOrchestratorViewProps {
  state: DeploymentOrchestratorState;
  controller: DeploymentOrchestratorController;
  token: string;
  sourcePicker?: (value: Source, onChange: (next: Source) => void) => React.ReactNode;
  buildWorkflowAction?: (source: Source) => React.ReactNode;
  strategyPicker?: (value: StrategySelection, onChange: (next: StrategySelection) => void) => React.ReactNode;
  onViewInKubernetes?: (focus: KubernetesFocusRequest) => void;
  rollbackTarget?: RollbackTargetLoader;
}

export function DeploymentOrchestratorViewComponent({ state, controller, token, sourcePicker, buildWorkflowAction, strategyPicker, onViewInKubernetes, rollbackTarget }: DeploymentOrchestratorViewProps) {
  const serviceList = useBackendList("services", token);
  const environmentList = useBackendList("environments", token);
  const [creating, setCreating] = useState<"service" | "environment" | null>(null);
  const reasonList = useBackendList("reasons", token);
  const [rolling, setRolling] = useState<DeploymentRunModel | null>(null);
  const [rollTarget, setRollTarget] = useState<RollbackTargetView | "unavailable" | null>(null);
  const [rollReason, setRollReason] = useState("");
  const [rollError, setRollError] = useState("");
  const [rollBusy, setRollBusy] = useState(false);
  const [formProblem, setFormProblem] = useState("");
  const [strategy, setStrategy] = useState<StrategySelection>(NO_STRATEGY);
  const [serviceName, setServiceName] = useState("");
  const [environment, setEnvironment] = useState("");
  const [imageRepo, setImageRepo] = useState("");
  const [imageDigest, setImageDigest] = useState("");
  const [port, setPort] = useState<number | "">("");
  // Shown so the target is visible; not sent, because a run has no cluster field and only the platform's own cluster is selectable.
  const [clusterId, setClusterId] = useState("");
  const [source, setSource] = useState<Source>(NO_SOURCE);
  const [buildMode, setBuildMode] = useState<BuildMode>(DEFAULT_BUILD_MODE);
  const [buildOptions, setBuildOptions] = useState<BuildOptionsWire | null>(null);
  useEffect(() => {
    if (!token) return;
    let live = true;
    void controller.fetchBuildOptions(token).then((options) => {
      if (!live || !options) return;
      setBuildOptions(options);
      setBuildMode((current) => (buildModeUnavailableReason(options, current) ? initialBuildMode(options) : current));
    });
    return () => { live = false; };
  }, [controller, token]);
  const [settings, setSettings] = useState<BuildSettingsWire | null>(null);
  useEffect(() => {
    if (!token) return;
    let live = true;
    void controller.fetchSettings(token).then((next) => { if (live && next) setSettings(next); });
    return () => { live = false; };
  }, [controller, token]);
  const saveSettings = async (key: string, value: string): Promise<string> => {
    const res = await controller.saveSettings(key, value, settings?.version ?? 0, token);
    if (res.settings) {
      setSettings(res.settings);
      const options = await controller.fetchBuildOptions(token);
      if (options) setBuildOptions(options);
    }
    return res.error;
  };
  const unavailableReason = buildModeUnavailableReason(buildOptions, buildMode);
  const [formStep, setFormStep] = useState(0);
  // A step opens only when the ones before it are complete.
  const formSteps = [
    ...(sourcePicker ? [{ id: "source", label: "Source & Service", text: "Pick the repository and the code to build.", complete: Boolean(source.repositoryId) }] : []),
    { id: "build", label: "Build & Artifact", text: "Choose how the image is built.", complete: isPlatformBuild(buildMode) ? !unavailableReason : Boolean(imageRepo && imageDigest) },
    { id: "target", label: "Target & Rollout", text: "Choose where it runs and how it is rolled out, then deploy.", complete: false }
  ];
  const reached = Math.min(formSteps.findIndex((v) => !v.complete), formSteps.length - 1);
  const activeStep = Math.min(formStep, reached);
  const current = formSteps[activeStep]!;
  const shownIn = (id: string) => ({ display: current.id === id ? undefined : "none" });
  const pickSource = (next: Source) => {
    if (next.suggestedServiceName !== source.suggestedServiceName || next.detectedPorts !== source.detectedPorts) {
      const fill = prefillFromDockerfile({ serviceName, port }, next);
      if (fill.serviceName !== undefined) setServiceName(fill.serviceName);
      if (fill.port !== undefined) setPort(fill.port);
    }
    setSource(next);
  };
  const tenant = authHeaders(token)["X-Tenant-ID"] ?? "default";
  const [again, setAgain] = useState<DeploymentRunModel | null>(null);
  const [starting, setStarting] = useState(false);
  const [activeTab, setActiveTab] = useState<OrchestratorTab>("deploy");
  const [selectedRunId, setSelectedRunId] = useState<string | null>(null);
  const [live, setLive] = useState<DeploymentRunModel | null>(null);
  const [pollErrors, setPollErrors] = useState(0);
  const [stalled, setStalled] = useState(false);
  const [hidden, setHidden] = useState(() => typeof document !== "undefined" && document.hidden);
  const watchStart = useRef(Date.now());
  const attemptKeys = useRef(new Map<string, string>());
  const activeRun = live ?? state.activeRun;
  const inspectedRun = (selectedRunId ? (live?.id === selectedRunId ? live : state.runs.find((r) => r.id === selectedRunId)) : null) ?? activeRun
    ?? [...state.runs].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))[0];
  const liveTerminal = live ? isTerminalRunStatus(live.status) : false;
  useEffect(() => {
    const onVisibility = () => setHidden(document.hidden);
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);
  const resumePolling = () => {
    watchStart.current = Date.now();
    setPollErrors(0);
    setStalled(false);
  };
  const watchRun = (run: DeploymentRunModel) => {
    resumePolling();
    setLive(run);
    setSelectedRunId(null);
    setActiveTab("process");
  };
  useEffect(() => {
    if (!live || !token) return;
    const decision = pollDecision({ status: live.status, consecutiveErrors: pollErrors, watchedMs: Date.now() - watchStart.current, hidden });
    if (decision === "ceiling") setStalled(true);
    if (decision !== "poll" || stalled) return;
    let cancelled = false;
    const timer = setTimeout(() => {
      void controller.getRun(live.id, tenant, token).then((res) => {
        if (cancelled) return;
        if (res.success) {
          setPollErrors(0);
          setLive(res.data);
        } else {
          setPollErrors((n) => n + 1);
        }
      });
    }, nextPollDelayMs(pollErrors));
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [controller, hidden, live, pollErrors, stalled, tenant, token]);
  useEffect(() => {
    attemptKeys.current.delete(DEPLOY_ATTEMPT);
  }, [serviceName, environment, imageRepo, imageDigest, port, source, buildMode, strategy, tenant]);
  useEffect(() => {
    if (liveTerminal) void controller.fetchRuns(tenant, token);
  }, [controller, liveTerminal, tenant, token]);
  const redeploy = async (run: DeploymentRunModel) => {
    const request = restartRequest(run, state.runs, tenant);
    if (!request) return;
    const attempt = `redeploy:${run.id}`;
    setStarting(true);
    const started = await controller.triggerDeployment(request, token, keyForAttempt(attemptKeys.current, attempt));
    setStarting(false);
    if (started) {
      attemptKeys.current.delete(attempt);
      setAgain(null);
      watchRun(started);
    }
  };
  const canRestart = (run: DeploymentRunModel) => isTerminalRunStatus(run.status) && restartRequest(run, state.runs, tenant) !== null;

  const askRollback = (run: DeploymentRunModel) => {
    setRolling(run);
    setRollTarget(null);
    setRollReason("");
    setRollError("");
    void rollbackTarget?.(run.id).then((t) => setRollTarget(t ?? "unavailable"));
  };
  const closeRollback = () => setRolling(null);
  const submitRollback = async () => {
    if (!rolling) return;
    const problem = rollbackReasonError(rollReason);
    if (problem) {
      setRollError(DEPLOYMENT_ROLLBACK.reasonErrors[problem]);
      return;
    }
    setRollBusy(true);
    const attempt = `rollback:${rolling.id}`;
    const res = await controller.rollbackRun(rolling.id, rollReason.trim(), token, keyForAttempt(attemptKeys.current, attempt));
    setRollBusy(false);
    if (!res.success) {
      setRollError(res.error.message);
      return;
    }
    attemptKeys.current.delete(attempt);
    setRolling(null);
    watchRun(res.data);
    void controller.fetchRuns(tenant, token);
  };

  const handleDeploy = async (e: React.FormEvent) => {
    e.preventDefault();
    const problemKey = buildRequestProblem(source, buildMode);
    setFormProblem(problemKey ? DEPLOYMENT_REQUEST_PROBLEMS[problemKey] : "");
    if (problemKey) return;
    if (unavailableReason) {
      setFormProblem(unavailableReason);
      return;
    }
    const platformBuild = isPlatformBuild(buildMode);
    const run = await controller.triggerDeployment({
      tenant_id: tenant,
      service_name: serviceName,
      namespace: environment,
      environment,
      ...(platformBuild ? {} : { image_repository: imageRepo, image_digest: imageDigest }),
      port: Number(port),
      ...strategyPayload(strategy),
      wait: !platformBuild,
      ...buildSourcePayload(source, buildMode)
    }, token, keyForAttempt(attemptKeys.current, DEPLOY_ATTEMPT));
    if (run) {
      attemptKeys.current.delete(DEPLOY_ATTEMPT);
      watchRun(run);
    }
  };

  const openProcess = (run: DeploymentRunModel) => {
    setSelectedRunId(run.id);
    setActiveTab("process");
  };

  const inspectedElapsed = inspectedRun ? runElapsedMs(inspectedRun) : undefined;
  const inspectedSubtitle = inspectedRun
    ? `${inspectedRun.service_name} · ${word(inspectedRun.environment)} · ${word(inspectedRun.strategy)}${inspectedElapsed !== undefined ? ` · ${formatDurationMs(inspectedElapsed)} total` : ""}`
    : undefined;

  const phase = inspectedRun ? runPhaseNotice(inspectedRun) : null;

  const refreshRunsButton = (
    <AppButton
      compact
      intent="secondary"
      leftSection={<IconRefresh size={13} aria-hidden="true" />}
      disabled={state.isLoading || !token}
      onClick={() => { resumePolling(); void controller.fetchRuns(tenant, token); }}
    >
      Refresh runs
    </AppButton>
  );

  return (
    <Stack gap={UI_SPACE.lg} w="100%">
      {/* Two separate ways to deploy; each keeps its own screens inside it. */}
      <Tabs defaultValue="code" variant="pills" w="100%">
        <Tabs.List aria-label="What you deploy from" mb="sm">
          <Tabs.Tab value="code">{DEPLOYMENT_TABS.fromCode}</Tabs.Tab>
          <Tabs.Tab value="image">{DEPLOYMENT_TABS.fromImage}</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="image" pt={UI_SPACE.lg}>
          <AppDeploymentsPanel controller={controller} token={token} environmentNames={environmentList.options} />
        </Tabs.Panel>
        <Tabs.Panel value="code" pt={UI_SPACE.lg}>
      <Text size="sm" c="dimmed" mb="sm">You have code in a repository. The platform builds the image, then deploys it.</Text>
      <Tabs value={activeTab} onChange={(v) => v && setActiveTab(v as OrchestratorTab)} keepMounted={false} w="100%">
        <Paper withBorder p={0} px={UI_SPACE.lg} radius="lg" bg="var(--bg-surface)">
          <Tabs.List className="portal-tabs-list" aria-label="Deployment orchestrator sections">
            <Tabs.Tab value="deploy" leftSection={<IconRocket size={14} aria-hidden="true" />}>
              {DEPLOYMENT_TABS.deploy}
            </Tabs.Tab>
            <Tabs.Tab
              value="process"
              leftSection={<IconTimeline size={14} aria-hidden="true" />}
              rightSection={inspectedRun ? <Badge size="xs" variant="light" color={tone(inspectedRun.status)}>{word(inspectedRun.status)}</Badge> : undefined}
            >
              {DEPLOYMENT_TABS.process}
            </Tabs.Tab>
            <Tabs.Tab
              value="history"
              leftSection={<IconHistory size={14} aria-hidden="true" />}
              rightSection={<Badge size="xs" variant="light" color={THEME_STATUS_COLOR.neutral} className="tabular-nums">{state.runs.length}</Badge>}
            >
              {DEPLOYMENT_TABS.history}
            </Tabs.Tab>
          </Tabs.List>
        </Paper>

        <Tabs.Panel value="deploy" pt={UI_SPACE.lg}>
          <Stack gap={UI_SPACE.lg} w="100%">
            {!token && (
              <Alert color={THEME_STATUS_COLOR.active} icon={<IconLock size={16} aria-hidden="true" />} title="Sign in required to deploy" role="status">
                Sign in with your platform session from the top bar to load repositories, environments, and trigger deployments.
              </Alert>
            )}

            <OrchestratorSectionCard
              title="Deploy a service"
              subtitle="Configure source revision, build target, and rollout policy for a new deployment."
              icon={<IconRocket size={14} aria-hidden="true" />}
              badge={<InfoHint subject="Deploy a service" text={DEPLOYMENT_HINTS.deployForm} />}
              actions={refreshRunsButton}
            >
              <form onSubmit={handleDeploy}>
                  <Stack gap={UI_SPACE.lg}>
                    <BuildSettingsPanel settings={settings} onSave={saveSettings} />
                    <StepHeader labels={formSteps.map((v) => v.label)} active={activeStep} reached={reached} done={formSteps.map((_, i) => i < activeStep)} onSelect={setFormStep} />
                    <SimpleGrid cols={{ base: 1, md: 2 }} spacing={UI_SPACE.lg}>
                      <Stack gap={UI_SPACE.sm}>
                        <Title order={4}>{current.label}</Title>
                        <Text size="sm" c="dimmed">{current.text}</Text>
                      </Stack>
                      <PickList title="Your deployment" empty="" selected="" rows={[
                        { id: "branch", name: source.ref || "Not chosen", detail: "Branch" },
                        { id: "build", name: word(buildMode), detail: "Build mode" },
                        { id: "service", name: serviceName || "Not chosen", detail: "Service" },
                        { id: "environment", name: environment ? word(environment) : "Not chosen", detail: "Environment" }
                      ]} />
                    </SimpleGrid>
                    {sourcePicker && (
                      <Fieldset legend="Source & Service" style={shownIn("source")}>
                        <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
                          {sourcePicker(source, pickSource)}
                        </SimpleGrid>
                      </Fieldset>
                    )}

                    <Fieldset legend="Build & Artifact" style={shownIn("build")}>
                      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
                        <AppSelect
                          label={
                            <Group component="span" gap={6} wrap="nowrap" style={{ display: "inline-flex", alignItems: "center" }}>
                              <LabelWithHint label="Build mode" hint={DEPLOYMENT_HINTS.buildMode} />
                              {buildMode === "ci" && <Badge size="xs" variant="light" color={THEME_STATUS_COLOR.active}>{PREMIUM_BADGE_LABEL}</Badge>}
                            </Group>
                          }
                          description={unavailableReason || BUILD_MODE_NOTES[buildMode]}
                          data={buildModeChoices(buildOptions)}
                          value={buildMode}
                          onChange={(v) => setBuildMode((v as BuildMode | null) ?? DEFAULT_BUILD_MODE)}
                          allowDeselect={false}
                        />
                        {!isPlatformBuild(buildMode) && (
                          <>
                            <RefInput copyable label={<LabelWithHint label="Image repository" hint={DEPLOYMENT_HINTS.imageRepository} />} description="Container registry repository hosting the build" value={imageRepo} onChange={(e) => setImageRepo(e.currentTarget.value)} required />
                            <RefInput copyable label={<LabelWithHint label="Image digest" hint={DEPLOYMENT_HINTS.imageDigest} />} description="Immutable SHA-256 digest of the container image" value={imageDigest} onChange={(e) => setImageDigest(e.currentTarget.value)} required />
                          </>
                        )}
                      </SimpleGrid>
                    </Fieldset>

                    <Fieldset legend="Target & Rollout" style={shownIn("target")}>
                      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
                        <AppSelect searchable clearable label={<LabelWithHint label="Service" hint={DEPLOYMENT_HINTS.service} />} description="Registered service receiving the new deployment" data={withCreateOption(serviceList.options, DEPLOYMENT_CREATE_LABELS.service)} emptyMessage={serviceList.error || DEPLOYMENT_CREATE_LABELS.noServices} value={serviceName || null} onChange={(v) => (v === CREATE_OPTION_VALUE ? setCreating("service") : setServiceName(v ?? ""))} required />
                        <AppSelect searchable label={<LabelWithHint label="Environment" hint={DEPLOYMENT_HINTS.environment} />} description="Target deployment environment and namespace" data={withCreateOption(environmentList.options.map((o) => ({ value: o.value, label: word(o.label) })), DEPLOYMENT_CREATE_LABELS.environment)} emptyMessage={environmentList.error || DEPLOYMENT_CREATE_LABELS.noEnvironments} value={environment || null} onChange={(v) => (v === CREATE_OPTION_VALUE ? setCreating("environment") : setEnvironment(v ?? ""))} allowDeselect={false} required />
                        <AppNumberInput showStepper label={<LabelWithHint label="Port" hint={DEPLOYMENT_HINTS.port} />} description="Primary container port exposed by the service" min={1} max={65535} allowDecimal={false} value={port} onChange={(v) => setPort(v === "" ? "" : Number(v))} required />
                        <ClusterSelect value={clusterId} onChange={setClusterId} />
                        {strategyPicker?.(strategy, setStrategy)}
                        {strategy.replicas !== undefined && (
                          <Input.Wrapper
                            label={<LabelWithHint label="Replicas" hint={DEPLOYMENT_HINTS.replicas} />}
                            description="Set by the selected strategy plan (read-only)"
                          >
                            <Input
                              component="div"
                              aria-readonly="true"
                              className="tabular-nums"
                              style={{ display: "flex", alignItems: "center", backgroundColor: "var(--bg-input-disabled)", cursor: "default" }}
                            >
                              {strategy.replicas}
                            </Input>
                          </Input.Wrapper>
                        )}
                      </SimpleGrid>
                    </Fieldset>

                    <Group justify="space-between" align="center" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                      <Text size="xs" c="dimmed">
                        {!token ? "Sign in to deploy." : `${BUILD_MODE_NOTES[buildMode]} Local (idp CLI): ${BUILD_MODE_NOTES.local}`}
                      </Text>
                      <Group gap={UI_SPACE.sm}>
                      <AppButton intent="secondary" disabled={activeStep === 0} leftSection={<IconChevronLeft size={14} aria-hidden="true" />} onClick={() => setFormStep(activeStep - 1)}>Previous</AppButton>
                      {current.id !== "target" ? (
                        <AppButton key="next" disabled={!current.complete} rightSection={<IconChevronRight size={14} aria-hidden="true" />} onClick={() => setFormStep(activeStep + 1)}>Next step</AppButton>
                      ) : (
                      <AppButton
                        key="deploy"
                        type="submit"
                        leftSection={<IconRocket size={14} aria-hidden="true" />}
                        lifecycle={state.isLoading ? "loading" : state.hasError ? "error" : "idle"}
                        loadingText="Deploying…"
                        disabled={!token}
                      >
                        Deploy service
                      </AppButton>
                      )}
                      </Group>
                    </Group>
                  </Stack>
                </form>
            </OrchestratorSectionCard>

            {source.repositoryId && serviceName && environment && (
              <RepositoryApproval token={token} serviceName={serviceName} environment={environment} repositoryId={source.repositoryId} />
            )}

            {state.hasError && state.errorMessage && (
              <ProblemAlert
                problem={{
                  detail: state.errorMessage,
                  ...(state.errorCode ? { code: state.errorCode } : {})
                }}
              />
            )}
            {formProblem && (
              <NoticeAlert notice={{ ok: false, text: formProblem }} onClose={() => setFormProblem("")} />
            )}
            {((state.hasError && state.errorCode === BUILD_WORKFLOW_MISSING_CODE) || (activeRun && isCiDispatchFailure(activeRun))) && (activeRun?.repository_id ?? source.repositoryId) && buildWorkflowAction?.({ ...source, repositoryId: activeRun?.repository_id ?? source.repositoryId, ref: activeRun?.ref ?? source.ref })}

            {activeRun && (
              <Paper withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)" w="100%">
                <Group justify="space-between" align="center" wrap="wrap" gap={UI_SPACE.sm}>
                  <Group gap={UI_SPACE.sm} wrap="wrap" align="center">
                    <Text size="sm" fw={600}>Active run</Text>
                    <Code className="tabular-nums">{activeRun.id}</Code>
                    <Badge size="xs" variant="light" color={tone(activeRun.status)}>{word(activeRun.status)}</Badge>
                    <Text size="xs" c="dimmed">{activeRun.service_name} · {word(activeRun.environment)}</Text>
                  </Group>
                  <AppButton compact intent="secondary" onClick={() => { setSelectedRunId(null); setActiveTab("process"); }}>
                    {DEPLOYMENT_PIPELINE.viewProcess}
                  </AppButton>
                </Group>
              </Paper>
            )}
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="process" pt={UI_SPACE.lg}>
          <Stack gap={UI_SPACE.lg} w="100%">
            {live && !liveTerminal && pollErrors >= POLL_MAX_CONSECUTIVE_ERRORS && (
              <Alert color={THEME_STATUS_COLOR.pending} icon={<IconAlertTriangle size={16} aria-hidden="true" />} role="status">
                Live updates paused after repeated errors. Use Refresh runs to check the latest status.
              </Alert>
            )}
            {live && !liveTerminal && stalled && (
              <Alert color={THEME_STATUS_COLOR.pending} icon={<IconAlertTriangle size={16} aria-hidden="true" />} role="status">
                <Group justify="space-between" align="center" gap={UI_SPACE.sm} wrap="wrap">
                  <Text size="sm">{DEPLOYMENT_POLLING.stalled}</Text>
                  <AppButton compact intent="secondary" onClick={resumePolling}>{DEPLOYMENT_POLLING.resume}</AppButton>
                </Group>
              </Alert>
            )}
            {inspectedRun && isCiDispatchFailure(inspectedRun) && (inspectedRun.repository_id ?? source.repositoryId) && buildWorkflowAction?.({ ...source, repositoryId: inspectedRun.repository_id ?? source.repositoryId, ref: inspectedRun.ref ?? source.ref })}

            {inspectedRun?.status === "FAILED" && inspectedRun.repository_id && (
              <RepositoryApproval token={token} serviceName={inspectedRun.service_name} environment={inspectedRun.environment} repositoryId={inspectedRun.repository_id} onApproved={() => setActiveTab("deploy")} />
            )}

            {inspectedRun ? (
              <Stack gap={UI_SPACE.lg} w="100%">
                <OrchestratorSectionCard
                  title={activeRun && inspectedRun.id === activeRun.id ? "Active run" : "Selected run"}
                  subtitle={inspectedSubtitle}
                  icon={<IconTimeline size={14} aria-hidden="true" />}
                  badge={
                    <>
                      <Code className="tabular-nums">{inspectedRun.id}</Code>
                      <Badge size="xs" variant="light" color={tone(inspectedRun.status)}>{word(inspectedRun.status)}</Badge>
                      <InfoHint subject="Active run" text={DEPLOYMENT_HINTS.activeRun} />
                    </>
                  }
                  actions={
                    <Group gap={UI_SPACE.sm} wrap="wrap">
                      {onViewInKubernetes && canViewInKubernetes(inspectedRun) && (
                        <Group gap={2} wrap="nowrap">
                          <AppButton compact intent="secondary" onClick={() => onViewInKubernetes({ runId: inspectedRun.id })}>
                            {DEPLOYMENT_KUBERNETES_LINK.label}
                          </AppButton>
                          <InfoHint subject={DEPLOYMENT_KUBERNETES_LINK.label} text={DEPLOYMENT_KUBERNETES_LINK.hint} />
                        </Group>
                      )}
                      {activeRun && inspectedRun.id !== activeRun.id && (
                        <AppButton compact intent="secondary" onClick={() => setSelectedRunId(null)}>
                          {DEPLOYMENT_PIPELINE.showActiveRun}
                        </AppButton>
                      )}
                      {canRestart(inspectedRun) && (
                        <AppButton compact intent="primary" disabled={state.isLoading} onClick={() => setAgain(inspectedRun)}>
                          {DEPLOYMENT_RUN_ACTIONS.deployAgain}
                        </AppButton>
                      )}
                      {inspectedRun.status === "READY" && (
                        <AppButton compact intent="secondary" disabled={state.isLoading} onClick={() => setAgain(inspectedRun)}>
                          {DEPLOYMENT_RUN_ACTIONS.edit}
                        </AppButton>
                      )}
                      {refreshRunsButton}
                      {inspectedRun.endpoint_url && (
                        safeHttpUrl(inspectedRun.endpoint_url)
                          ? (
                            <Anchor size="xs" href={safeHttpUrl(inspectedRun.endpoint_url) ?? undefined} target="_blank" rel="noreferrer" style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
                              {inspectedRun.endpoint_url}
                              <IconExternalLink size={12} aria-hidden="true" />
                              <VisuallyHidden> (opens in a new tab)</VisuallyHidden>
                            </Anchor>
                          )
                          : <Text size="xs" ff="monospace">{inspectedRun.endpoint_url}</Text>
                      )}
                    </Group>
                  }
                >
                  {phase && (
                    <Alert role="status" color={phase.failed ? THEME_STATUS_COLOR.warn : THEME_STATUS_COLOR.active}>{phase.text}</Alert>
                  )}
                  <BuildProcessPipeline run={inspectedRun} />
                  <RunDetails run={inspectedRun} guides={settings?.guides} />
                  <RunRuntime key={inspectedRun.id} run={inspectedRun} controller={controller} token={token} />
                </OrchestratorSectionCard>
              </Stack>
            ) : (
              <Paper withBorder p={UI_SPACE.lg} radius="lg" bg="var(--bg-surface)" w="100%">
                <Stack gap={UI_SPACE.sm} align="flex-start">
                  <Group gap={UI_SPACE.sm} wrap="nowrap">
                    <ThemeIcon size={36} radius="xl" variant="light" color={THEME_STATUS_COLOR.active}>
                      <IconTimeline size={18} aria-hidden="true" />
                    </ThemeIcon>
                    <Box>
                      <Text fw={600} size="sm">{DEPLOYMENT_PIPELINE.emptyTitle}</Text>
                      <Text size="sm" c="dimmed">{DEPLOYMENT_PIPELINE.emptyDetail}</Text>
                    </Box>
                  </Group>
                  <Group gap={UI_SPACE.sm} wrap="wrap" pt={4}>
                    <AppButton compact intent="primary" onClick={() => setActiveTab("deploy")}>{DEPLOYMENT_PIPELINE.goToDeploy}</AppButton>
                    {state.runs.length > 0 && (
                      <AppButton compact intent="secondary" onClick={() => setActiveTab("history")}>{DEPLOYMENT_PIPELINE.goToHistory}</AppButton>
                    )}
                  </Group>
                </Stack>
              </Paper>
            )}
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="history" pt={UI_SPACE.lg}>
          <OrchestratorSectionCard
            title="Recent runs"
            subtitle="Audit log of deployment executions, source revisions, and rollback actions."
            icon={<IconHistory size={14} aria-hidden="true" />}
            count={state.runs.length}
            badge={<InfoHint subject="Recent runs" text={DEPLOYMENT_HINTS.recentRuns} />}
            actions={refreshRunsButton}
            paddedBody={state.runs.length === 0}
          >
            {state.runs.length === 0 ? (
              <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No deployment runs recorded yet.</Alert>
            ) : (
              <Table.ScrollContainer minWidth={720}>
                <Table>
                  <Table.Thead>
                    <Table.Tr>
                      <Table.Th>Service</Table.Th>
                      <Table.Th>Environment</Table.Th>
                      <Table.Th>Status</Table.Th>
                      <Table.Th>Source and build</Table.Th>
                      <Table.Th>Run</Table.Th>
                      <Table.Th ta="right">Actions</Table.Th>
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody>
                    {state.runs.map((run) => (
                      <Table.Tr key={run.id}>
                        <Table.Td>
                          <Text size="sm" fw={600}>{run.service_name}</Text>
                          <Text size="xs" c="dimmed">{word(run.strategy)} · :{run.port}</Text>
                        </Table.Td>
                        <Table.Td>
                          <Badge size="xs" variant="outline" color={THEME_STATUS_COLOR.neutral}>{word(run.environment)}</Badge>
                        </Table.Td>
                        <Table.Td>
                          <Badge size="xs" variant="light" color={tone(run.status)}>{word(run.status)}</Badge>
                        </Table.Td>
                        <Table.Td>
                          <Stack gap={2}>
                            {runDetailEntries(run).filter(([label]) => ["Repository", "Branch", "Commit", "Dockerfile", "Build mode"].includes(label)).map(([label, value]) => (
                              <Text key={label} size="xs" className="tabular-nums">
                                <Text span c="dimmed">{label}: </Text>{value}
                              </Text>
                            ))}
                          </Stack>
                        </Table.Td>
                        <Table.Td>
                          <Stack gap={2}>
                            <Code className="tabular-nums">{run.id}</Code>
                            <Text size="xs" c="dimmed" className="tabular-nums">{show(run.created_at, "created_at")}</Text>
                          </Stack>
                        </Table.Td>
                        <Table.Td ta="right">
                          <Group justify="flex-end" gap={UI_SPACE.sm} wrap="wrap">
                            <AppButton compact intent="subtle" aria-label={`${DEPLOYMENT_PIPELINE.viewProcess} for run ${run.id}`} onClick={() => openProcess(run)}>
                              {DEPLOYMENT_PIPELINE.viewProcess}
                            </AppButton>
                            {onViewInKubernetes && canViewInKubernetes(run) && (
                              <Group gap={2} wrap="nowrap">
                                <AppButton compact intent="secondary" aria-label={`${DEPLOYMENT_KUBERNETES_LINK.label}, run ${run.id}`} onClick={() => onViewInKubernetes({ runId: run.id })}>
                                  {DEPLOYMENT_KUBERNETES_LINK.label}
                                </AppButton>
                                <InfoHint subject={DEPLOYMENT_KUBERNETES_LINK.label} text={DEPLOYMENT_KUBERNETES_LINK.hint} />
                              </Group>
                            )}
                            {rollbackTarget && run.status === "READY" && (
                              <Group gap={2} wrap="nowrap">
                                <AppButton compact intent="danger" disabled={state.isLoading} onClick={() => askRollback(run)}>
                                  {DEPLOYMENT_ROLLBACK.action}
                                </AppButton>
                                <InfoHint subject={DEPLOYMENT_ROLLBACK.action} text={DEPLOYMENT_ROLLBACK.hint} />
                              </Group>
                            )}
                            {canRestart(run) && (
                              <AppButton compact intent="secondary" disabled={state.isLoading} onClick={() => setAgain(run)}>
                                {DEPLOYMENT_RUN_ACTIONS.deployAgain}
                              </AppButton>
                            )}
                          </Group>
                        </Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
            )}
          </OrchestratorSectionCard>
        </Tabs.Panel>
      </Tabs>
        </Tabs.Panel>
      </Tabs>


      <CreateRecordDialog
        opened={creating === "service"}
        onClose={() => setCreating(null)}
        title={DEPLOYMENT_CREATE_LABELS.serviceTitle}
        path="/api/v1/services"
        token={token}
        onCreated={(created) => {
          const name = String(created["name"] ?? "");
          if (!name) return;
          void serviceList.reload();
          setServiceName(name);
        }}
      />
      <CreateRecordDialog
        opened={creating === "environment"}
        onClose={() => setCreating(null)}
        title={DEPLOYMENT_CREATE_LABELS.environmentTitle}
        path="/v1/environments"
        token={token}
        onCreated={(created) => {
          void environmentList.reload();
          const type = String(created["type_ref"] ?? "");
          if (type) setEnvironment(type);
        }}
      />

      <FormPage opened={Boolean(rolling)} onClose={closeRollback} title={DEPLOYMENT_ROLLBACK.title} centered size="lg" trapFocus closeOnEscape>
        {rolling && (
          <Stack gap={UI_SPACE.lg}>
            {rollTarget === null && <Text size="sm" c="dimmed" role="status">{DEPLOYMENT_ROLLBACK.noTarget}</Text>}
            {rollTarget === "unavailable" && (
              <Alert color={THEME_STATUS_COLOR.pending} icon={<IconAlertTriangle size={16} aria-hidden="true" />} role="status">
                {DEPLOYMENT_ROLLBACK.unavailable}
              </Alert>
            )}
            {rollTarget && rollTarget !== "unavailable" && (
              <Stack gap={UI_SPACE.sm}>
                {!rollTarget.canRollBack && (
                  <NoticeAlert notice={{ ok: false, text: rollTarget.reason || DEPLOYMENT_ROLLBACK.unavailable }} />
                )}
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.sm} verticalSpacing={UI_SPACE.sm}>
                  {([[DEPLOYMENT_ROLLBACK.currentLabel, rollTarget.current], [DEPLOYMENT_ROLLBACK.targetLabel, rollTarget.target]] as const).map(([title, r]) => r && (
                    <Paper key={title} withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface-elevated)" h="100%">
                      <Stack gap={4}>
                        <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.04em" }}>{title}</Text>
                        <Text size="xs" ff="monospace" className="tabular-nums" style={{ overflowWrap: "anywhere" }}>{r.imageRepository}@{r.imageDigest}</Text>
                        <Text size="xs" ff="monospace" c="dimmed" className="tabular-nums">{r.commitSha.slice(0, COMMIT_SHA_DISPLAY_LENGTH)} · {r.ref}</Text>
                      </Stack>
                    </Paper>
                  ))}
                </SimpleGrid>
              </Stack>
            )}
            <AppSelect
              required
              searchable
              label={<LabelWithHint label={DEPLOYMENT_ROLLBACK.reasonLabel} hint={DEPLOYMENT_ROLLBACK.reasonHint} />}
              placeholder={DEPLOYMENT_ROLLBACK.reasonPlaceholder}
              data={reasonList.options.map((o) => ({ value: o.label, label: o.label }))}
              emptyMessage={reasonList.error || DEPLOYMENT_CREATE_LABELS.noReasons}
              value={rollReason || null}
              onChange={(v) => { attemptKeys.current.delete(`rollback:${rolling.id}`); setRollReason(v ?? ""); setRollError(""); }}
            />
            {rollError && (
              <NoticeAlert notice={{ ok: false, text: rollError }} onClose={() => setRollError("")} />
            )}
            <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" onClick={closeRollback}>{DEPLOYMENT_ROLLBACK.cancel}</AppButton>
              <AppButton
                intent="danger"
                loading={rollBusy}
                disabled={rollTarget === null || (rollTarget !== "unavailable" && !rollTarget.canRollBack)}
                onClick={() => void submitRollback()}
              >
                {DEPLOYMENT_ROLLBACK.confirm}
              </AppButton>
            </Group>
          </Stack>
        )}
      </FormPage>

      <FormPage opened={Boolean(again)} onClose={() => setAgain(null)} title={DEPLOYMENT_RUN_ACTIONS.deployAgainTitle} centered trapFocus closeOnEscape>
        {again && (
          <Stack gap={UI_SPACE.lg}>
            <Paper withBorder radius="md" p={UI_SPACE.sm} bg="var(--bg-surface-elevated)">
              <Text size="sm">
                Start <Text span fw={600}>{again.service_name}</Text> in <Text span fw={600}>{word(again.environment)}</Text>?{" "}
                {rebuildSourceOf(again, state.runs) ? DEPLOYMENT_RUN_ACTIONS.rebuildConfirm : DEPLOYMENT_RUN_ACTIONS.deployAgainConfirm}
                {!rebuildSourceOf(again, state.runs) && <> <Code className="tabular-nums">{again.image_digest.slice(0, DIGEST_PREVIEW_LENGTH)}</Code></>}
              </Text>
            </Paper>
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              {(["port", "replicas"] as const).map((field) => (
                <AppNumberInput
                  key={field}
                  label={word(field)}
                  min={1}
                  allowDecimal={false}
                  value={again[field]}
                  onChange={(v) => { attemptKeys.current.delete(`redeploy:${again.id}`); setAgain({ ...again, [field]: Number(v) }); }}
                />
              ))}
            </SimpleGrid>
            {state.hasError && state.errorMessage && <ProblemAlert problem={{ detail: state.errorMessage, ...(state.errorCode ? { code: state.errorCode } : {}) }} />}
            <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" onClick={() => setAgain(null)}>Cancel</AppButton>
              <AppButton intent="primary" disabled={starting} loading={starting} onClick={() => void redeploy(again)}>{DEPLOYMENT_RUN_ACTIONS.deployAgain}</AppButton>
            </Group>
          </Stack>
        )}
      </FormPage>
    </Stack>
  );
}
