"use client";

import { useCallback, useEffect } from "react";
import { Anchor, Badge, Group, Paper, SimpleGrid, Stack, Tabs, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { RefInput } from "../../../shared/ui/ref-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import type { ServerDeploymentController } from "../controller/server-deployment.controller";
import { DEPLOY_SOURCES, POLL_MS, RUNTIME_LABELS, TRUNCATED, appErrors, oneImage, type App, type Commit, type DeploySource } from "../models/server-deployment.model";
import type { ServerDeploymentState } from "../state/server-deployment.state";
import { AgentsCollectorsPanel } from "./agents-collectors-panel";
import { AppDomain } from "./app-domain";
import { JobsAuditPanel } from "./jobs-audit-panel";
import { MonitoringPanel } from "./monitoring-panel";
import { ServerConnections, useServerDeployment } from "./server-connections";
import { LogBox, statusColor } from "./status";
import { useOpsAdapter } from "./use-ops";

const commitOptions = (commits: readonly Commit[]) => commits.map((c) => ({ value: c.sha, label: `${c.sha.slice(0, 8)} ${c.message.split("\n")[0]}` }));

function AppCard({ state, controller, app }: Readonly<{ state: ServerDeploymentState; controller: ServerDeploymentController; app: App }>) {
  const card = state.card(app.id);
  const { open, releases, truncated, release, commits, commit, runId, image, runtime } = card;
  // An application made from an image has no repository to build from.
  const source: DeploySource = app.repositoryId ? card.source : "image";
  const busy = state.busy[app.id];
  const error = state.errors[app.id];
  const deploying = release?.status === "DEPLOYING";
  const live = app.status === "LIVE" || Boolean(app.liveCommit);

  useEffect(() => { if (open) void controller.openCard(app); }, [open, controller, app.id]);
  useEffect(() => {
    if (!open || !deploying || !release) return;
    const timer = setTimeout(() => void controller.loadRelease(app.id, release.id).then(() => controller.loadApps()), POLL_MS);
    return () => clearTimeout(timer);
  }, [open, deploying, release, controller, app.id]);

  const chosen = source === "commit" ? commit : oneImage(image, runId) ? image.trim() || runId.trim() : "";

  return (
    <Paper withBorder p={UI_SPACE.lg}>
      <Stack gap={UI_SPACE.sm}>
        <Group justify="space-between" wrap="wrap" gap={UI_SPACE.sm}>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <Text fw={600}>{app.name}</Text>
            <Badge color={statusColor(app.status)}>{app.status}</Badge>
            {app.runtime && <Badge color={THEME_STATUS_COLOR.info}>{RUNTIME_LABELS[app.runtime]}</Badge>}
            {live && <Anchor size="sm" href={app.url} target="_blank" rel="noopener noreferrer">{app.url}</Anchor>}
            {app.certExpiresAt && <Text size="sm" c="dimmed">Certificate expires {new Date(app.certExpiresAt).toLocaleDateString()}</Text>}
          </Group>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact intent="secondary" onClick={() => controller.editCard(app.id, { open: !open })}>{open ? "Hide" : "Manage"}</AppButton>
            <AppButton compact intent="danger" disabled={app.status === "DEPLOYING"} loading={busy} confirmTitle="Remove application" confirmLabel="Remove" confirmMessage={`Stop ${app.name}, delete its containers, images and web server site from the server?`} onClick={() => void controller.removeApp(app.id)}>Remove</AppButton>
          </Group>
        </Group>
        {error && <NoticeAlert notice={{ ok: false, text: error }} />}
        {open && (
          <Stack gap={UI_SPACE.sm}>
            <Group align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
              <AppSelect label="What to deploy" allowDeselect={false} data={app.repositoryId ? DEPLOY_SOURCES : DEPLOY_SOURCES.filter((o) => o.value === "image")} value={source} onChange={(v) => controller.editCard(app.id, { source: (v ?? "commit") as DeploySource })} />
              {source === "commit"
                ? <AppSelect label="Commit" required searchable data={commitOptions(commits)} value={commit || null} onChange={(v) => controller.editCard(app.id, { commit: v ?? "" })} />
                : (
                  <>
                    <AppTextInput label="Image reference" description="With a tag or digest. Leave empty when choosing a deployment." value={image} onChange={(e) => controller.editCard(app.id, { image: e.currentTarget.value })} />
                    <RefInput label="Deployment ID of the built image" value={runId} onChange={(e) => controller.editCard(app.id, { runId: e.currentTarget.value })} />
                  </>
                )}
              <AppButton disabled={!chosen || deploying} loading={busy} confirmTitle="Deploy" confirmLabel="Deploy" confirmMessage={`Deploy ${source === "image" ? `the image ${chosen}` : chosen.slice(0, 8)} to ${app.name}?`} onClick={() => void controller.start(app.id, "deploy", source === "commit" ? { source, commitSha: commit } : image.trim() ? { source, image: image.trim() } : { source, runId: runId.trim() })}>Deploy</AppButton>
              <AppButton intent="secondary" disabled={!live} loading={busy} onClick={() => void controller.readRuntimeLog(app.id)}>{runtime === null ? "Show application logs" : "Refresh application logs"}</AppButton>
            </Group>
            {runtime !== null && <LogBox text={runtime} />}
            {truncated && <Text size="sm" c="dimmed">{TRUNCATED}</Text>}
            {releases.map((r) => (
              <Group key={r.id} gap={UI_SPACE.sm} wrap="wrap">
                <Badge color={statusColor(r.status)}>{r.status}</Badge>
                <Text size="sm">{r.commitSha.slice(0, 8) || r.image}{r.source === "image" ? " (image)" : ""}{r.runtime ? `, ${RUNTIME_LABELS[r.runtime]}` : ""}{r.rollback ? " (rollback)" : ""} {new Date(r.createdAt).toLocaleString()}</Text>
                <AppButton compact intent="subtle" onClick={() => void controller.loadRelease(app.id, r.id)}>Deploy log</AppButton>
                {r.status === "SUPERSEDED" && <AppButton compact intent="secondary" disabled={deploying} confirmTitle="Roll back" confirmLabel="Roll back" confirmMessage={`Switch ${app.name} back to ${r.commitSha.slice(0, 8) || r.image}?`} onClick={() => void controller.start(app.id, "rollback", { releaseId: r.id })}>Roll back</AppButton>}
              </Group>
            ))}
            {release?.failure && <NoticeAlert notice={{ ok: false, text: release.failure }} />}
            {release && <LogBox text={release.log ?? ""} />}
            {app.hostname && <AppDomain state={state} controller={controller} appId={app.id} />}
          </Stack>
        )}
      </Stack>
    </Paper>
  );
}

export function ServerDeploymentsView({ token, baseUrl, onSignIn }: Readonly<{ token: string; baseUrl: string; onSignIn: () => void }>) {
  const { state, controller } = useServerDeployment(baseUrl, token);
  const ops = useOpsAdapter(baseUrl, token);
  const { apps, servers, repositories, formCommits, appForm: form } = state;
  const refreshChoices = useCallback(() => { if (token) controller.loadChoices(); }, [controller, token]);

  useEffect(() => { if (token) { void controller.loadApps(); controller.loadChoices(); } }, [token, controller]);
  useEffect(() => { void controller.loadFormCommits(); }, [controller, form.repositoryId, form.branch]);

  if (!token) return <SignInRequired title="Server deployments" onSignIn={onSignIn} />;

  const errors = appErrors(form);
  const text = (key: "name" | "containerPort" | "hostname" | "dockerfile", label: string, required: boolean, description?: string) => (
    <AppTextInput label={label} required={required} description={description} value={form[key]} error={form[key] ? errors[key] : undefined} onChange={(e) => controller.editApp({ [key]: e.currentTarget.value })} />
  );

  return (
    <Tabs defaultValue="deployments">
      <Tabs.List mb={UI_SPACE.lg}>
        <Tabs.Tab value="deployments">Deployments &amp; Servers</Tabs.Tab>
        <Tabs.Tab value="monitoring">Monitoring</Tabs.Tab>
        <Tabs.Tab value="agents">Agents &amp; Collectors</Tabs.Tab>
        <Tabs.Tab value="jobs">Jobs &amp; Audit</Tabs.Tab>
      </Tabs.List>

      <Tabs.Panel value="deployments">
        <Stack gap={UI_SPACE.lg}>
          <ServerConnections token={token} baseUrl={baseUrl} onChanged={refreshChoices} />
          <SectionHeader title="Deploy to a server" subtitle="Build a repository on your server, or send an existing image; it is published through the web server of that server." actions={<AppButton intent="secondary" onClick={() => { controller.loadChoices(); void controller.loadApps(); }}>Refresh</AppButton>} />
          {["apps", "create", "servers"].map((scope) => state.errors[scope] && <NoticeAlert key={scope} notice={{ ok: false, text: state.errors[scope]! }} onClose={() => controller.dismiss(scope)} />)}
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <AppSelect label="Server" required emptyMessage="Add a server and confirm its fingerprint first" data={servers.filter((s) => s.trusted).map((s) => ({ value: s.id, label: `${s.name} (${s.host})${s.kubernetes ? `, ${RUNTIME_LABELS.kubernetes}` : ""}` }))} value={form.serverId || null} onChange={(v) => controller.editApp({ serverId: v ?? "" })} />
            <AppSelect label="What to deploy" allowDeselect={false} data={DEPLOY_SOURCES} value={form.source} onChange={(v) => controller.editApp({ source: (v ?? "commit") as DeploySource })} />
            {form.source === "commit" ? (
              <>
                <AppSelect label="Repository" required searchable emptyMessage="Connect a repository under Source control" data={repositories.map((r) => ({ value: r.repositoryId, label: `${r.owner}/${r.name}` }))} value={form.repositoryId || null} onChange={(v) => { const r = repositories.find((x) => x.repositoryId === v); controller.editApp({ repositoryId: v ?? "", commitSha: "", branch: r?.defaultBranch ?? "", name: r?.name.toLowerCase().replace(/[^a-z0-9-]/g, "-") ?? "" }); }} />
                <AppSelect label="Commit" required searchable emptyMessage="Choose a repository first" data={commitOptions(formCommits)} value={form.commitSha || null} onChange={(v) => controller.editApp({ commitSha: v ?? "" })} />
              </>
            ) : (
              <>
                <AppTextInput label="Image reference" description="With a tag or digest. Leave empty when choosing a deployment." value={form.image} error={form.image ? errors.image : undefined} onChange={(e) => controller.editApp({ image: e.currentTarget.value })} />
                <RefInput label="Deployment ID of the built image" value={form.runId} error={form.runId ? errors.image : undefined} onChange={(e) => controller.editApp({ runId: e.currentTarget.value })} />
              </>
            )}
            {text("name", "Application name", true)}
            {text("containerPort", "Port the application listens on", true)}
            {text("hostname", "Hostname for the URL", false, "Empty uses the server address. Point DNS at the server first.")}
            {form.source === "commit" && text("dockerfile", "Dockerfile path", false, "Empty uses Dockerfile at the repository root.")}
          </SimpleGrid>
          <Group justify="flex-end">
            <AppButton loading={state.busy["create"]} disabled={Object.keys(errors).length > 0} confirmTitle="Deploy to server" confirmLabel="Deploy" confirmMessage={`Build and publish ${form.name} on the selected server?`} onClick={() => void controller.createApp()}>Deploy</AppButton>
          </Group>
          {state.appsTruncated && <Text size="sm" c="dimmed">{TRUNCATED}</Text>}
          {apps.map((a) => <AppCard key={a.id} state={state} controller={controller} app={a} />)}
        </Stack>
      </Tabs.Panel>

      <Tabs.Panel value="monitoring">
        <MonitoringPanel ops={ops} servers={servers} />
      </Tabs.Panel>

      <Tabs.Panel value="agents">
        <AgentsCollectorsPanel ops={ops} servers={servers} />
      </Tabs.Panel>

      <Tabs.Panel value="jobs">
        <JobsAuditPanel ops={ops} />
      </Tabs.Panel>
    </Tabs>
  );
}
