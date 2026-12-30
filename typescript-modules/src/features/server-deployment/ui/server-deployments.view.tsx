"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Anchor, Badge, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { RefInput } from "../../../shared/ui/ref-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { ServerDeploymentHttpAdapter } from "../adapter/server-deployment.adapter";
import { DEPLOY_SOURCES, EMPTY_APP, PATHS, POLL_MS, appErrors, type App, type AppForm, type Commit, type DeploySource, type Release, type Repository, type Server } from "../models/server-deployment.model";
import { AppDomain } from "./app-domain";
import { ServerConnections } from "./server-connections";
import { LogBox, statusColor } from "./status";

const enc = encodeURIComponent;
const commitOptions = (commits: Commit[]) => commits.map((c) => ({ value: c.sha, label: `${c.sha.slice(0, 8)} ${c.message.split("\n")[0]}` }));

function AppCard({ api, app, onChanged }: Readonly<{ api: ServerDeploymentHttpAdapter; app: App; onChanged: () => void }>) {
  const [open, setOpen] = useState(false);
  const [releases, setReleases] = useState<Release[]>([]);
  const [release, setRelease] = useState<Release | null>(null);
  const [commits, setCommits] = useState<Commit[]>([]);
  const [commit, setCommit] = useState("");
  const [source, setSource] = useState<DeploySource>("commit");
  const [runId, setRunId] = useState("");
  const [runtime, setRuntime] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const root = `${PATHS.apps}/${enc(app.id)}`;

  const act = useCallback(async (work: () => Promise<unknown>) => {
    setBusy(true);
    setError("");
    try { await work(); } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }, []);

  const load = useCallback(async (releaseId?: string) => {
    const rows = await api.list<Release>(`${root}/releases`);
    setReleases(rows);
    const id = releaseId ?? rows[0]?.id;
    if (id) setRelease(await api.read<Release>(`${PATHS.releases}/${enc(id)}`));
  }, [api, root]);

  useEffect(() => {
    if (!open) return;
    void act(async () => {
      await load();
      setCommits(await api.list<Commit>(`${PATHS.repositories}/${enc(app.repositoryId)}/commits`));
    });
  }, [open, api, app.repositoryId, load, act]);

  const deploying = release?.status === "DEPLOYING";
  useEffect(() => {
    if (!open || !deploying || !release) return;
    const timer = setTimeout(() => void load(release.id).then(onChanged).catch((e: Error) => setError(e.message)), POLL_MS);
    return () => clearTimeout(timer);
  }, [open, deploying, release, load, onChanged]);

  const chosen = source === "image" ? runId.trim() : commit;
  const start = (path: "deploy" | "rollback", body: object) => void act(async () => {
    const next = await api.post<Release>(`${root}/${path}`, body);
    setRuntime(null);
    await load(next.id);
    onChanged();
  });

  return (
    <Paper withBorder p={UI_SPACE.lg}>
      <Stack gap={UI_SPACE.sm}>
        <Group justify="space-between" wrap="wrap" gap={UI_SPACE.sm}>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <Text fw={600}>{app.name}</Text>
            <Badge color={statusColor(app.status)}>{app.status}</Badge>
            {app.liveCommit && <Anchor size="sm" href={app.url} target="_blank" rel="noopener noreferrer">{app.url}</Anchor>}
            {app.certExpiresAt && <Text size="sm" c="dimmed">Certificate expires {new Date(app.certExpiresAt).toLocaleDateString()}</Text>}
          </Group>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact intent="secondary" onClick={() => setOpen(!open)}>{open ? "Hide" : "Manage"}</AppButton>
            <AppButton compact intent="danger" disabled={app.status === "DEPLOYING"} loading={busy} confirmTitle="Remove application" confirmLabel="Remove" confirmMessage={`Stop ${app.name}, delete its containers, images and web server site from the server?`} onClick={() => void act(async () => { await api.remove(root); onChanged(); })}>Remove</AppButton>
          </Group>
        </Group>
        {error && <NoticeAlert notice={{ ok: false, text: error }} />}
        {open && (
          <Stack gap={UI_SPACE.sm}>
            <Group align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
              <AppSelect label="What to deploy" allowDeselect={false} data={DEPLOY_SOURCES} value={source} onChange={(v) => setSource((v ?? "commit") as DeploySource)} />
              {source === "commit"
                ? <AppSelect label="Commit" required searchable data={commitOptions(commits)} value={commit || null} onChange={(v) => setCommit(v ?? "")} />
                : <RefInput label="Deployment ID of the built image" required value={runId} onChange={(e) => setRunId(e.currentTarget.value)} />}
              <AppButton disabled={!chosen || deploying} loading={busy} confirmTitle="Deploy" confirmLabel="Deploy" confirmMessage={`Deploy ${source === "image" ? `the image of ${chosen}` : chosen.slice(0, 8)} to ${app.name}?`} onClick={() => start("deploy", source === "image" ? { source, runId: chosen } : { source, commitSha: chosen })}>Deploy</AppButton>
              <AppButton intent="secondary" disabled={!app.liveCommit} loading={busy} onClick={() => void act(async () => setRuntime((await api.read<{ log: string }>(`${root}/logs`)).log))}>{runtime === null ? "Show application logs" : "Refresh application logs"}</AppButton>
            </Group>
            {runtime !== null && <LogBox text={runtime} />}
            {releases.map((r) => (
              <Group key={r.id} gap={UI_SPACE.sm} wrap="wrap">
                <Badge color={statusColor(r.status)}>{r.status}</Badge>
                <Text size="sm">{r.commitSha.slice(0, 8)}{r.source === "image" ? " (built image)" : ""}{r.rollback ? " (rollback)" : ""} {new Date(r.createdAt).toLocaleString()}</Text>
                <AppButton compact intent="subtle" onClick={() => void act(() => load(r.id))}>Deploy log</AppButton>
                {r.status === "SUPERSEDED" && <AppButton compact intent="secondary" disabled={deploying} confirmTitle="Roll back" confirmLabel="Roll back" confirmMessage={`Switch ${app.name} back to ${r.commitSha.slice(0, 8)}?`} onClick={() => start("rollback", { releaseId: r.id })}>Roll back</AppButton>}
              </Group>
            ))}
            {release?.failure && <NoticeAlert notice={{ ok: false, text: release.failure }} />}
            {release && <LogBox text={release.log ?? ""} />}
            {app.hostname && <AppDomain api={api} appId={app.id} onChanged={onChanged} />}
          </Stack>
        )}
      </Stack>
    </Paper>
  );
}

export function ServerDeploymentsView({ token, baseUrl, onSignIn }: Readonly<{ token: string; baseUrl: string; onSignIn: () => void }>) {
  const api = useMemo(() => new ServerDeploymentHttpAdapter(baseUrl, token), [baseUrl, token]);
  const [apps, setApps] = useState<App[]>([]);
  const [servers, setServers] = useState<Server[]>([]);
  const [repositories, setRepositories] = useState<Repository[]>([]);
  const [commits, setCommits] = useState<Commit[]>([]);
  const [form, setForm] = useState<AppForm>(EMPTY_APP);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const fail = useCallback((e: Error) => setError(e.message), []);
  const reload = useCallback(() => { api.list<App>(PATHS.apps).then(setApps).catch(fail); }, [api, fail]);
  const refreshChoices = useCallback(() => {
    api.list<Server>(PATHS.servers).then(setServers).catch(fail);
    api.list<Repository>(PATHS.repositories).then(setRepositories).catch(fail);
  }, [api, fail]);

  useEffect(() => { if (token) { reload(); refreshChoices(); } }, [token, reload, refreshChoices]);
  useEffect(() => {
    setCommits([]);
    if (!form.repositoryId) return;
    let current = true;
    const branch = form.branch ? `?branch=${enc(form.branch)}` : "";
    api.list<Commit>(`${PATHS.repositories}/${enc(form.repositoryId)}/commits${branch}`)
      .then((rows) => { if (current) { setCommits(rows); setForm((f) => ({ ...f, commitSha: rows[0]?.sha ?? "" })); } })
      .catch((e: Error) => { if (current) fail(e); });
    return () => { current = false; };
  }, [api, form.repositoryId, form.branch, fail]);

  if (!token) return <SignInRequired title="Server deployments" onSignIn={onSignIn} />;

  const errors = appErrors(form);
  const edit = (patch: Partial<AppForm>) => setForm((f) => ({ ...f, ...patch }));
  const text = (key: "name" | "containerPort" | "hostname" | "dockerfile", label: string, required: boolean, description?: string) => (
    <AppTextInput label={label} required={required} description={description} value={form[key]} error={form[key] ? errors[key] : undefined} onChange={(e) => edit({ [key]: e.currentTarget.value })} />
  );

  const submit = async () => {
    setBusy(true);
    setError("");
    const { branch: _branch, containerPort, ...rest } = form;
    try {
      await api.post(PATHS.apps, { ...rest, containerPort: Number(containerPort) });
      setForm(EMPTY_APP);
      reload();
    } catch (e) {
      fail(e as Error);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Stack gap={16}>
      <ServerConnections token={token} baseUrl={baseUrl} onChanged={refreshChoices} />
      <SectionHeader title="Deploy to a server" subtitle="The repository is built with docker on your server and published through the web server of that server." actions={<AppButton intent="secondary" onClick={() => { refreshChoices(); reload(); }}>Refresh</AppButton>} />
      {error && <NoticeAlert notice={{ ok: false, text: error }} onClose={() => setError("")} />}
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <AppSelect label="Server" required emptyMessage="Add a server and confirm its fingerprint first" data={servers.filter((s) => s.trusted).map((s) => ({ value: s.id, label: `${s.name} (${s.host})` }))} value={form.serverId || null} onChange={(v) => edit({ serverId: v ?? "" })} />
        <AppSelect label="Repository" required searchable emptyMessage="Connect a repository under Source control" data={repositories.map((r) => ({ value: r.repositoryId, label: `${r.owner}/${r.name}` }))} value={form.repositoryId || null} onChange={(v) => { const r = repositories.find((x) => x.repositoryId === v); edit({ repositoryId: v ?? "", commitSha: "", branch: r?.defaultBranch ?? "", name: r?.name.toLowerCase().replace(/[^a-z0-9-]/g, "-") ?? "" }); }} />
        <AppSelect label="Commit" required searchable emptyMessage="Choose a repository first" data={commitOptions(commits)} value={form.commitSha || null} onChange={(v) => edit({ commitSha: v ?? "" })} />
        {text("name", "Application name", true)}
        {text("containerPort", "Port the application listens on", true)}
        {text("hostname", "Hostname for the URL", false, "Empty uses the server address. Point DNS at the server first.")}
        {text("dockerfile", "Dockerfile path", false, "Empty uses Dockerfile at the repository root.")}
      </SimpleGrid>
      <Group justify="flex-end">
        <AppButton loading={busy} disabled={Object.keys(errors).length > 0} confirmTitle="Deploy to server" confirmLabel="Deploy" confirmMessage={`Build and publish ${form.name} on the selected server?`} onClick={() => void submit()}>Deploy</AppButton>
      </Group>
      {apps.map((a) => <AppCard key={a.id} api={api} app={a} onChanged={reload} />)}
    </Stack>
  );
}
