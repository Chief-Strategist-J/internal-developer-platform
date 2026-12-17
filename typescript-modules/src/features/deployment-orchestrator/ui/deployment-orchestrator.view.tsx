"use client";

import React, { useEffect, useRef, useState } from "react";
import { Alert, Anchor, Badge, Code, Group, Modal, Paper, SimpleGrid, Stack, Table, Tabs, Text } from "@mantine/core";
import { useBackendList } from "../../../shared/use-backend-list";
import { AppButton } from "../../../shared/ui/action-button";
import { CreateRecordDialog } from "../../../shared/ui/create-dialog";
import { InfoHint, LabelWithHint } from "../../../shared/ui/info-hint";
import { AppNumberInput, AppSelect } from "../../../shared/ui/inputs";
import { CREATE_OPTION_VALUE, withCreateOption } from "../../../shared/utils.create";
import { DEPLOYMENT_CREATE_LABELS, DEPLOYMENT_HINTS, DEPLOYMENT_KUBERNETES_LINK, DEPLOYMENT_PIPELINE, DEPLOYMENT_POLLING, DEPLOYMENT_REQUEST_PROBLEMS, DEPLOYMENT_ROLLBACK, DEPLOYMENT_RUN_ACTIONS, DEPLOYMENT_TABS } from "../models/deployment-orchestrator.descriptions";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { keyForAttempt } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import { safeHttpUrl } from "../../../shared/utils.url";
import { tone, word } from "../../../shared/utils.plain";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { BUILD_MODE_NOTES, NO_STRATEGY, strategyPayload, type StrategySelection,BUILD_MODE_OPTIONS, BUILD_WORKFLOW_MISSING_CODE, DEFAULT_BUILD_MODE, NO_SOURCE, POLL_MAX_CONSECUTIVE_ERRORS, PREMIUM_BADGE_LABEL, buildRequestProblem, buildSourcePayload, canViewInKubernetes, COMMIT_SHA_DISPLAY_LENGTH, rollbackReasonError, type KubernetesFocusRequest, type RollbackTargetLoader, type RollbackTargetView, isCiDispatchFailure, isPlatformBuild, isTerminalRunStatus, nextPollDelayMs, pollDecision, prefillFromDockerfile, runDetailEntries, type BuildMode, type DeploymentRunModel, type Source } from "../models/deployment-orchestrator.model";
import { BuildProcessPipeline } from "./build-process-pipeline";
import { RunDetails } from "./run-details";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";

const DEPLOY_ATTEMPT = "deploy";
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
  const [source, setSource] = useState<Source>(NO_SOURCE);
  const [buildMode, setBuildMode] = useState<BuildMode>(DEFAULT_BUILD_MODE);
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
  const [activeTab, setActiveTab] = useState<OrchestratorTab>("deploy");
  const [selectedRunId, setSelectedRunId] = useState<string | null>(null);
  const [live, setLive] = useState<DeploymentRunModel | null>(null);
  const [pollErrors, setPollErrors] = useState(0);
  const [stalled, setStalled] = useState(false);
  const [hidden, setHidden] = useState(() => typeof document !== "undefined" && document.hidden);
  const watchStart = useRef(Date.now());
  const attemptKeys = useRef(new Map<string, string>());
  const activeRun = live ?? state.activeRun;
  const inspectedRun = (selectedRunId ? (live?.id === selectedRunId ? live : state.runs.find((r) => r.id === selectedRunId)) : null) ?? activeRun;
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
    setAgain(null);
    setLive(null);
    const attempt = `redeploy:${run.id}`;
    const started = await controller.triggerDeployment({
      tenant_id: tenant, service_name: run.service_name, namespace: run.namespace, environment: run.environment,
      image_repository: run.image_repository, image_digest: run.image_digest, port: run.port, replicas: run.replicas,
      strategy: run.strategy, ...(run.strategy_id ? { strategy_id: run.strategy_id } : {}), wait: true
    }, token, keyForAttempt(attemptKeys.current, attempt));
    if (started) {
      attemptKeys.current.delete(attempt);
      watchRun(started);
    }
  };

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

  return (
    <Stack gap={16} w="100%">
      <Tabs value={activeTab} onChange={(v) => v && setActiveTab(v as OrchestratorTab)} keepMounted={false} w="100%">
        <Tabs.List className="portal-tabs-list" aria-label="Deployment orchestrator sections">
          <Tabs.Tab value="deploy">{DEPLOYMENT_TABS.deploy}</Tabs.Tab>
          <Tabs.Tab
            value="process"
            rightSection={inspectedRun ? <Badge size="xs" variant="light" color={tone(inspectedRun.status)}>{word(inspectedRun.status)}</Badge> : undefined}
          >
            {DEPLOYMENT_TABS.process}
          </Tabs.Tab>
          <Tabs.Tab
            value="history"
            rightSection={<Badge size="xs" variant="light" color="gray" className="tabular-nums">{state.runs.length}</Badge>}
          >
            {DEPLOYMENT_TABS.history}
          </Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="deploy" pt={16}>
          <Stack gap={16} w="100%">
            <Paper withBorder p={16} w="100%">
              <Stack gap={8}>
                <SectionHeader
                  title="Deploy a service"
                  badge={<InfoHint subject="Deploy a service" text={DEPLOYMENT_HINTS.deployForm} />}
                  actions={
                    <AppButton compact intent="secondary" disabled={state.isLoading || !token} onClick={() => { resumePolling(); void controller.fetchRuns(tenant, token); }}>
                      Refresh runs
                    </AppButton>
                  }
                />
                <form onSubmit={handleDeploy}>
                  <Stack gap={8}>
                    <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={8} verticalSpacing={8}>
                      {sourcePicker?.(source, pickSource)}
                      <Stack gap={4}>
                        <AppSelect label={<LabelWithHint label="Build mode" hint={DEPLOYMENT_HINTS.buildMode} />} description={`${BUILD_MODE_NOTES[buildMode]} Local (idp CLI): ${BUILD_MODE_NOTES.local}`} data={BUILD_MODE_OPTIONS.map((o) => ({ ...o }))} value={buildMode} onChange={(v) => setBuildMode((v as BuildMode | null) ?? DEFAULT_BUILD_MODE)} allowDeselect={false} />
                        {buildMode === "ci" && <Badge size="xs" variant="filled" w="fit-content">{PREMIUM_BADGE_LABEL}</Badge>}
                      </Stack>
                      <AppSelect searchable clearable label={<LabelWithHint label="Service" hint={DEPLOYMENT_HINTS.service} />} description="Registered service receiving the new deployment" data={withCreateOption(serviceList.options, DEPLOYMENT_CREATE_LABELS.service)} emptyMessage={serviceList.error || DEPLOYMENT_CREATE_LABELS.noServices} value={serviceName || null} onChange={(v) => (v === CREATE_OPTION_VALUE ? setCreating("service") : setServiceName(v ?? ""))} required />
                      <AppSelect searchable label={<LabelWithHint label="Environment" hint={DEPLOYMENT_HINTS.environment} />} description="Target deployment environment and namespace" data={withCreateOption(environmentList.options.map((o) => ({ value: o.value, label: word(o.label) })), DEPLOYMENT_CREATE_LABELS.environment)} emptyMessage={environmentList.error || DEPLOYMENT_CREATE_LABELS.noEnvironments} value={environment || null} onChange={(v) => (v === CREATE_OPTION_VALUE ? setCreating("environment") : setEnvironment(v ?? ""))} allowDeselect={false} required />
                      {strategyPicker?.(strategy, setStrategy)}
                      {strategy.replicas !== undefined && (
                        <Stack gap={0}>
                          <Text size="sm" fw={500}><LabelWithHint label="Replicas" hint={DEPLOYMENT_HINTS.replicas} /></Text>
                          <Text size="sm">{strategy.replicas} (set by the strategy plan, read-only)</Text>
                        </Stack>
                      )}
                      {!isPlatformBuild(buildMode) && (
                        <>
                          <RefInput copyable label={<LabelWithHint label="Image repository" hint={DEPLOYMENT_HINTS.imageRepository} />} description="Container registry repository hosting the build" value={imageRepo} onChange={(e) => setImageRepo(e.currentTarget.value)} required />
                          <RefInput copyable label={<LabelWithHint label="Image digest" hint={DEPLOYMENT_HINTS.imageDigest} />} description="Immutable SHA-256 digest of the container image" value={imageDigest} onChange={(e) => setImageDigest(e.currentTarget.value)} required />
                        </>
                      )}
                      <AppNumberInput showStepper label={<LabelWithHint label="Port" hint={DEPLOYMENT_HINTS.port} />} description="Primary container port exposed by the service" min={1} max={65535} allowDecimal={false} value={port} onChange={(v) => setPort(v === "" ? "" : Number(v))} required />
                    </SimpleGrid>
                    <Group justify="flex-end" align="center" wrap="wrap" gap={8}>
                      {!token && <Text size="sm" c="dimmed">Sign in to deploy.</Text>}
                      <AppButton type="submit" lifecycle={state.isLoading ? "loading" : state.hasError ? "error" : "idle"} loadingText="Deploying…" disabled={!token}>Deploy service</AppButton>
                    </Group>
                  </Stack>
                </form>
              </Stack>
            </Paper>

            {state.hasError && state.errorMessage && (
              <ProblemAlert
                p={8}
                problem={{
                  detail: state.errorMessage,
                  ...(state.errorCode ? { code: state.errorCode } : {})
                }}
              />
            )}
            {formProblem && <Alert p={8} color="red" role="alert">{formProblem}</Alert>}
            {((state.hasError && state.errorCode === BUILD_WORKFLOW_MISSING_CODE) || (activeRun && isCiDispatchFailure(activeRun))) && (activeRun?.repository_id ?? source.repositoryId) && buildWorkflowAction?.({ ...source, repositoryId: activeRun?.repository_id ?? source.repositoryId, ref: activeRun?.ref ?? source.ref })}
            {activeRun && (
              <Paper withBorder p={12} w="100%">
                <Group justify="space-between" align="center" wrap="wrap" gap={8}>
                  <Group gap={8} wrap="wrap">
                    <Text size="sm" fw={500}>Active run</Text>
                    <Code className="tabular-nums">{activeRun.id}</Code>
                    <Badge size="xs" variant="light" color={tone(activeRun.status)}>{word(activeRun.status)}</Badge>
                  </Group>
                  <AppButton compact intent="secondary" onClick={() => { setSelectedRunId(null); setActiveTab("process"); }}>
                    {DEPLOYMENT_PIPELINE.viewProcess}
                  </AppButton>
                </Group>
              </Paper>
            )}
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="process" pt={16}>
          <Stack gap={16} w="100%">
            {live && !liveTerminal && pollErrors >= POLL_MAX_CONSECUTIVE_ERRORS && (
              <Alert p={8} color="yellow" role="status">Live updates paused after repeated errors. Use Refresh runs to check the latest status.</Alert>
            )}
            {live && !liveTerminal && stalled && (
              <Alert p={8} color="yellow" role="status">
                <Group gap={8} wrap="wrap">
                  <Text size="sm">{DEPLOYMENT_POLLING.stalled}</Text>
                  <AppButton compact intent="secondary" onClick={resumePolling}>{DEPLOYMENT_POLLING.resume}</AppButton>
                </Group>
              </Alert>
            )}
            {inspectedRun && isCiDispatchFailure(inspectedRun) && (inspectedRun.repository_id ?? source.repositoryId) && buildWorkflowAction?.({ ...source, repositoryId: inspectedRun.repository_id ?? source.repositoryId, ref: inspectedRun.ref ?? source.ref })}

            {inspectedRun ? (
              <Paper withBorder p={16} w="100%">
                <Stack gap={16}>
                  <SectionHeader
                    title={activeRun && inspectedRun.id === activeRun.id ? "Active run" : "Selected run"}
                    badge={
                      <>
                        <Code className="tabular-nums">{inspectedRun.id}</Code>
                        <Badge size="xs" variant="light" color={tone(inspectedRun.status)}>{word(inspectedRun.status)}</Badge>
                        <InfoHint subject="Active run" text={DEPLOYMENT_HINTS.activeRun} />
                      </>
                    }
                    actions={
                      <Group gap={8} wrap="wrap">
                        {activeRun && inspectedRun.id !== activeRun.id && (
                          <AppButton compact intent="secondary" onClick={() => setSelectedRunId(null)}>
                            {DEPLOYMENT_PIPELINE.showActiveRun}
                          </AppButton>
                        )}
                        <AppButton compact intent="secondary" disabled={state.isLoading || !token} onClick={() => { resumePolling(); void controller.fetchRuns(tenant, token); }}>
                          Refresh runs
                        </AppButton>
                        {inspectedRun.endpoint_url && (
                          safeHttpUrl(inspectedRun.endpoint_url)
                            ? <Anchor size="xs" href={safeHttpUrl(inspectedRun.endpoint_url) ?? undefined} target="_blank" rel="noreferrer">{inspectedRun.endpoint_url}</Anchor>
                            : <Text size="xs">{inspectedRun.endpoint_url}</Text>
                        )}
                      </Group>
                    }
                  />
                  <BuildProcessPipeline run={inspectedRun} />
                  <RunDetails run={inspectedRun} onViewInKubernetes={onViewInKubernetes} />
                </Stack>
              </Paper>
            ) : (
              <Paper withBorder p={16} w="100%">
                <Stack gap={8}>
                  <SectionHeader title={DEPLOYMENT_PIPELINE.emptyTitle} />
                  <Text size="sm" c="dimmed">{DEPLOYMENT_PIPELINE.emptyDetail}</Text>
                  <Group gap={8} wrap="wrap">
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

        <Tabs.Panel value="history" pt={16}>
          <Paper withBorder p={16} w="100%">
            <Stack gap={8}>
              <SectionHeader
                title="Recent runs"
                count={state.runs.length}
                badge={<InfoHint subject="Recent runs" text={DEPLOYMENT_HINTS.recentRuns} />}
                actions={
                  <AppButton compact intent="secondary" disabled={state.isLoading || !token} onClick={() => { resumePolling(); void controller.fetchRuns(tenant, token); }}>
                    Refresh runs
                  </AppButton>
                }
              />
              {state.runs.length === 0 ? (
                <Text size="sm" c="dimmed">No deployment runs recorded yet.</Text>
              ) : (
                <Table.ScrollContainer minWidth={640}>
                  <Table striped highlightOnHover fz="sm" verticalSpacing={8}>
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
                          <Table.Td>{run.service_name}</Table.Td>
                          <Table.Td>{run.environment}</Table.Td>
                          <Table.Td><Badge size="xs" variant="light" color={tone(run.status)}>{word(run.status)}</Badge></Table.Td>
                          <Table.Td>
                            {runDetailEntries(run).filter(([label]) => ["Repository", "Branch", "Commit", "Dockerfile", "Build mode"].includes(label)).map(([label, value]) => (
                              <Text key={label} size="xs"><Text span c="dimmed">{label} </Text>{value}</Text>
                            ))}
                          </Table.Td>
                          <Table.Td><Code className="tabular-nums">{run.id}</Code></Table.Td>
                          <Table.Td ta="right">
                            <Group justify="flex-end" gap={8} wrap="wrap">
                              <AppButton compact intent="ghost" aria-label={`${DEPLOYMENT_PIPELINE.viewProcess} for run ${run.id}`} onClick={() => openProcess(run)}>
                                {DEPLOYMENT_PIPELINE.viewProcess}
                              </AppButton>
                              {onViewInKubernetes && canViewInKubernetes(run) && (
                                <Group gap={2} wrap="nowrap">
                                  <AppButton compact intent="ghost" aria-label={`${DEPLOYMENT_KUBERNETES_LINK.label}, run ${run.id}`} onClick={() => onViewInKubernetes({ runId: run.id })}>
                                    {DEPLOYMENT_KUBERNETES_LINK.label}
                                  </AppButton>
                                  <InfoHint subject={DEPLOYMENT_KUBERNETES_LINK.label} text={DEPLOYMENT_KUBERNETES_LINK.hint} />
                                </Group>
                              )}
                              {rollbackTarget && run.status === "READY" && (
                                <Group gap={2} wrap="nowrap">
                                  <AppButton compact intent="secondary" color="red" disabled={state.isLoading} onClick={() => askRollback(run)}>
                                    {DEPLOYMENT_ROLLBACK.action}
                                  </AppButton>
                                  <InfoHint subject={DEPLOYMENT_ROLLBACK.action} text={DEPLOYMENT_ROLLBACK.hint} />
                                </Group>
                              )}
                              {run.status === "READY" && (
                                <AppButton compact intent="secondary" disabled={state.isLoading} onClick={() => setAgain(run)}>
                                  Deploy this version again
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
            </Stack>
          </Paper>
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

      <Modal opened={Boolean(rolling)} onClose={closeRollback} title={DEPLOYMENT_ROLLBACK.title} trapFocus closeOnEscape>
        {rolling && (
          <Stack gap={8}>
            {rollTarget === null && <Text size="sm" role="status">{DEPLOYMENT_ROLLBACK.noTarget}</Text>}
            {rollTarget === "unavailable" && <Alert p={8} color="yellow" role="status">{DEPLOYMENT_ROLLBACK.unavailable}</Alert>}
            {rollTarget && rollTarget !== "unavailable" && (
              <>
                {!rollTarget.canRollBack && <Alert p={8} color="red" role="alert">{rollTarget.reason}</Alert>}
                {([[DEPLOYMENT_ROLLBACK.currentLabel, rollTarget.current], [DEPLOYMENT_ROLLBACK.targetLabel, rollTarget.target]] as const).map(([title, r]) => r && (
                  <Stack key={title} gap={2} component="section" aria-label={title}>
                    <Text fw={600} size="sm">{title}</Text>
                    <Text size="xs" ff="monospace" style={{ overflowWrap: "anywhere" }}>{r.imageRepository}@{r.imageDigest}</Text>
                    <Text size="xs" ff="monospace">{r.commitSha.slice(0, COMMIT_SHA_DISPLAY_LENGTH)} {r.ref}</Text>
                  </Stack>
                ))}
              </>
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
            {rollError && <Alert p={8} color="red" role="alert">{rollError}</Alert>}
            <Group justify="flex-end" gap={8}>
              <AppButton compact intent="secondary" onClick={closeRollback}>{DEPLOYMENT_ROLLBACK.cancel}</AppButton>
              <AppButton compact color="red" loading={rollBusy} disabled={rollTarget === null || (rollTarget !== "unavailable" && !rollTarget.canRollBack)} onClick={() => void submitRollback()}>{DEPLOYMENT_ROLLBACK.confirm}</AppButton>
            </Group>
          </Stack>
        )}
      </Modal>
      <Modal opened={Boolean(again)} onClose={() => setAgain(null)} title={DEPLOYMENT_RUN_ACTIONS.deployAgainTitle}>
        {again && (
          <Stack gap={8}>
            <Text size="sm">Deploy {again.service_name} to {again.environment} again with image <Code className="tabular-nums">{again.image_digest.slice(0, 19)}</Code>? {DEPLOYMENT_RUN_ACTIONS.deployAgainConfirm}</Text>
            <Group justify="flex-end" wrap="wrap" gap={8}>
              <AppButton compact intent="secondary" onClick={() => setAgain(null)}>Cancel</AppButton>
              <AppButton compact color="red" onClick={() => void redeploy(again)}>{DEPLOYMENT_RUN_ACTIONS.deployAgain}</AppButton>
            </Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  );
}
