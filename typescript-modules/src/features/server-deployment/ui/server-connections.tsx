"use client";

import { FormPage } from "../../../shared/ui/form-page";
import { useEffect, useMemo, useState } from "react";
import { Badge, Code, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppSwitch, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { ServerDeploymentHttpAdapter } from "../adapter/server-deployment.adapter";
import { ServerDeploymentController } from "../controller/server-deployment.controller";
import { EMPTY_SERVER, TRUNCATED, RUNTIME_LABELS, WEB_SERVERS, serverErrors, type WebServer } from "../models/server-deployment.model";
import { ServerDeploymentState } from "../state/server-deployment.state";
import { ServerApplicationsPanel } from "./server-applications-panel";
import { ServerConnectionsPanel } from "./server-connections-panel";
import { ServerDiscoveryPanel } from "./server-discovery-panel";
import { ServerSettings } from "./server-settings";
import { SetupRuns } from "./setup-runs";
import { useOpsAdapter } from "./use-ops";

/** One state and controller per mounted screen; a new token or base URL starts clean. */
export function useServerDeployment(baseUrl: string, token: string) {
  const [, setVersion] = useState(0);
  return useMemo(() => {
    const state = new ServerDeploymentState();
    return { state, controller: new ServerDeploymentController(state, new ServerDeploymentHttpAdapter(baseUrl, token), () => setVersion((v) => v + 1)) };
  }, [baseUrl, token]);
}

/** Register, confirm the fingerprint of, set up, test and remove SSH servers. Self-contained so any screen can mount it. */
export function ServerConnections({ token, baseUrl, onChanged }: Readonly<{ token: string; baseUrl: string; onChanged?: () => void }>) {
  const { state, controller } = useServerDeployment(baseUrl, token);
  const ops = useOpsAdapter(baseUrl, token);
  const { servers, serverForm: form } = state;

  useEffect(() => {
    if (!token) return;
    void controller.loadServers();
    void controller.loadSettings();
  }, [controller, token]);
  useEffect(() => { onChanged?.(); }, [servers, onChanged]);

  const errors = form ? serverErrors(form) : {};
  const field = (key: "name" | "host" | "port" | "user", label: string) => form && (
    <AppTextInput label={label} required value={form[key]} error={form[key] ? errors[key] : undefined} onChange={(e) => controller.editServer({ ...form, [key]: e.currentTarget.value })} />
  );
  const alert = (scope: string) => state.errors[scope] && <NoticeAlert notice={{ ok: false, text: state.errors[scope]! }} />;

  return (
    <Stack gap={UI_SPACE.lg}>
      <SectionHeader title="Servers" subtitle="Your own machines or cloud instances, reached over SSH. Each needs tar and either root or passwordless sudo. Set up server installs Docker and the chosen web server." actions={<AppButton onClick={() => controller.editServer(EMPTY_SERVER)}>Add a server</AppButton>} />
      {alert("servers")}
      {servers.length === 0 && <Text size="sm" c="dimmed">{state.busy["servers"] ? "Loading servers." : "No server added yet."}</Text>}
      {state.serversTruncated && <Text size="sm" c="dimmed">{TRUNCATED}</Text>}
      {servers.map((s) => {
        const busy = state.busy[s.id];
        const result = state.results[s.id];
        const draft = state.setupDraft(s);
        const history = state.history(s.id);
        return (
          <Paper key={s.id} withBorder p={UI_SPACE.lg}>
            <Stack gap={UI_SPACE.sm}>
              <Group justify="space-between" wrap="wrap" gap={UI_SPACE.sm}>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <Text fw={600}>{s.name}</Text>
                  <Text size="sm" c="dimmed">{s.user}@{s.host}:{s.port}</Text>
                  <Badge color={s.trusted ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.pending}>{s.trusted ? "Fingerprint confirmed" : "Confirm fingerprint"}</Badge>
                  {s.activeWebServer && <Badge color={THEME_STATUS_COLOR.neutral}>Serving: {s.activeWebServer}</Badge>}
                  {s.webServer && s.webServer !== s.activeWebServer && <Badge color={THEME_STATUS_COLOR.warn}>{s.webServer} chosen: run setup</Badge>}
                  {s.kubernetes !== undefined && <Badge color={THEME_STATUS_COLOR.info}>{RUNTIME_LABELS[s.kubernetes ? "kubernetes" : "docker"]}</Badge>}
                  {result && <Badge color={result.ready ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{result.ready ? "Ready" : "Not ready"}</Badge>}
                </Group>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  {s.trusted
                    ? <AppButton compact intent="secondary" loading={busy} onClick={() => void controller.checkServer(s.id, "test")}>Test connection</AppButton>
                    : <AppButton compact loading={busy} confirmTitle="Trust this server?" confirmLabel="It matches" confirmMessage={`Run "ssh-keygen -lf /etc/ssh/ssh_host_*_key.pub" on the server. Continue only if one line shows ${s.fingerprint}`} onClick={() => void controller.checkServer(s.id, "trust", { fingerprint: s.fingerprint })}>Confirm fingerprint</AppButton>}
                  <AppButton compact intent="danger" confirmTitle="Remove server" confirmLabel="Remove" confirmMessage={`Remove ${s.name} and its stored key? Applications must be removed first.`} onClick={() => void controller.removeServer(s.id)}>Remove</AppButton>
                </Group>
              </Group>
              <Code>{s.fingerprint}</Code>
              {alert(s.id)}
              {s.trusted && (
                <Group align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
                  <AppSelect label="Web server" allowDeselect={false} disabled={busy} data={[...WEB_SERVERS]} value={draft.webServer ?? null} onChange={(v) => controller.editSetup(s.id, { webServer: (v ?? undefined) as WebServer | undefined })} />
                  <AppSwitch label="Install Kubernetes (k3s)" disabled={busy} checked={draft.installKubernetes} onChange={(e) => controller.editSetup(s.id, { installKubernetes: e.currentTarget.checked })} />
                  <AppButton loading={busy} confirmTitle="Set up server" confirmLabel="Set up" confirmMessage={`Install Docker, web server: ${draft.webServer ?? "current"}${draft.installKubernetes ? ", and Kubernetes (k3s)" : ""} on ${s.name}?`} onClick={() => void controller.setup(s)}>Set up server</AppButton>
                  <AppButton intent="secondary" loading={busy} onClick={() => void controller.readStatus(s.id)}>Check status</AppButton>
                  <AppButton intent="subtle" onClick={() => controller.toggleHistory(s.id)}>{history.open ? "Hide setup history" : "Setup history"}</AppButton>
                </Group>
              )}
              {history.open && <SetupRuns state={state} controller={controller} serverId={s.id} />}
              {result?.checks.map((c) => (
                <Group key={c.name} gap={UI_SPACE.sm} wrap="nowrap">
                  <Badge color={c.ok ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{c.name}</Badge>
                  <Text size="sm">{c.detail}</Text>
                </Group>
              ))}
              {s.trusted && (
                <>
                  <ServerDiscoveryPanel ops={ops} serverId={s.id} serverName={s.name} onRotated={() => void controller.loadServers()} />
                  <ServerApplicationsPanel ops={ops} serverId={s.id} />
                </>
              )}
            </Stack>
          </Paper>
        );
      })}
      {servers.length > 0 && <ServerConnectionsPanel ops={ops} servers={servers} onChanged={() => void controller.loadServers()} />}
      <ServerSettings state={state} controller={controller} />
      <FormPage opened={Boolean(form)} onClose={() => controller.editServer(null)} centered trapFocus closeOnEscape size="lg" title="Add a server">
        {form && (
          <form onSubmit={(e) => { e.preventDefault(); void controller.addServer(); }}>
            <Stack gap={UI_SPACE.lg}>
              {alert("add")}
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                {field("name", "Name")}
                {field("host", "IP address or hostname")}
                {field("port", "SSH port")}
                {field("user", "User")}
              </SimpleGrid>
              <AppTextarea label="Private key" required minRows={6} autosize maxRows={12} autoComplete="off" spellCheck={false} description="Stored encrypted and never shown again. Keys with a passphrase are not supported." value={form.privateKey} error={form.privateKey ? errors.privateKey : undefined} onChange={(e) => controller.editServer({ ...form, privateKey: e.currentTarget.value })} />
              <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <AppButton type="button" intent="secondary" onClick={() => controller.editServer(null)}>Cancel</AppButton>
                <AppButton type="submit" loading={state.busy["add"]} disabled={Object.keys(errors).length > 0}>Add server</AppButton>
              </Group>
            </Stack>
          </form>
        )}
      </FormPage>
    </Stack>
  );
}
