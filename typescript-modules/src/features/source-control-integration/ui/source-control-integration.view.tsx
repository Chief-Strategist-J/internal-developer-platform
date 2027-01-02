"use client";

import { useEffect, useMemo, useState } from "react";
import { Alert, Badge, Group, Paper, Stack, Table, Tabs, Text } from "@mantine/core";
import {
  IconAlertTriangle, IconGitBranch, IconGitCommit, IconPlugConnected, IconRefresh, IconRocket, IconTerminal2
} from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { SourceControlHttpAdapter } from "../adapter/source-control-integration.adapter";
import {
  computeKpiSummary, isTerminal, isWorkflowRunActive, parseScmUrlParams, providerOf, serializeScmUrlParams,
  SourceControlIntegrationController
} from "../controller/source-control-integration.controller";
import { ScmTab, SecretRefsPort } from "../models/source-control-integration.model";
import { SourceControlIntegrationState } from "../state/source-control-integration.state";
import { CommitInspectorPanel } from "./components/commit-inspector-panel";
import { ConnectionsPanel, ConnectionWizard } from "./components/connections-panel";
import { ContextHeader } from "./components/context-header";
import { KpiStrip } from "./components/kpi-strip";
import { LocalGitPanel } from "./components/local-git-panel";
import { RepositoriesPanel } from "./components/repositories-panel";
import { StateBadge } from "./components/state-badge";
import { WebhookDlqPanel } from "./components/webhook-dlq-panel";
import { WorkflowExplorerPanel } from "./components/workflow-explorer-panel";

export {
  CommitInspectorPanel,
  ConnectionWizard,
  LocalGitPanel,
  StateBadge,
  WebhookDlqPanel,
  WorkflowExplorerPanel
};

export interface SourceControlIntegrationViewProps {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  secretRefsPort?: SecretRefsPort;
  onOpenConnectors?: () => void;
}

interface ScmRailItemProps {
  readonly value: ScmTab;
  readonly label: string;
  readonly description: string;
  readonly icon: React.ReactNode;
  readonly count?: number;
  readonly showZero?: boolean;
  readonly alert?: boolean;
}

function ScmRailItem({ value, label, description, icon, count = 0, showZero = false, alert = false }: ScmRailItemProps) {
  const badge =
    count > 0 || showZero ? (
      <Badge
        size="xs"
        variant={alert && count > 0 ? "filled" : "light"}
        color={alert && count > 0 ? "red" : "gray"}
        className="tabular-nums"
      >
        {count}
      </Badge>
    ) : undefined;

  return (
    <Tabs.Tab value={value} leftSection={icon} rightSection={badge}>
      <Stack gap={1} miw={0}>
        <Text size="sm" fw={600} lh={1.3} truncate>{label}</Text>
        <Text size="xs" c="dimmed" lh={1.25} truncate>{description}</Text>
      </Stack>
    </Tabs.Tab>
  );
}

export function SourceControlIntegrationViewComponent({
  token,
  baseUrl,
  onSignIn,
  secretRefsPort,
  onOpenConnectors
}: SourceControlIntegrationViewProps) {
  const [, setTick] = useState(0);
  const [pollingPaused, setPollingPaused] = useState(false);
  const [retryCountdown, setRetryCountdown] = useState<number | null>(null);

  const state = useMemo(() => new SourceControlIntegrationState(), []);
  const api = useMemo(() => new SourceControlHttpAdapter(baseUrl), [baseUrl]);
  const controller = useMemo(
    () => new SourceControlIntegrationController(state, api, secretRefsPort, () => setTick((t) => t + 1)),
    [state, api, secretRefsPort]
  );

  useEffect(() => {
    return () => controller.dispose();
  }, [controller]);

  useEffect(() => {
    if (!token) {
      state.reset();
      return;
    }
    const initial = typeof window !== "undefined" ? parseScmUrlParams(window.location.search) : undefined;
    void controller.bootstrap(token, initial);
  }, [controller, state, token]);

  useEffect(() => {
    if (typeof window === "undefined") return;
    const onPopState = () => {
      const parsed = parseScmUrlParams(window.location.search);
      controller.setTab(parsed.tab);
      if (parsed.repo && parsed.repo !== state.selectedRepo && token) {
        void controller.selectRepository(token, parsed.repo, {
          branch: parsed.branch,
          sha: parsed.sha,
          runId: parsed.run,
          jobId: parsed.job
        });
      }
    };
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  }, [controller, state, token]);

  const urlQuery = serializeScmUrlParams(
    {
      tab: state.activeTab,
      conn: state.selectedConn,
      repo: state.selectedRepo,
      branch: state.branch,
      sha: state.selectedSha,
      run: state.selectedRunId,
      job: state.selectedJobDetail?.job.jobId ?? ""
    },
    typeof window !== "undefined" ? window.location.search : ""
  );

  useEffect(() => {
    if (typeof window === "undefined" || !token) return;
    const target = `${window.location.pathname}${urlQuery}${window.location.hash}`;
    const current = `${window.location.pathname}${window.location.search}${window.location.hash}`;
    if (target !== current) {
      window.history.replaceState(null, "", target);
    }
  }, [token, urlQuery]);

  const retrySeconds = state.notice && !state.notice.ok ? state.notice.retryAfterSeconds ?? null : null;
  useEffect(() => {
    setRetryCountdown(retrySeconds);
    if (!retrySeconds || retrySeconds <= 0) return;
    const timer = window.setInterval(() => {
      setRetryCountdown((prev) => (prev && prev > 1 ? prev - 1 : 0));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [retrySeconds, state.notice]);

  const hasActiveWorkflow =
    state.workflowRuns.some(isWorkflowRunActive) ||
    state.inFlightActions.length > 0 ||
    state.runs.some((r) => !isTerminal(r));

  useEffect(() => {
    if (!token || pollingPaused || !hasActiveWorkflow || state.activeTab !== "actions") return;
    const timer = window.setInterval(() => {
      void controller.pollActiveWorkflowRun(token);
      void controller.pollActiveCiRuns(token);
    }, 10_000);
    return () => window.clearInterval(timer);
  }, [controller, token, pollingPaused, hasActiveWorkflow, state.activeTab]);

  const hasActiveLocalJob =
    state.selectedJobDetail?.job.status === "QUEUED" ||
    state.selectedJobDetail?.job.status === "RUNNING" ||
    state.localJobs.some((j) => j.status === "QUEUED" || j.status === "RUNNING");

  useEffect(() => {
    if (!token || !hasActiveLocalJob || state.activeTab !== "local") return;
    const timer = window.setInterval(() => {
      void controller.pollActiveLocalJob(token);
    }, 5_000);
    return () => window.clearInterval(timer);
  }, [controller, token, hasActiveLocalJob, state.activeTab]);

  if (!token) {
    return <SignInRequired title="Sign in to manage source control" onSignIn={onSignIn} />;
  }

  const conn = state.connections.find((c) => c.publicId === state.selectedConn);
  const repo = state.repos.find((r) => r.publicId === state.selectedRepo);
  const binding = state.bindings.find((b) => b.publicId === state.selectedBinding);
  const kpi = computeKpiSummary(state);
  const deepLinkUrl =
    typeof window !== "undefined"
      ? `${window.location.origin}${window.location.pathname}${urlQuery}${window.location.hash}`
      : urlQuery;

  const isKillSwitch = state.notice?.code === "SCI_KILL_SWITCH";

  return (
    <Stack gap={16} w="100%">
      <ContextHeader
        connections={state.connections}
        repos={state.repos}
        branches={state.branches}
        selectedConn={state.selectedConn}
        selectedRepo={state.selectedRepo}
        branch={state.branch}
        deepLinkUrl={deepLinkUrl}
        loading={state.loading.bootstrap || state.loading.branches}
        onSelectConn={(cid) => void controller.selectConnection(token, cid)}
        onSelectRepo={(rid) => void controller.selectRepository(token, rid)}
        onSelectBranch={(b) => void controller.selectBranch(token, b)}
        onRefresh={() => {
          if (state.selectedRepo) void controller.selectRepository(token, state.selectedRepo, { branch: state.branch });
          else void controller.bootstrap(token);
        }}
      />

      <KpiStrip kpi={kpi} activeTab={state.activeTab} onNavigate={(tab) => controller.setTab(tab)} />

      {state.notice && (
        <NoticeAlert
          notice={{
            ok: state.notice.ok,
            text: state.notice.text,
            code: state.notice.code,
            status: state.notice.status,
            traceId: state.notice.traceId,
            severity: state.notice.ok ? "success" : isKillSwitch ? "warning" : "error"
          }}
          onClose={() => controller.clearNotice()}
          extraBadges={
            retryCountdown !== null && retryCountdown > 0 ? (
              <Badge size="xs" color="orange" variant="light" className="tabular-nums">Retry in {retryCountdown}s</Badge>
            ) : undefined
          }
          actions={
            state.notice.status === 401 ||
            (state.notice.reloadTarget === "connection" && conn) ||
            (state.notice.reloadTarget === "repository" && repo) ? (
              <Group gap={8}>
                {state.notice.status === 401 && (
                  <AppButton compact intent="secondary" onClick={onSignIn}>Sign in again</AppButton>
                )}
                {state.notice.reloadTarget === "connection" && conn && (
                  <AppButton
                    compact
                    intent="secondary"
                    leftSection={<IconRefresh size={12} aria-hidden="true" />}
                    onClick={() => void controller.reloadConnection(token, conn.publicId)}
                  >
                    Reload latest connection
                  </AppButton>
                )}
                {state.notice.reloadTarget === "repository" && repo && (
                  <AppButton
                    compact
                    intent="secondary"
                    leftSection={<IconRefresh size={12} aria-hidden="true" />}
                    onClick={() => void controller.reloadRepository(token, repo.publicId)}
                  >
                    Reload latest repository
                  </AppButton>
                )}
              </Group>
            ) : undefined
          }
        />
      )}

      <Tabs
        w="100%"
        orientation="vertical"
        variant="pills"
        className="connector-tabs"
        value={state.activeTab}
        onChange={(v) => v && controller.setTab(v as ScmTab)}
        keepMounted={false}
      >
        <Tabs.List className="connector-rail" aria-label="Source control sections">
          <ScmRailItem
            value="overview"
            label="Overview & Connections"
            description="Providers & auth"
            icon={<IconPlugConnected size={18} aria-hidden="true" />}
            count={state.connections.length}
            showZero
          />
          <ScmRailItem
            value="repositories"
            label="Repositories & Branches"
            description="Repos & branch rules"
            icon={<IconGitBranch size={18} aria-hidden="true" />}
            count={state.repos.length}
            showZero
          />
          <ScmRailItem
            value="commits"
            label="Commits & Diff Inspector"
            description="History, diffs & PRs"
            icon={<IconGitCommit size={18} aria-hidden="true" />}
            count={state.commits.length}
          />
          <ScmRailItem
            value="actions"
            label="CI/CD Actions Explorer"
            description="Workflows & CI runs"
            icon={<IconRocket size={18} aria-hidden="true" />}
            count={kpi.ciTotal}
          />
          <ScmRailItem
            value="local"
            label="Local Git Console"
            description="Workspace Git ops"
            icon={<IconTerminal2 size={18} aria-hidden="true" />}
            count={state.localJobs.length}
          />
          <ScmRailItem
            value="dlq"
            label="Webhooks & DLQ"
            description="Failed webhooks"
            icon={<IconAlertTriangle size={18} aria-hidden="true" />}
            count={state.dlqItems.length}
            alert
          />
        </Tabs.List>

        <Tabs.Panel value="overview" miw={0}>
          {onOpenConnectors ? (
            <Paper withBorder w="100%" p={16}>
              <Stack gap={16}>
                <SectionHeader
                  title="Git connections"
                  subtitle="Git provider connections are managed centrally in Connectors."
                  count={state.connections.length}
                  icon={<IconPlugConnected size={15} aria-hidden="true" />}
                  actions={
                    <AppButton onClick={onOpenConnectors}>
                      Manage Git connections in Connectors
                    </AppButton>
                  }
                />
                {state.connections.length === 0 ? (
                  <Text size="sm" c="dimmed">
                    {state.loading.connections || state.loading.bootstrap ? "Loading connections." : "No connections yet."}
                  </Text>
                ) : (
                  <Table.ScrollContainer minWidth={640}>
                    <Table>
                      <Table.Thead>
                        <Table.Tr>
                          <Table.Th>Name</Table.Th>
                          <Table.Th>Provider</Table.Th>
                          <Table.Th>Host</Table.Th>
                          <Table.Th>Auth</Table.Th>
                          <Table.Th>State</Table.Th>
                          <Table.Th>Verified</Table.Th>
                        </Table.Tr>
                      </Table.Thead>
                      <Table.Tbody>
                        {state.connections.map((c) => (
                          <Table.Tr key={c.publicId}>
                            <Table.Td>{c.name}</Table.Td>
                            <Table.Td>{providerOf(state.providers, c.providerType)?.displayName ?? c.providerType}</Table.Td>
                            <Table.Td><Text size="xs" className="mono-id" truncate maw={220}>{c.baseUrl}</Text></Table.Td>
                            <Table.Td><Badge size="xs" variant="outline">{c.authScheme}</Badge></Table.Td>
                            <Table.Td><StateBadge state={c.state} /></Table.Td>
                            <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>
                              {c.lastVerifiedAt ? new Date(c.lastVerifiedAt).toLocaleString() : "never"}
                            </Table.Td>
                          </Table.Tr>
                        ))}
                      </Table.Tbody>
                    </Table>
                  </Table.ScrollContainer>
                )}
              </Stack>
            </Paper>
          ) : (
            <ConnectionsPanel
              providers={state.providers}
              secretPaths={state.secretPaths}
              connections={state.connections}
              selectedConn={state.selectedConn}
              busy={state.loading.mutating}
              loading={state.loading.connections || state.loading.bootstrap}
              hasMore={state.connectionsHasMore}
              staleConnection={conn ?? null}
              onSelectConn={(cid) => void controller.selectConnection(token, cid)}
              onLoadMore={() => void controller.loadConnections(token, "", true)}
              onReloadConnection={(cid) => void controller.reloadConnection(token, cid)}
              onDetect={(url) => controller.detectUrl(token, url)}
              onCreate={async (draft) => { await controller.createConnection(token, draft); }}
              onExchangeOAuth={(draft) => controller.exchangeGitHubOAuth(token, draft)}
              onUpdate={async (c, draft) => Boolean(await controller.updateConnection(token, c, draft))}
              onAct={(c, action) => controller.runConnectionAction(token, c, action)}
            />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="repositories" miw={0}>
          <RepositoriesPanel
            connections={state.connections}
            repos={state.repos}
            selectedRepo={repo}
            branches={state.branches}
            branch={state.branch}
            branchDetail={state.branchDetail}
            protection={state.protection}
            compareResult={state.compareResult}
            orgs={state.orgs}
            remoteRepos={state.remoteRepos}
            busy={state.loading.mutating}
            loadingRepos={state.loading.repos || state.loading.bootstrap}
            loadingOrgs={state.loading.orgs}
            loadingRemote={state.loading.remoteRepos}
            loadingBranches={state.loading.branches}
            loadingCompare={state.loading.compare}
            hasMoreRepos={state.reposHasMore}
            hasMoreOrgs={state.orgsHasMore}
            hasMoreRemote={state.remoteReposHasMore}
            hasMoreBranches={state.branchesHasMore}
            onLoadMoreRepos={() => void controller.loadRepos(token, "", true)}
            onLoadOrgs={(cid, append) => void controller.loadOrgs(token, cid, append)}
            onLoadRemote={(cid, opts) => void controller.loadRemoteRepos(token, cid, opts)}
            onSyncRepos={(cid, draft) => controller.syncRepos(token, cid, draft)}
            onRegister={async (draft) => Boolean(await controller.registerRepo(token, draft))}
            onDelete={(r) => controller.deleteRepo(token, r)}
            onRotateWebhook={(r) => controller.rotateWebhookSecret(token, r)}
            onOpenCommits={(r) => {
              controller.setTab("commits");
              void controller.selectRepository(token, r.publicId);
            }}
            onOpenActions={(r) => {
              controller.setTab("actions");
              void controller.selectRepository(token, r.publicId);
            }}
            onSelectBranch={(b) => void controller.selectBranch(token, b)}
            onLoadMoreBranches={() => void controller.loadMoreBranches(token)}
            onCompare={(base, head) => void controller.compareRefs(token, base, head)}
            onInspectCommit={(sha) => {
              controller.setTab("commits");
              void controller.inspectCommit(token, sha);
            }}
          />
        </Tabs.Panel>

        <Tabs.Panel value="commits" miw={0}>
          {!repo ? (
            <Alert p={16} variant="light" color="olive" icon={<IconGitBranch size={16} aria-hidden="true" />}>
              Select or register a repository to inspect branches, commits, and diffs.
            </Alert>
          ) : (
            <CommitInspectorPanel
              repo={repo}
              branches={state.branches}
              branch={state.branch}
              protection={state.protection}
              commits={state.commits}
              hasMore={state.commitsHasMore}
              compareResult={state.compareResult}
              selectedSha={state.selectedSha}
              commitDetail={state.commitDetail}
              commitFiles={state.commitFiles}
              commitDiff={state.commitDiff}
              commitPrs={state.commitPrs}
              commitWorkflows={state.commitWorkflows}
              commitFilters={state.commitFilters}
              loadingCommits={state.loading.commits}
              loadingDetail={state.loading.commitDetail}
              onBranch={(b) => void controller.selectBranch(token, b)}
              onMore={() => void controller.loadCommits(token, undefined, true)}
              onCompare={(base, head) => void controller.compareRefs(token, base, head)}
              onInspectCommit={(sha) => void controller.inspectCommit(token, sha)}
              onFilterCommits={(f) => void controller.loadCommits(token, f, false)}
              onBuild={(c) => controller.pickCommitForBuild(state.branch, c.sha)}
              onOpenRun={(runId) => {
                controller.setTab("actions");
                void controller.inspectWorkflowRun(token, runId);
              }}
            />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="actions" miw={0}>
          {!repo ? (
            <Alert p={16} variant="light" color="olive" icon={<IconGitBranch size={16} aria-hidden="true" />}>
              Select or register a repository to explore GitHub Actions and CI bindings.
            </Alert>
          ) : (
            <WorkflowExplorerPanel
              workflows={state.workflows}
              workflowRuns={state.workflowRuns}
              selectedRunId={state.selectedRunId}
              selectedJobId={state.selectedJobId}
              runDetail={state.runDetail}
              runJobs={state.runJobs}
              runLogs={state.runLogs}
              runArtifacts={state.runArtifacts}
              branches={state.branches}
              busy={state.loading.mutating}
              loadingRuns={state.loading.workflowRuns}
              loadingDetail={state.loading.runDetail}
              hasMoreRuns={state.workflowRunsHasMore}
              workflowFilters={state.workflowFilters}
              inFlightActions={state.inFlightActions}
              pollingPaused={pollingPaused}
              repo={repo}
              provider={providerOf(
                state.providers,
                state.connections.find((c) => c.publicId === repo.connectionId)?.providerType ?? ""
              )}
              bindings={state.bindings}
              runs={state.runs}
              selectedBinding={binding}
              pickedTarget={state.pickedBuildTarget}
              onSelectRun={(runId) => void controller.inspectWorkflowRun(token, runId)}
              onSelectJob={(runId, jobId) => void controller.loadJobLogs(token, runId, jobId || undefined)}
              onDispatch={(wfId, ref, inputs) => void controller.dispatchWorkflow(token, wfId, ref, inputs)}
              onRerun={(runId) => void controller.runWorkflowAction(token, runId, "rerun")}
              onRerunFailed={(runId) => void controller.runWorkflowAction(token, runId, "rerun-failed")}
              onCancel={(runId) => void controller.runWorkflowAction(token, runId, "cancel")}
              onFilterRuns={(f) => void controller.loadWorkflowRuns(token, f, false)}
              onLoadMoreRuns={() => void controller.loadWorkflowRuns(token, undefined, true)}
              onTogglePolling={() => setPollingPaused((p) => !p)}
              onSelectBinding={(id) => void controller.selectCiBinding(token, id)}
              onBindCi={(d) => void controller.bindCi(token, d)}
              onTriggerCi={(d) => void controller.triggerCiRun(token, d)}
            />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="local" miw={0}>
          {!repo ? (
            <Alert p={16} variant="light" color="olive" icon={<IconGitBranch size={16} aria-hidden="true" />}>
              Select or register a repository to run isolated local Git operations.
            </Alert>
          ) : (
            <LocalGitPanel
              branches={state.branches.map((b) => b.name)}
              repo={repo}
              status={state.localStatus}
              jobs={state.localJobs}
              selectedJob={state.selectedJobDetail}
              protectedBranches={[
                ...new Set([
                  ...state.branches.filter((b) => b.protected).map((b) => b.name),
                  ...(repo.protectedBranches ?? [])
                ])
              ]}
              busy={state.loading.mutating}
              loadingStatus={state.loading.local}
              loadingJobs={state.loading.local}
              statusFilter={state.localJobStatusFilter}
              hasMoreJobs={state.localJobsHasMore}
              onRefresh={() => void controller.loadLocal(token)}
              onFilterJobs={(s) => void controller.loadLocal(token, s, false)}
              onLoadMoreJobs={() => void controller.loadLocal(token, undefined, true)}
              onInspectJob={(jobId) => void controller.inspectLocalJob(token, jobId)}
              onEnqueue={(draft) => void controller.enqueueLocalGit(token, draft)}
            />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="dlq" miw={0}>
          <WebhookDlqPanel
            items={state.dlqItems}
            repos={state.repos}
            busy={state.loading.mutating}
            loading={state.loading.dlq}
            hasMore={state.dlqHasMore}
            onRefresh={() => void controller.loadDlq(token, false)}
            onLoadMore={() => void controller.loadDlq(token, true)}
            onReplay={(id) => void controller.replayDlq(token, id)}
          />
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
