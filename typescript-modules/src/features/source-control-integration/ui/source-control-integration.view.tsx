"use client";

import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  Alert, Badge, Button, Checkbox, Code, Fieldset, Group, Modal, Select, Stack, Table, Tabs, Text, Textarea, TextInput
} from "@mantine/core";
import { SecretsManagementHttpAdapter } from "../../secrets-management/index";
import { SourceControlHttpAdapter, type RemoteRepository } from "../adapter/source-control-integration.adapter";
import {
  ACTION_LABEL, ACTION_WARNING, Branch, BranchProtection, CiBinding, CiRun, Commit, CommitDetail, CommitDiff,
  CommitFile, CommitPullRequest, CompareResult, Connection, ConnectionAction, ConnectionDraft, ConnectionState,
  DeadLetterItem, Detection, LOCAL_GIT_OPS, LocalGitDraft, LocalGitJobDetail, LocalGitJobView, LocalGitOp,
  LocalGitStatus, Provider, Repository, RunState, ScmError, STATE_COLOR, STATE_GLYPH, STATE_LABEL, Workflow,
  WorkflowArtifact, WorkflowDispatchDraft, WorkflowJob, WorkflowLogsResult, WorkflowRunDetail
} from "../models/source-control-integration.model";
import { SourceControlNotice } from "../state/source-control-integration.state";
import {
  actionsFor, applyDetection, commitAuthorOf, commitDateOf, EMPTY_CONNECTION_DRAFT, EMPTY_LOCAL_GIT_DRAFT,
  formatArtifactBytes, hasProblems, isTerminal, isWorkflowRunActive, mergeById, parseWorkflowInputsText,
  providerOf, removeDeadLetterById, runTimeline, selectProvider, validateBinding, validateCompare,
  validateConnection, validateLocalGitDraft, validateRepository, validateTrigger, validateWorkflowDispatch
} from "../controller/source-control-integration.controller";

export function StateBadge({ state }: { state: ConnectionState | RunState }) {
  return <Badge variant="light" color={STATE_COLOR[state]}><span aria-hidden="true">{STATE_GLYPH[state]} </span>{STATE_LABEL[state]}</Badge>;
}

export interface WizardProps {
  providers: readonly Provider[];
  secretPaths: readonly string[];
  busy?: boolean;
  onDetect: (url: string) => Promise<Detection | null>;
  onSubmit: (draft: ConnectionDraft) => void;
}

export function ConnectionWizard({ providers, secretPaths, busy, onDetect, onSubmit }: WizardProps) {
  const [draft, setDraft] = useState<ConnectionDraft>(EMPTY_CONNECTION_DRAFT);
  const [repoUrl, setRepoUrl] = useState("");
  const [detectNote, setDetectNote] = useState("");
  const [shown, setShown] = useState(false);
  const provider = providers.find((p) => p.type === draft.providerType);
  const problems = validateConnection(draft, providers, secretPaths);
  const err = (k: keyof ConnectionDraft) => (shown ? problems[k] : undefined);

  const detect = async () => {
    const found = repoUrl.trim() ? await onDetect(repoUrl.trim()) : null;
    if (!found) { setDetectNote("Could not recognise that address. Choose the provider yourself."); return; }
    setDraft((d) => applyDetection(d, providers, found));
    setDetectNote(`Detected ${found.owner}/${found.name}.`);
  };

  return (
    <Fieldset legend="Register connection">
      <form noValidate onSubmit={(e) => { e.preventDefault(); setShown(true); if (!hasProblems(problems)) onSubmit(draft); }}>
        <Stack>
          <Group align="end">
            <TextInput label="Repository address (optional)" description="Paste a repository URL to pre-fill the provider and host." w={360} value={repoUrl} onChange={(e) => setRepoUrl(e.currentTarget.value)} />
            <Button type="button" variant="default" onClick={() => void detect()}>Detect</Button>
          </Group>
          {detectNote && <span role="status">{detectNote}</span>}
          <TextInput label="Name" required error={err("name")} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.currentTarget.value })} />
          <Select label="Provider" required error={err("providerType")} data={providers.map((p) => ({ value: p.type, label: p.displayName }))} value={draft.providerType || null}
            onChange={(v) => setDraft(selectProvider(draft, providers, v ?? ""))} />
          <Select label="Sign-in method" required error={err("authScheme")} disabled={!provider} data={(provider?.authSchemes ?? []).map((s) => ({ value: s, label: s }))} value={draft.authScheme || null}
            onChange={(v) => setDraft({ ...draft, authScheme: v ?? "" })} />
          <TextInput label="Host address" required error={err("baseUrl")} description={provider?.selfHosted ? "Your own server, for example https://git.example.com." : undefined} readOnly={Boolean(provider && !provider.selfHosted)}
            value={draft.baseUrl} onChange={(e) => setDraft({ ...draft, baseUrl: e.currentTarget.value })} />
          <Select label="Credential (stored secret)" required searchable error={err("credentialRef")} description="Choose a secret from Secrets. The platform never accepts a token here."
            data={secretPaths.map((s) => ({ value: s, label: s }))} value={draft.credentialRef || null} onChange={(v) => setDraft({ ...draft, credentialRef: v ?? "" })} />
          <Group><Button type="submit" loading={busy}>Verify and connect</Button></Group>
        </Stack>
      </form>
    </Fieldset>
  );
}

const fmtDate = (v?: string): string => (v ? new Date(v).toLocaleString() : "never");

export function SourceControlIntegrationViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new SourceControlHttpAdapter(baseUrl), [baseUrl]);
  const secretsApi = useMemo(() => new SecretsManagementHttpAdapter(baseUrl), [baseUrl]);
  const [providers, setProviders] = useState<Provider[]>([]);
  const [secretPaths, setSecretPaths] = useState<string[]>([]);
  const [connections, setConnections] = useState<Connection[]>([]);
  const [repos, setRepos] = useState<Repository[]>([]);
  const [bindings, setBindings] = useState<CiBinding[]>([]);
  const [runs, setRuns] = useState<CiRun[]>([]);
  const [selectedConn, setSelectedConn] = useState("");
  const [selectedRepo, setSelectedRepo] = useState("");
  const [selectedBinding, setSelectedBinding] = useState("");
  const [branches, setBranches] = useState<Branch[]>([]);
  const [branch, setBranch] = useState("");
  const [protection, setProtection] = useState<BranchProtection | null>(null);
  const [compareResult, setCompareResult] = useState<CompareResult | null>(null);
  const [commits, setCommits] = useState<Commit[]>([]);
  const [nextCommits, setNextCommits] = useState("");
  const [selectedSha, setSelectedSha] = useState("");
  const [commitDetail, setCommitDetail] = useState<CommitDetail | null>(null);
  const [commitFiles, setCommitFiles] = useState<CommitFile[]>([]);
  const [commitDiff, setCommitDiff] = useState<CommitDiff | null>(null);
  const [commitPrs, setCommitPrs] = useState<CommitPullRequest[]>([]);
  const [commitWorkflows, setCommitWorkflows] = useState<WorkflowRunDetail[]>([]);
  const [workflows, setWorkflows] = useState<Workflow[]>([]);
  const [workflowRuns, setWorkflowRuns] = useState<WorkflowRunDetail[]>([]);
  const [selectedRunId, setSelectedRunId] = useState("");
  const [runJobs, setRunJobs] = useState<WorkflowJob[]>([]);
  const [runLogs, setRunLogs] = useState<WorkflowLogsResult | null>(null);
  const [runArtifacts, setRunArtifacts] = useState<WorkflowArtifact[]>([]);
  const [localStatus, setLocalStatus] = useState<LocalGitStatus | null>(null);
  const [localJobs, setLocalJobs] = useState<LocalGitJobView[]>([]);
  const [selectedJobDetail, setSelectedJobDetail] = useState<LocalGitJobDetail | null>(null);
  const [dlqItems, setDlqItems] = useState<DeadLetterItem[]>([]);
  const [picked, setPicked] = useState<{ ref: string; commitSha: string } | null>(null);
  const [pending, setPending] = useState<{ connection: Connection; action: ConnectionAction } | null>(null);
  const [notice, setNotice] = useState<SourceControlNotice | null>(null);
  const [busy, setBusy] = useState(false);

  const fail = (e: ScmError) => setNotice({ ok: false, text: e.message });
  const conn = connections.find((c) => c.publicId === selectedConn);
  const repo = repos.find((r) => r.publicId === selectedRepo);
  const binding = bindings.find((b) => b.publicId === selectedBinding);

  const loadDlq = useCallback(async () => {
    if (!token) return;
    const d = await api.deadLetters(token);
    if (d.success) setDlqItems(d.data);
  }, [api, token]);

  const loadAll = useCallback(async () => {
    if (!token) return;
    const [p, c, r, s] = await Promise.all([api.providers(token), api.connections(token), api.repositories(token), secretsApi.list(token)]);
    if (!p.success) return setNotice({ ok: false, text: p.error.message });
    setProviders(p.data);
    if (c.success) setConnections(c.data); else fail(c.error);
    if (r.success) setRepos(r.data); else fail(r.error);
    if (s.success) setSecretPaths(s.data.items.filter((x) => x.state === "active").map((x) => x.path));
    await loadDlq();
  }, [api, secretsApi, token, loadDlq]);
  useEffect(() => { void loadAll(); }, [loadAll]);

  const repoId = repo?.publicId ?? "";
  const bindingId = binding?.publicId ?? "";

  useEffect(() => {
    if (!token || !repoId) { setBindings([]); setWorkflows([]); setWorkflowRuns([]); return; }
    void api.ciBindings(token, repoId).then((r) => (r.success ? setBindings(r.data) : fail(r.error)));
    void api.workflows(token, repoId).then((r) => { if (r.success) setWorkflows(r.data); });
    void api.workflowRuns(token, repoId).then((r) => { if (r.success) setWorkflowRuns(r.data); });
  }, [api, token, repoId]);

  useEffect(() => {
    if (!token || !repoId) { setBranches([]); setBranch(""); setProtection(null); return; }
    void api.branches(token, repoId).then((r) => {
      if (!r.success) return fail(r.error);
      setBranches(r.data);
      setBranch((r.data.find((b) => b.isDefault) ?? r.data[0])?.name ?? "");
    });
  }, [api, token, repoId]);

  useEffect(() => {
    if (!token || !repoId || !branch) { setProtection(null); return; }
    void api.branchProtection(token, repoId, branch).then((r) => setProtection(r.success ? r.data : null));
  }, [api, token, repoId, branch]);

  const loadCommits = useCallback(async (cursor = "") => {
    if (!token || !repoId || !branch) { setCommits([]); setNextCommits(""); return; }
    const r = await api.commits(token, repoId, branch, cursor);
    if (!r.success) return fail(r.error);
    setCommits((cs) => (cursor ? [...cs, ...r.data.items] : [...r.data.items]));
    setNextCommits(r.data.nextCursor);
  }, [api, token, repoId, branch]);
  useEffect(() => { void loadCommits(); }, [loadCommits]);

  useEffect(() => {
    if (!token || !binding) { setRuns([]); return; }
    void api.runs(token, binding).then((r) => (r.success ? setRuns(r.data) : fail(r.error)));
  }, [api, token, bindingId, binding]);

  const loadLocal = useCallback(async () => {
    if (!token || !repoId) { setLocalStatus(null); setLocalJobs([]); return; }
    const [st, jobs] = await Promise.all([api.localStatus(token, repoId), api.localJobs(token, repoId)]);
    setLocalStatus(st.success ? st.data : null);
    if (jobs.success) setLocalJobs(jobs.data);
  }, [api, token, repoId]);
  useEffect(() => { void loadLocal(); }, [loadLocal]);

  const inspectCommit = async (sha: string) => {
    if (!repo) return;
    setSelectedSha(sha);
    const [d, f, df, prs, wfs] = await Promise.all([
      api.commitDetail(token, repo.publicId, sha),
      api.commitFiles(token, repo.publicId, sha),
      api.commitDiff(token, repo.publicId, sha),
      api.commitPullRequests(token, repo.publicId, sha),
      api.commitWorkflows(token, repo.publicId, sha)
    ]);
    if (d.success) setCommitDetail(d.data); else fail(d.error);
    if (f.success) setCommitFiles(f.data);
    if (df.success) setCommitDiff(df.data);
    if (prs.success) setCommitPrs(prs.data);
    if (wfs.success) setCommitWorkflows(wfs.data);
  };

  const inspectWorkflowRun = async (runId: string) => {
    if (!repo) return;
    setSelectedRunId(runId);
    const [jobs, logs, arts] = await Promise.all([
      api.workflowRunJobs(token, repo.publicId, runId),
      api.workflowRunLogs(token, repo.publicId, runId),
      api.workflowRunArtifacts(token, repo.publicId, runId)
    ]);
    if (jobs.success) setRunJobs(jobs.data);
    if (logs.success) setRunLogs(logs.data);
    if (arts.success) setRunArtifacts(arts.data);
  };

  if (!token) return <SignInRequired title="Sign in to manage source control" onSignIn={onSignIn} />;

  const confirm = async () => {
    if (!pending) return;
    setBusy(true);
    const res = await api.act(token, pending.connection, pending.action);
    setBusy(false);
    setPending(null);
    if (res.success) { setConnections((cs) => mergeById(cs, res.data)); setNotice({ ok: true, text: `${ACTION_LABEL[pending.action]} done.` }); }
    else { fail(res.error); void loadAll(); }
  };

  return (
    <Stack>
      {notice && <Alert role="status" color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}
      <Tabs defaultValue="connections">
        <Tabs.List>
          <Tabs.Tab value="connections">Connections</Tabs.Tab>
          <Tabs.Tab value="repositories">Repositories</Tabs.Tab>
          <Tabs.Tab value="history">Branches and commits</Tabs.Tab>
          <Tabs.Tab value="ci">CI and runs</Tabs.Tab>
          <Tabs.Tab value="local">Local Git</Tabs.Tab>
          <Tabs.Tab value="dlq">Webhook DLQ ({dlqItems.length})</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="connections" pt="md">
          <Stack>
            <ConnectionWizard providers={providers} secretPaths={secretPaths} busy={busy}
              onDetect={async (url) => { const r = await api.detect(token, url); return r.success ? r.data : null; }}
              onSubmit={async (draft) => {
                setBusy(true);
                const res = await api.createConnection(token, draft);
                setBusy(false);
                if (res.success) { setConnections((cs) => mergeById(cs, res.data)); setNotice({ ok: true, text: "Connection verified and saved." }); } else fail(res.error);
              }} />
            <Table.ScrollContainer minWidth={600}>
              <Table striped>
                <Table.Thead><Table.Tr><Table.Th>Name</Table.Th><Table.Th>Provider</Table.Th><Table.Th>Host</Table.Th><Table.Th>State</Table.Th><Table.Th>Last verified</Table.Th><Table.Th /></Table.Tr></Table.Thead>
                <Table.Tbody>
                  {connections.map((c) => (
                    <Table.Tr key={c.publicId}>
                      <Table.Td>{c.name}</Table.Td>
                      <Table.Td>{providerOf(providers, c.providerType)?.displayName ?? c.providerType}</Table.Td>
                      <Table.Td>{c.baseUrl}</Table.Td>
                      <Table.Td><StateBadge state={c.state} /></Table.Td>
                      <Table.Td>{fmtDate(c.lastVerifiedAt)}</Table.Td>
                      <Table.Td><Button size="compact-xs" variant="default" onClick={() => setSelectedConn(c.publicId)}>Details</Button></Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            {!connections.length && <Text size="sm" c="dimmed">No connections yet.</Text>}
            {conn && (
              <Fieldset legend={`Connection ${conn.name}`}>
                <Stack gap="xs">
                  <Group><StateBadge state={conn.state} /><Text size="sm">Sign-in: {conn.authScheme}</Text></Group>
                  <Text size="sm">Granted scopes: {conn.scopes.length ? conn.scopes.join(", ") : "none reported"}</Text>
                  <Group>
                    {actionsFor(conn).map((a) => <Button key={a} size="xs" variant={a === "revoke" ? "light" : "default"} color={a === "revoke" ? "red" : undefined} onClick={() => setPending({ connection: conn, action: a })}>{ACTION_LABEL[a]}</Button>)}
                    {!actionsFor(conn).length && <Text size="sm" c="dimmed">No actions are available in this state.</Text>}
                  </Group>
                </Stack>
              </Fieldset>
            )}
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="repositories" pt="md">
          <RepositoriesPanel connections={connections} providers={providers} repos={repos} busy={busy}
            loadRemote={async (connectionId) => {
              const res = await api.remoteRepositories(token, connectionId);
              if (!res.success) { fail(res.error); return []; }
              return res.data;
            }}
            onRegister={async (draft) => {
              setBusy(true);
              const res = await api.registerRepository(token, draft);
              setBusy(false);
              if (res.success) { setRepos((rs) => mergeById(rs, res.data)); setNotice({ ok: true, text: "Repository registered." }); } else fail(res.error);
            }}
            onDelete={async (r) => {
              const res = await api.deleteRepository(token, r);
              if (res.success) setRepos((rs) => rs.filter((x) => x.publicId !== r.publicId)); else fail(res.error);
            }}
            onOpen={(r) => { setSelectedRepo(r.publicId); setSelectedBinding(""); }} />
        </Tabs.Panel>

        <Tabs.Panel value="history" pt="md">
          {!repo ? <Text size="sm" c="dimmed">Open a repository from the Repositories tab to see its branches and commits.</Text> : (
            <CommitInspectorPanel repo={repo} branches={branches} branch={branch} protection={protection} commits={commits}
              hasMore={Boolean(nextCommits)} compareResult={compareResult} selectedSha={selectedSha} commitDetail={commitDetail}
              commitFiles={commitFiles} commitDiff={commitDiff} commitPrs={commitPrs} commitWorkflows={commitWorkflows}
              onBranch={setBranch} onMore={() => void loadCommits(nextCommits)}
              onCompare={async (base, head) => {
                const res = await api.compareRefs(token, repo.publicId, base, head);
                if (res.success) setCompareResult(res.data); else fail(res.error);
              }}
              onInspectCommit={(sha) => void inspectCommit(sha)}
              onBuild={(c) => { setPicked({ ref: branch, commitSha: c.sha }); setNotice({ ok: true, text: `Commit ${c.sha.slice(0, 8)} selected. Open CI and runs to build it.` }); }} />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="ci" pt="md">
          {!repo ? <Text size="sm" c="dimmed">Open a repository from the Repositories tab to manage its CI.</Text> : (
            <Stack>
              <CiPanel repo={repo} provider={providerOf(providers, connections.find((c) => c.publicId === repo.connectionId)?.providerType ?? "")}
                bindings={bindings} runs={runs} binding={binding} busy={busy} branches={branches} workflows={workflows} picked={picked} onSelect={setSelectedBinding}
                onBind={async (d) => {
                  const res = await api.bindCi(token, repo.publicId, d);
                  if (res.success) { setBindings((bs) => mergeById(bs, res.data)); setNotice({ ok: true, text: "CI bound." }); } else fail(res.error);
                }}
                onTrigger={async (d) => {
                  if (!binding) return;
                  setBusy(true);
                  const res = await api.trigger(token, binding, d);
                  setBusy(false);
                  if (res.success) { setRuns((rs) => mergeById(rs, res.data)); setNotice({ ok: true, text: "Run queued." }); } else fail(res.error);
                }} />
              <WorkflowExplorerPanel workflows={workflows} workflowRuns={workflowRuns} selectedRunId={selectedRunId}
                runJobs={runJobs} runLogs={runLogs} runArtifacts={runArtifacts} branches={branches} busy={busy}
                onSelectRun={(runId) => void inspectWorkflowRun(runId)}
                onDispatch={async (wfId, ref, inputs) => {
                  setBusy(true);
                  const res = await api.dispatchWorkflow(token, repo.publicId, wfId, ref, inputs);
                  setBusy(false);
                  if (res.success) setNotice({ ok: true, text: `Workflow dispatched (${res.data.operationId}).` }); else fail(res.error);
                }}
                onRerun={async (runId) => {
                  setBusy(true);
                  const res = await api.rerunWorkflow(token, repo.publicId, runId);
                  setBusy(false);
                  if (res.success) setNotice({ ok: true, text: `Rerun queued (${res.data.operationId}).` }); else fail(res.error);
                }}
                onRerunFailed={async (runId) => {
                  setBusy(true);
                  const res = await api.rerunFailedJobs(token, repo.publicId, runId);
                  setBusy(false);
                  if (res.success) setNotice({ ok: true, text: `Rerun failed jobs queued (${res.data.operationId}).` }); else fail(res.error);
                }}
                onCancel={async (runId) => {
                  setBusy(true);
                  const res = await api.cancelWorkflowRun(token, repo.publicId, runId);
                  setBusy(false);
                  if (res.success) setNotice({ ok: true, text: `Cancel queued (${res.data.operationId}).` }); else fail(res.error);
                }} />
            </Stack>
          )}
        </Tabs.Panel>

        <Tabs.Panel value="local" pt="md">
          {!repo ? <Text size="sm" c="dimmed">Open a repository from the Repositories tab to run local Git operations.</Text> : (
            <LocalGitPanel branches={branches.map((b) => b.name)} repo={repo} status={localStatus} jobs={localJobs} selectedJob={selectedJobDetail}
              protectedBranches={branches.filter((b) => b.protected).map((b) => b.name)} busy={busy}
              onRefresh={() => void loadLocal()}
              onInspectJob={async (jobId) => {
                const res = await api.localJobDetail(token, jobId);
                if (res.success) setSelectedJobDetail(res.data); else fail(res.error);
              }}
              onEnqueue={async (draft) => {
                setBusy(true);
                const res = await api.enqueueLocalGit(token, repo.publicId, draft);
                setBusy(false);
                if (res.success) {
                  setLocalJobs((js) => [res.data, ...js.filter((x) => x.jobId !== res.data.jobId)]);
                  setNotice({ ok: true, text: `Local Git job ${res.data.jobId} queued.` });
                } else fail(res.error);
              }} />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="dlq" pt="md">
          <WebhookDlqPanel items={dlqItems} busy={busy} onRefresh={() => void loadDlq()}
            onReplay={async (id) => {
              setBusy(true);
              const res = await api.replayDeadLetter(token, id);
              setBusy(false);
              if (res.success) {
                setDlqItems((items) => removeDeadLetterById(items, id));
                setNotice({ ok: true, text: `Dead-letter ${id} re-queued.` });
              } else fail(res.error);
            }} />
        </Tabs.Panel>
      </Tabs>

      <Modal opened={pending !== null} onClose={() => setPending(null)} title={pending ? `${ACTION_LABEL[pending.action]} ${pending.connection.name}?` : ""} trapFocus closeOnEscape>
        {pending && <Text size="sm" mb="md">{ACTION_WARNING[pending.action]}</Text>}
        <Group>
          <Button color={pending?.action === "revoke" ? "red" : undefined} loading={busy} data-autofocus onClick={() => void confirm()}>{pending ? ACTION_LABEL[pending.action] : ""}</Button>
          <Button variant="default" onClick={() => setPending(null)}>Cancel</Button>
        </Group>
      </Modal>
    </Stack>
  );
}

function RepositoriesPanel(p: {
  connections: readonly Connection[]; providers: readonly Provider[]; repos: readonly Repository[]; busy: boolean;
  onRegister: (d: { connectionId: string; owner: string; name: string; purposes: readonly string[] }) => void;
  onDelete: (r: Repository) => void; onOpen: (r: Repository) => void;
  loadRemote: (connectionId: string) => Promise<readonly RemoteRepository[]>;
}) {
  const [draft, setDraft] = useState({ connectionId: "", owner: "", name: "", purposes: [] as string[] });
  const [shown, setShown] = useState(false);
  const connection = p.connections.find((c) => c.publicId === draft.connectionId);
  const problems = validateRepository(draft, connection);
  const e = (k: keyof typeof draft) => (shown ? problems[k] : undefined);
  const [remote, setRemote] = useState<readonly RemoteRepository[]>([]);
  const [loading, setLoading] = useState(false);
  const pickConnection = async (connectionId: string) => {
    setDraft({ ...draft, connectionId, owner: "", name: "", purposes: [] });
    setRemote([]);
    if (!connectionId) return;
    setLoading(true);
    setRemote(await p.loadRemote(connectionId));
    setLoading(false);
  };
  const owners = [...new Set(remote.map((r) => r.owner))];
  const names = remote.filter((r) => r.owner === draft.owner).map((r) => r.name);
  return (
    <Stack>
      <Fieldset legend="Register repository">
        <form noValidate onSubmit={(ev) => { ev.preventDefault(); setShown(true); if (!hasProblems(problems)) p.onRegister(draft); }}>
          <Stack>
            <Select label="Connection" required error={e("connectionId")} data={p.connections.map((c) => ({ value: c.publicId, label: `${c.name} (${STATE_LABEL[c.state]})` }))} value={draft.connectionId || null} onChange={(v) => void pickConnection(v ?? "")} />
            <Group grow>
              <Select label="Owner or group" required searchable error={e("owner")} disabled={loading} placeholder={loading ? "Loading…" : undefined} data={owners} value={draft.owner || null} onChange={(v) => setDraft({ ...draft, owner: v ?? "", name: "" })} />
              <Select label="Repository name" required searchable error={e("name")} disabled={!draft.owner} data={names} value={draft.name || null} onChange={(v) => setDraft({ ...draft, name: v ?? "" })} />
            </Group>
            <Checkbox.Group label="Purposes" error={e("purposes")} value={draft.purposes} onChange={(v) => setDraft({ ...draft, purposes: v })}>
              <Group mt="xs">{(connection?.scopes ?? []).map((c) => <Checkbox key={c} value={c} label={c} />)}</Group>
            </Checkbox.Group>
            <Group><Button type="submit" loading={p.busy}>Register</Button></Group>
          </Stack>
        </form>
      </Fieldset>
      <Table.ScrollContainer minWidth={600}>
        <Table striped>
          <Table.Thead><Table.Tr><Table.Th>Repository</Table.Th><Table.Th>Capabilities</Table.Th><Table.Th>Webhook</Table.Th><Table.Th>State</Table.Th><Table.Th /></Table.Tr></Table.Thead>
          <Table.Tbody>
            {p.repos.map((r) => (
              <Table.Tr key={r.publicId}>
                <Table.Td>{r.owner}/{r.name}</Table.Td>
                <Table.Td>{r.capabilities.join(", ") || "none"}</Table.Td>
                <Table.Td>{r.webhookStatus || "not requested"}</Table.Td>
                <Table.Td>{r.state}</Table.Td>
                <Table.Td><Group gap="xs" justify="end">
                  <Button size="compact-xs" variant="default" onClick={() => p.onOpen(r)}>Open</Button>
                  <Button size="compact-xs" variant="light" color="red" onClick={() => p.onDelete(r)}>Remove</Button>
                </Group></Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!p.repos.length && <Text size="sm" c="dimmed">No repositories yet.</Text>}
    </Stack>
  );
}

function CiPanel(p: {
  workflows: readonly Workflow[];
  repo: Repository; provider: Provider | undefined; bindings: readonly CiBinding[]; runs: readonly CiRun[]; binding: CiBinding | undefined; busy: boolean;
  branches: readonly Branch[]; picked: { ref: string; commitSha: string } | null;
  onSelect: (id: string) => void; onBind: (d: { ciSystem: string; pipelineRef: string }) => void; onTrigger: (d: { ref: string; commitSha: string }) => void;
}) {
  const [bind, setBind] = useState({ ciSystem: "", pipelineRef: "" });
  const [trig, setTrig] = useState({ ref: "", commitSha: "" });
  const [shown, setShown] = useState(false);
  useEffect(() => { if (p.picked) setTrig(p.picked); }, [p.picked]);
  const bp = validateBinding(bind, p.provider?.ciSystems ?? []);
  const tp = validateTrigger(trig);
  return (
    <Stack>
      <Text fw={600}>{p.repo.owner}/{p.repo.name}</Text>
      <Fieldset legend="Bind CI">
        <form noValidate onSubmit={(e) => { e.preventDefault(); setShown(true); if (!hasProblems(bp)) p.onBind(bind); }}>
          <Group align="end">
            <Select label="CI system" required error={shown ? bp.ciSystem : undefined} data={(p.provider?.ciSystems ?? []).map((s) => ({ value: s, label: s }))} value={bind.ciSystem || null} onChange={(v) => setBind({ ...bind, ciSystem: v ?? "" })} />
            {p.workflows.length
              ? <Select label="Pipeline or workflow" required searchable error={shown ? bp.pipelineRef : undefined} data={p.workflows.map((w) => ({ value: w.path.split("/").pop() ?? w.path, label: `${w.name} (${w.path})` }))} value={bind.pipelineRef || null} onChange={(v) => setBind({ ...bind, pipelineRef: v ?? "" })} />
              : <TextInput label="Pipeline or workflow" description="No workflow found in this repository." required error={shown ? bp.pipelineRef : undefined} value={bind.pipelineRef} onChange={(e) => setBind({ ...bind, pipelineRef: e.currentTarget.value })} />}
            <Button type="submit">Bind</Button>
          </Group>
        </form>
      </Fieldset>
      <Table.ScrollContainer minWidth={600}>
        <Table striped>
          <Table.Thead><Table.Tr><Table.Th>CI system</Table.Th><Table.Th>Pipeline</Table.Th><Table.Th /></Table.Tr></Table.Thead>
          <Table.Tbody>
            {p.bindings.map((b) => (
              <Table.Tr key={b.publicId}>
                <Table.Td>{b.ciSystem}</Table.Td><Table.Td>{b.pipelineRef}</Table.Td>
                <Table.Td><Button size="compact-xs" variant={p.binding?.publicId === b.publicId ? "filled" : "default"} onClick={() => p.onSelect(b.publicId)}>Runs</Button></Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!p.bindings.length && <Text size="sm" c="dimmed">No CI bound to this repository.</Text>}
      {p.binding && (
        <>
          <Fieldset legend={`Trigger ${p.binding.pipelineRef}`}>
            <form noValidate onSubmit={(e) => { e.preventDefault(); setShown(true); if (!hasProblems(tp)) p.onTrigger(trig); }}>
              <Group align="end">
                <Select label="Branch" required searchable allowDeselect={false} error={shown ? tp.ref : undefined} data={p.branches.map((b) => ({ value: b.name, label: b.protected ? `${b.name} (protected)` : b.name }))} value={trig.ref || null} onChange={(v) => setTrig({ ref: v ?? "", commitSha: p.branches.find((b) => b.name === v)?.headSha ?? p.branches.find((b) => b.name === v)?.commitSha ?? "" })} />
                <TextInput label="Commit" required error={shown ? tp.commitSha : undefined} value={trig.commitSha} onChange={(e) => setTrig({ ...trig, commitSha: e.currentTarget.value })} />
                <Button type="submit" loading={p.busy}>Trigger run</Button>
              </Group>
            </form>
          </Fieldset>
          <Table.ScrollContainer minWidth={600}>
            <Table striped>
              <Table.Thead><Table.Tr><Table.Th>Ref</Table.Th><Table.Th>Commit</Table.Th><Table.Th>State</Table.Th><Table.Th>Timeline</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {p.runs.map((r) => (
                  <Table.Tr key={r.publicId}>
                    <Table.Td>{r.ref}</Table.Td><Table.Td>{r.commitSha.slice(0, 8)}</Table.Td>
                    <Table.Td><StateBadge state={r.state} />{isTerminal(r) ? "" : " (in progress)"}</Table.Td>
                    <Table.Td><ol aria-label={`Timeline of run ${r.publicId}`} style={{ margin: 0, paddingLeft: "1.2em" }}>
                      {runTimeline(r).map((s) => <li key={`${s.state}${s.at}`}>{STATE_LABEL[s.state]} {fmtDate(s.at)}</li>)}
                    </ol></Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!p.runs.length && <Text size="sm" c="dimmed">No runs yet.</Text>}
        </>
      )}
    </Stack>
  );
}

export function CommitInspectorPanel(p: {
  repo: Repository;
  branches: readonly Branch[];
  branch: string;
  protection: BranchProtection | null;
  commits: readonly Commit[];
  hasMore: boolean;
  compareResult: CompareResult | null;
  selectedSha: string;
  commitDetail: CommitDetail | null;
  commitFiles: readonly CommitFile[];
  commitDiff: CommitDiff | null;
  commitPrs: readonly CommitPullRequest[];
  commitWorkflows: readonly WorkflowRunDetail[];
  onBranch: (b: string) => void;
  onMore: () => void;
  onCompare: (base: string, head: string) => void;
  onInspectCommit: (sha: string) => void;
  onBuild: (c: Commit) => void;
}) {
  const [baseRef, setBaseRef] = useState("");
  const [headRef, setHeadRef] = useState("");
  const [cmpShown, setCmpShown] = useState(false);
  const cmpProblems = validateCompare(baseRef, headRef);
  const branchOptions = p.branches.map((b) => ({
    value: b.name,
    label: `${b.name}${b.isDefault ? " (default)" : ""}${b.protected ? " (protected)" : ""}`
  }));

  return (
    <Stack>
      <Text fw={600}>{p.repo.owner}/{p.repo.name}</Text>
      <Group align="end">
        <Select label="Branch" allowDeselect={false} searchable data={branchOptions} value={p.branch || null} onChange={(v) => p.onBranch(v ?? "")} />
        {p.protection && (
          <Badge variant="light" color={p.protection.enforceAdmins ? "blue" : "gray"}>
            Protection: {p.protection.requiredApprovals} approvals | force push {p.protection.allowForcePushes ? "allowed" : "blocked"}
          </Badge>
        )}
      </Group>

      <Fieldset legend="Compare branches">
        <form noValidate onSubmit={(e) => { e.preventDefault(); setCmpShown(true); if (!hasProblems(cmpProblems)) p.onCompare(baseRef, headRef); }}>
          <Group align="end">
            <Select label="Base ref" required searchable error={cmpShown ? cmpProblems.base : undefined} data={branchOptions} value={baseRef || null} onChange={(v) => setBaseRef(v ?? "")} />
            <Select label="Head ref" required searchable error={cmpShown ? cmpProblems.head : undefined} data={branchOptions} value={headRef || null} onChange={(v) => setHeadRef(v ?? "")} />
            <Button type="submit" variant="default">Compare</Button>
          </Group>
        </form>
        {p.compareResult && (
          <Text size="sm" mt="xs">
            Status: {p.compareResult.status} | Ahead {p.compareResult.aheadBy} / Behind {p.compareResult.behindBy} ({p.compareResult.totalCommits} commits)
          </Text>
        )}
      </Fieldset>

      <Table.ScrollContainer minWidth={600}>
        <Table striped>
          <Table.Thead><Table.Tr><Table.Th>Commit</Table.Th><Table.Th>Message</Table.Th><Table.Th>Author</Table.Th><Table.Th>Date</Table.Th><Table.Th /></Table.Tr></Table.Thead>
          <Table.Tbody>
            {p.commits.map((c) => (
              <Table.Tr key={c.sha}>
                <Table.Td><code>{c.sha.slice(0, 8)}</code></Table.Td>
                <Table.Td>{c.message}</Table.Td>
                <Table.Td>{commitAuthorOf(c)}</Table.Td>
                <Table.Td>{fmtDate(commitDateOf(c))}</Table.Td>
                <Table.Td>
                  <Group gap="xs" justify="end">
                    <Button size="compact-xs" variant={p.selectedSha === c.sha ? "filled" : "default"} onClick={() => p.onInspectCommit(c.sha)}>Inspect</Button>
                    <Button size="compact-xs" variant="default" onClick={() => p.onBuild(c)}>Build commit</Button>
                  </Group>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!p.commits.length && <Text size="sm" c="dimmed">No commits to show for this branch.</Text>}
      {p.hasMore && <Button variant="default" w="fit-content" onClick={p.onMore}>Load older commits</Button>}

      {p.commitDetail && (
        <Fieldset legend={`Commit ${p.commitDetail.sha.slice(0, 12)}`}>
          <Stack gap="xs">
            <Text size="sm">{p.commitDetail.message}</Text>
            <Text size="xs" c="dimmed">
              +{p.commitDetail.stats.additions} / -{p.commitDetail.stats.deletions} ({p.commitDetail.stats.total} changes) | Files: {p.commitFiles.length} | PRs: {p.commitPrs.length} | Runs: {p.commitWorkflows.length}
            </Text>
            {p.commitFiles.length > 0 && (
              <Table>
                <Table.Thead><Table.Tr><Table.Th>File</Table.Th><Table.Th>Status</Table.Th><Table.Th>Changes</Table.Th></Table.Tr></Table.Thead>
                <Table.Tbody>
                  {p.commitFiles.map((f) => (
                    <Table.Tr key={f.filename}>
                      <Table.Td><code>{f.filename}</code></Table.Td>
                      <Table.Td>{f.status}</Table.Td>
                      <Table.Td>+{f.additions} / -{f.deletions}</Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            )}
            {p.commitPrs.length > 0 && (
              <Text size="sm">Linked pull requests: {p.commitPrs.map((pr) => `#${pr.number} ${pr.title} (${pr.state})`).join(", ")}</Text>
            )}
            {p.commitDiff && p.commitDiff.diff && <Code block>{p.commitDiff.diff}</Code>}
          </Stack>
        </Fieldset>
      )}
    </Stack>
  );
}

export function WorkflowExplorerPanel(p: {
  workflows: readonly Workflow[];
  workflowRuns: readonly WorkflowRunDetail[];
  selectedRunId: string;
  runJobs: readonly WorkflowJob[];
  runLogs: WorkflowLogsResult | null;
  runArtifacts: readonly WorkflowArtifact[];
  branches: readonly Branch[];
  busy: boolean;
  onSelectRun: (runId: string) => void;
  onDispatch: (workflowId: string, ref: string, inputs: Readonly<Record<string, string>>) => void;
  onRerun: (runId: string) => void;
  onRerunFailed: (runId: string) => void;
  onCancel: (runId: string) => void;
}) {
  const [draft, setDraft] = useState<WorkflowDispatchDraft>({ workflowId: "", ref: "", inputsText: "" });
  const [shown, setShown] = useState(false);
  const problems = validateWorkflowDispatch(draft, p.workflows);
  const branchOptions = p.branches.map((b) => ({ value: b.name, label: b.name }));
  const workflowOptions = p.workflows.map((w) => ({ value: w.workflowId, label: `${w.name} (${w.state})` }));

  return (
    <Stack>
      <Fieldset legend="Dispatch GitHub workflow">
        <form noValidate onSubmit={(e) => {
          e.preventDefault();
          setShown(true);
          if (!hasProblems(problems)) p.onDispatch(draft.workflowId, draft.ref, parseWorkflowInputsText(draft.inputsText));
        }}>
          <Stack>
            <Group align="end">
              <Select label="Workflow" required error={shown ? problems.workflowId : undefined} data={workflowOptions} value={draft.workflowId || null} onChange={(v) => setDraft({ ...draft, workflowId: v ?? "" })} />
              <Select label="Ref" required searchable error={shown ? problems.ref : undefined} data={branchOptions} value={draft.ref || null} onChange={(v) => setDraft({ ...draft, ref: v ?? "" })} />
            </Group>
            <Textarea label="Dispatch inputs (KEY=VALUE per line)" placeholder="env=staging" value={draft.inputsText} onChange={(e) => setDraft({ ...draft, inputsText: e.currentTarget.value })} />
            <Group><Button type="submit" loading={p.busy}>Dispatch workflow</Button></Group>
          </Stack>
        </form>
      </Fieldset>

      <Table.ScrollContainer minWidth={600}>
        <Table striped>
          <Table.Thead><Table.Tr><Table.Th>Run ID</Table.Th><Table.Th>Workflow</Table.Th><Table.Th>Branch</Table.Th><Table.Th>Status</Table.Th><Table.Th>Actions</Table.Th></Table.Tr></Table.Thead>
          <Table.Tbody>
            {p.workflowRuns.map((r) => (
              <Table.Tr key={r.runId}>
                <Table.Td><code>{r.runId}</code> (#{r.runNumber})</Table.Td>
                <Table.Td>{r.name ?? r.workflowId}</Table.Td>
                <Table.Td>{r.headBranch ?? r.headSha.slice(0, 8)}</Table.Td>
                <Table.Td>{r.status}{r.conclusion ? ` / ${r.conclusion}` : ""}</Table.Td>
                <Table.Td>
                  <Group gap="xs" justify="end">
                    <Button size="compact-xs" variant={p.selectedRunId === r.runId ? "filled" : "default"} onClick={() => p.onSelectRun(r.runId)}>Inspect</Button>
                    <Button size="compact-xs" variant="default" loading={p.busy} onClick={() => p.onRerun(r.runId)}>Rerun</Button>
                    <Button size="compact-xs" variant="default" loading={p.busy} onClick={() => p.onRerunFailed(r.runId)}>Rerun failed</Button>
                    {isWorkflowRunActive(r) && <Button size="compact-xs" variant="light" color="red" loading={p.busy} onClick={() => p.onCancel(r.runId)}>Cancel</Button>}
                  </Group>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!p.workflowRuns.length && <Text size="sm" c="dimmed">No workflow runs discovered for this repository.</Text>}

      {p.selectedRunId && (
        <Fieldset legend={`Workflow run ${p.selectedRunId}`}>
          <Stack gap="xs">
            <Text size="sm" fw={500}>Jobs ({p.runJobs.length})</Text>
            {p.runJobs.map((j) => (
              <Text key={j.jobId} size="xs">
                {j.name} [{j.jobId}]: {j.status}{j.conclusion ? ` (${j.conclusion})` : ""} — {j.steps.length} steps
              </Text>
            ))}
            <Text size="sm" fw={500}>Artifacts metadata ({p.runArtifacts.length})</Text>
            {p.runArtifacts.length > 0 && (
              <Table>
                <Table.Thead><Table.Tr><Table.Th>Artifact ID</Table.Th><Table.Th>Name</Table.Th><Table.Th>Size</Table.Th><Table.Th>Expired</Table.Th></Table.Tr></Table.Thead>
                <Table.Tbody>
                  {p.runArtifacts.map((a) => (
                    <Table.Tr key={a.artifactId}>
                      <Table.Td><code>{a.artifactId}</code></Table.Td>
                      <Table.Td>{a.name}</Table.Td>
                      <Table.Td>{formatArtifactBytes(a.sizeInBytes)}</Table.Td>
                      <Table.Td>{a.expired ? "Yes" : "No"}</Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            )}
            {p.runLogs && (
              <>
                <Text size="sm" fw={500}>Scrubbed logs {p.runLogs.truncated ? "(truncated)" : ""}</Text>
                {p.runLogs.entries.map((entry) => (
                  <Stack key={entry.name} gap={2}>
                    <Text size="xs" fw={600}>{entry.name}</Text>
                    <Code block>{entry.content}</Code>
                  </Stack>
                ))}
              </>
            )}
          </Stack>
        </Fieldset>
      )}
    </Stack>
  );
}

export function LocalGitPanel(p: {
  branches?: readonly string[];
  repo: Repository;
  status: LocalGitStatus | null;
  jobs: readonly LocalGitJobView[];
  selectedJob: LocalGitJobDetail | null;
  protectedBranches: readonly string[];
  busy: boolean;
  onEnqueue: (draft: LocalGitDraft) => void;
  onInspectJob: (jobId: string) => void;
  onRefresh: () => void;
}) {
  const [draft, setDraft] = useState<LocalGitDraft>(EMPTY_LOCAL_GIT_DRAFT);
  const [shown, setShown] = useState(false);
  const problems = validateLocalGitDraft(draft, p.protectedBranches);
  const err = (k: keyof LocalGitDraft) => (shown ? problems[k] : undefined);
  const branchNames = [...(p.branches ?? [])];

  return (
    <Stack>
      <Group justify="space-between">
        <Text fw={600}>Isolated workspace for {p.repo.owner}/{p.repo.name}</Text>
        <Button size="xs" variant="default" onClick={p.onRefresh}>Refresh status</Button>
      </Group>

      <Fieldset legend="Workspace status">
        {p.status ? (
          <Stack gap="xs">
            <Text size="sm">Workspace: <code>{p.status.workspaceId}</code> | State: {p.status.state}</Text>
            <Text size="sm">Branch: <code>{p.status.branch || "detached"}</code> | HEAD: <code>{p.status.headSha.slice(0, 12) || "none"}</code> | Worktree: {p.status.clean ? "Clean" : "Dirty"}</Text>
          </Stack>
        ) : (
          <Text size="sm" c="dimmed">Workspace not cloned yet. Enqueue a clone job below.</Text>
        )}
      </Fieldset>

      <Fieldset legend="Enqueue local Git job">
        <form noValidate onSubmit={(e) => { e.preventDefault(); setShown(true); if (!hasProblems(problems)) p.onEnqueue(draft); }}>
          <Stack>
            <Select label="Operation" allowDeselect={false} data={LOCAL_GIT_OPS.map((op) => ({ value: op, label: op }))} value={draft.operation}
              onChange={(v) => setDraft({ ...draft, operation: (v ?? "clone") as LocalGitOp })} />
            {(draft.operation === "clone" || draft.operation === "checkout" || draft.operation === "pull" || draft.operation === "commit" || draft.operation === "push") && (
              draft.createBranch && draft.operation === "checkout"
              ? <TextInput label="New branch name" error={err("branch")} value={draft.branch} onChange={(e) => setDraft({ ...draft, branch: e.currentTarget.value })} />
              : <Select label="Branch" searchable clearable error={err("branch")} data={branchNames} value={draft.branch || null} onChange={(v) => setDraft({ ...draft, branch: v ?? "" })} />
            )}
            {draft.operation === "checkout" && (
              <Checkbox label="Create branch if missing" checked={draft.createBranch} onChange={(e) => setDraft({ ...draft, createBranch: e.currentTarget.checked })} />
            )}
            {draft.operation === "compare" && (
              <Group grow>
                <Select label="Base branch" required searchable error={err("baseBranch")} data={branchNames} value={draft.baseBranch || null} onChange={(v) => setDraft({ ...draft, baseBranch: v ?? "" })} />
                <Select label="Head branch" required searchable error={err("headBranch")} data={branchNames} value={draft.headBranch || null} onChange={(v) => setDraft({ ...draft, headBranch: v ?? "" })} />
              </Group>
            )}
            {draft.operation === "commit" && (
              <>
                <TextInput label="Relative file path" required error={err("filePath")} value={draft.filePath} onChange={(e) => setDraft({ ...draft, filePath: e.currentTarget.value })} />
                <Textarea label="File content" value={draft.fileContent} onChange={(e) => setDraft({ ...draft, fileContent: e.currentTarget.value })} />
                <TextInput label="Commit message" required error={err("message")} value={draft.message} onChange={(e) => setDraft({ ...draft, message: e.currentTarget.value })} />
              </>
            )}
            <Group><Button type="submit" loading={p.busy}>Queue local Git job</Button></Group>
          </Stack>
        </form>
      </Fieldset>

      <Table.ScrollContainer minWidth={600}>
        <Table striped>
          <Table.Thead><Table.Tr><Table.Th>Job ID</Table.Th><Table.Th>Operation</Table.Th><Table.Th>Status</Table.Th><Table.Th>Branch</Table.Th><Table.Th>Updated</Table.Th><Table.Th /></Table.Tr></Table.Thead>
          <Table.Tbody>
            {p.jobs.map((j) => (
              <Table.Tr key={j.jobId}>
                <Table.Td><code>{j.jobId}</code></Table.Td>
                <Table.Td>{j.operation}</Table.Td>
                <Table.Td>{j.status}</Table.Td>
                <Table.Td>{j.result?.branch ?? j.params?.branch ?? "-"}</Table.Td>
                <Table.Td>{fmtDate(j.updatedAt)}</Table.Td>
                <Table.Td><Button size="compact-xs" variant="default" onClick={() => p.onInspectJob(j.jobId)}>Logs</Button></Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!p.jobs.length && <Text size="sm" c="dimmed">No local Git jobs queued yet.</Text>}

      {p.selectedJob && (
        <Fieldset legend={`Job ${p.selectedJob.job.jobId} (${p.selectedJob.job.status})`}>
          <Stack gap="xs">
            {p.selectedJob.job.errorMessage && <Text size="sm" c="red">{p.selectedJob.job.errorMessage}</Text>}
            {p.selectedJob.job.result?.patch && <Code block>{p.selectedJob.job.result.patch}</Code>}
            {p.selectedJob.logs.map((l) => (
              <Code key={l.logId} block>[{l.seq}] {l.stream}: {l.chunk}</Code>
            ))}
          </Stack>
        </Fieldset>
      )}
    </Stack>
  );
}

export function WebhookDlqPanel(p: {
  items: readonly DeadLetterItem[];
  busy: boolean;
  onReplay: (id: string) => void;
  onRefresh: () => void;
}) {
  return (
    <Stack>
      <Group justify="space-between">
        <Text fw={600}>Webhook dead-letter queue</Text>
        <Button size="xs" variant="default" onClick={p.onRefresh}>Refresh DLQ</Button>
      </Group>
      <Table.ScrollContainer minWidth={600}>
        <Table striped>
          <Table.Thead><Table.Tr><Table.Th>ID</Table.Th><Table.Th>Delivery</Table.Th><Table.Th>Event</Table.Th><Table.Th>Attempts</Table.Th><Table.Th>Last error</Table.Th><Table.Th>Dead-lettered</Table.Th><Table.Th /></Table.Tr></Table.Thead>
          <Table.Tbody>
            {p.items.map((item) => (
              <Table.Tr key={item.id}>
                <Table.Td><code>{item.id}</code></Table.Td>
                <Table.Td><code>{item.deliveryId}</code></Table.Td>
                <Table.Td>{item.eventType}</Table.Td>
                <Table.Td>{item.attempts}</Table.Td>
                <Table.Td>{item.lastError}</Table.Td>
                <Table.Td>{fmtDate(item.deadLetteredAt)}</Table.Td>
                <Table.Td><Button size="compact-xs" variant="default" loading={p.busy} onClick={() => p.onReplay(item.id)}>Replay</Button></Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!p.items.length && <Text size="sm" c="dimmed">No dead-lettered webhooks.</Text>}
    </Stack>
  );
}
