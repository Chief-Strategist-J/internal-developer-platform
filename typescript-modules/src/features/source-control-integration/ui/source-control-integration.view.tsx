"use client";

import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Checkbox, Fieldset, Group, Modal, Select, Stack, Table, Tabs, Text, TextInput } from "@mantine/core";
import { SecretsManagementHttpAdapter } from "../../secrets-management/index";
import { SourceControlHttpAdapter } from "../adapter/source-control-integration.adapter";
import {
  ACTION_LABEL, ACTION_WARNING, Branch, CiBinding, Commit, CiRun, Connection, ConnectionAction, ConnectionState, Provider, Repository, RunState,
  ScmError, STATE_COLOR, STATE_GLYPH, STATE_LABEL
} from "../models/source-control-integration.model";
import { actionsFor, hasProblems, isTerminal, mergeById, providerOf, runTimeline, validateBinding, validateRepository, validateTrigger } from "../controller/source-control-integration.controller";
import { ConnectionWizard } from "./source-control-integration.wizard";

export function StateBadge({ state }: { state: ConnectionState | RunState }) {
  return <Badge variant="light" color={STATE_COLOR[state]}><span aria-hidden="true">{STATE_GLYPH[state]} </span>{STATE_LABEL[state]}</Badge>;
}

type Notice = { ok: boolean; text: string } | null;
const date = (v: string) => (v ? new Date(v).toLocaleString() : "never");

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
  const [commits, setCommits] = useState<Commit[]>([]);
  const [nextCommits, setNextCommits] = useState("");
  const [picked, setPicked] = useState<{ ref: string; commitSha: string } | null>(null);
  const [pending, setPending] = useState<{ connection: Connection; action: ConnectionAction } | null>(null);
  const [notice, setNotice] = useState<Notice>(null);
  const [busy, setBusy] = useState(false);

  const fail = (e: ScmError) => setNotice({ ok: false, text: e.message });
  const conn = connections.find((c) => c.publicId === selectedConn);
  const repo = repos.find((r) => r.publicId === selectedRepo);
  const binding = bindings.find((b) => b.publicId === selectedBinding);

  const loadAll = useCallback(async () => {
    if (!token) return;
    const [p, c, r, s] = await Promise.all([api.providers(token), api.connections(token), api.repositories(token), secretsApi.list(token)]);
    if (!p.success) return setNotice({ ok: false, text: p.error.message });
    setProviders(p.data);
    if (c.success) setConnections(c.data); else fail(c.error);
    if (r.success) setRepos(r.data); else fail(r.error);
    // Only active secrets can back a credential.
    if (s.success) setSecretPaths(s.data.items.filter((x) => x.state === "active").map((x) => x.path));
  }, [api, secretsApi, token]);
  useEffect(() => { void loadAll(); }, [loadAll]);

  useEffect(() => {
    if (!token || !repo) { setBindings([]); return; }
    void api.ciBindings(token, repo.publicId).then((r) => (r.success ? setBindings(r.data) : fail(r.error)));
  }, [api, token, repo?.publicId]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (!token || !repo) { setBranches([]); setBranch(""); return; }
    void api.branches(token, repo.publicId).then((r) => {
      if (!r.success) return fail(r.error);
      setBranches(r.data);
      setBranch((r.data.find((b) => b.isDefault) ?? r.data[0])?.name ?? "");
    });
  }, [api, token, repo?.publicId]); // eslint-disable-line react-hooks/exhaustive-deps
  const loadCommits = useCallback(async (cursor = "") => {
    if (!token || !repo || !branch) { setCommits([]); setNextCommits(""); return; }
    const r = await api.commits(token, repo.publicId, branch, cursor);
    if (!r.success) return fail(r.error);
    setCommits((cs) => (cursor ? [...cs, ...r.data.items] : [...r.data.items]));
    setNextCommits(r.data.nextCursor);
  }, [api, token, repo?.publicId, branch]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { void loadCommits(); }, [loadCommits]);
  useEffect(() => {
    if (!token || !binding) { setRuns([]); return; }
    void api.runs(token, binding).then((r) => (r.success ? setRuns(r.data) : fail(r.error)));
  }, [api, token, binding?.publicId]); // eslint-disable-line react-hooks/exhaustive-deps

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
                      <Table.Td>{date(c.lastVerifiedAt)}</Table.Td>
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
            <HistoryPanel repo={repo} branches={branches} branch={branch} commits={commits} hasMore={Boolean(nextCommits)}
              onBranch={setBranch} onMore={() => void loadCommits(nextCommits)}
              onBuild={(c) => { setPicked({ ref: branch, commitSha: c.sha }); setNotice({ ok: true, text: `Commit ${c.sha.slice(0, 8)} selected. Open CI and runs to build it.` }); }} />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="ci" pt="md">
          {!repo ? <Text size="sm" c="dimmed">Open a repository from the Repositories tab to manage its CI.</Text> : (
            <CiPanel repo={repo} provider={providerOf(providers, connections.find((c) => c.publicId === repo.connectionId)?.providerType ?? "")}
              bindings={bindings} runs={runs} binding={binding} busy={busy} branches={branches} picked={picked} onSelect={setSelectedBinding}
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
          )}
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
}) {
  const [draft, setDraft] = useState({ connectionId: "", owner: "", name: "", purposes: [] as string[] });
  const [shown, setShown] = useState(false);
  const connection = p.connections.find((c) => c.publicId === draft.connectionId);
  const provider = providerOf(p.providers, connection?.providerType ?? "");
  const problems = validateRepository(draft, connection, provider);
  const e = (k: keyof typeof draft) => (shown ? problems[k] : undefined);
  return (
    <Stack>
      <Fieldset legend="Register repository">
        <form noValidate onSubmit={(ev) => { ev.preventDefault(); setShown(true); if (!hasProblems(problems)) p.onRegister(draft); }}>
          <Stack>
            <Select label="Connection" required error={e("connectionId")} data={p.connections.map((c) => ({ value: c.publicId, label: `${c.name} (${STATE_LABEL[c.state]})` }))} value={draft.connectionId || null} onChange={(v) => setDraft({ ...draft, connectionId: v ?? "", purposes: [] })} />
            <Group grow>
              <TextInput label="Owner or group" required error={e("owner")} value={draft.owner} onChange={(ev) => setDraft({ ...draft, owner: ev.currentTarget.value })} />
              <TextInput label="Repository name" required error={e("name")} value={draft.name} onChange={(ev) => setDraft({ ...draft, name: ev.currentTarget.value })} />
            </Group>
            <Checkbox.Group label="Purposes" error={e("purposes")} value={draft.purposes} onChange={(v) => setDraft({ ...draft, purposes: v })}>
              <Group mt="xs">{(provider?.capabilities ?? []).map((c) => <Checkbox key={c} value={c} label={c} />)}</Group>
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
                  <Button size="compact-xs" variant="default" onClick={() => p.onOpen(r)}>CI</Button>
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
            <TextInput label="Pipeline or workflow" required error={shown ? bp.pipelineRef : undefined} value={bind.pipelineRef} onChange={(e) => setBind({ ...bind, pipelineRef: e.currentTarget.value })} />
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
                <Select label="Branch" required searchable allowDeselect={false} error={shown ? tp.ref : undefined} data={p.branches.map((b) => ({ value: b.name, label: b.protected ? `${b.name} (protected)` : b.name }))} value={trig.ref || null} onChange={(v) => setTrig({ ref: v ?? "", commitSha: p.branches.find((b) => b.name === v)?.headSha ?? "" })} />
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
                      {runTimeline(r).map((s) => <li key={`${s.state}${s.at}`}>{STATE_LABEL[s.state]} {date(s.at)}</li>)}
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

function HistoryPanel(p: {
  repo: Repository; branches: readonly Branch[]; branch: string; commits: readonly Commit[]; hasMore: boolean;
  onBranch: (b: string) => void; onMore: () => void; onBuild: (c: Commit) => void;
}) {
  return (
    <Stack>
      <Text fw={600}>{p.repo.owner}/{p.repo.name}</Text>
      <Select label="Branch" allowDeselect={false} searchable data={p.branches.map((b) => ({ value: b.name, label: `${b.name}${b.isDefault ? " (default)" : ""}${b.protected ? " (protected)" : ""}` }))} value={p.branch || null} onChange={(v) => p.onBranch(v ?? "")} />
      <Table.ScrollContainer minWidth={600}>
  <Table striped>
          <Table.Thead><Table.Tr><Table.Th>Commit</Table.Th><Table.Th>Message</Table.Th><Table.Th>Author</Table.Th><Table.Th>Date</Table.Th><Table.Th>Running in</Table.Th><Table.Th /></Table.Tr></Table.Thead>
          <Table.Tbody>
            {p.commits.map((c) => (
              <Table.Tr key={c.sha}>
                <Table.Td><code>{c.sha.slice(0, 8)}</code></Table.Td><Table.Td>{c.message}</Table.Td><Table.Td>{c.author}</Table.Td><Table.Td>{date(c.committedAt)}</Table.Td>
                <Table.Td>{c.deployedTo.length ? c.deployedTo.join(", ") : "nowhere"}</Table.Td>
                <Table.Td><Button size="compact-xs" variant="default" onClick={() => p.onBuild(c)}>Build this commit</Button></Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!p.commits.length && <Text size="sm" c="dimmed">No commits to show for this branch.</Text>}
      {p.hasMore && <Button variant="default" w="fit-content" onClick={p.onMore}>Load older commits</Button>}
    </Stack>
  );
}
