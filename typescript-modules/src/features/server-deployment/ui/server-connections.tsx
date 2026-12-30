"use client";

import { FormPage } from "../../../shared/ui/form-page";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Badge, Code, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { ServerDeploymentHttpAdapter } from "../adapter/server-deployment.adapter";
import { EMPTY_SERVER, PATHS, serverErrors, type Server, type ServerForm, type TestResult } from "../models/server-deployment.model";

/** Register, confirm the fingerprint of, test and remove SSH servers. Self-contained so any screen can mount it. */
export function ServerConnections({ token, baseUrl, onChanged }: Readonly<{ token: string; baseUrl: string; onChanged?: () => void }>) {
  const api = useMemo(() => new ServerDeploymentHttpAdapter(baseUrl, token), [baseUrl, token]);
  const [servers, setServers] = useState<Server[]>([]);
  const [results, setResults] = useState<Record<string, TestResult>>({});
  const [form, setForm] = useState<ServerForm | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  const act = useCallback(async (key: string, work: () => Promise<unknown>) => {
    setBusy(key);
    setError("");
    try {
      await work();
      setServers(await api.list<Server>(PATHS.servers));
      if (key !== "load") onChanged?.();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }, [api, onChanged]);

  useEffect(() => { if (token) void act("load", async () => {}); }, [act, token]);

  const check = (id: string, suffix: "test" | "trust", body?: object) =>
    act(id, async () => {
      const result = await api.post<TestResult>(`${PATHS.servers}/${encodeURIComponent(id)}/${suffix}`, body);
      setResults((all) => ({ ...all, [id]: result }));
    });

  const errors = form ? serverErrors(form) : {};
  const field = (key: "name" | "host" | "port" | "user", label: string) => form && (
    <AppTextInput label={label} required value={form[key]} error={form[key] ? errors[key] : undefined} onChange={(e) => setForm({ ...form, [key]: e.currentTarget.value })} />
  );

  return (
    <Stack gap={UI_SPACE.lg}>
      <SectionHeader title="Servers" subtitle="Your own machines or cloud instances, reached over SSH. Each needs docker, nginx, tar and either root or passwordless sudo." actions={<AppButton onClick={() => { setError(""); setForm(EMPTY_SERVER); }}>Add a server</AppButton>} />
      {error && !form && <NoticeAlert notice={{ ok: false, text: error }} />}
      {servers.length === 0 && <Text size="sm" c="dimmed">{busy === "load" ? "Loading servers." : "No server added yet."}</Text>}
      {servers.map((s) => (
        <Paper key={s.id} withBorder p={UI_SPACE.lg}>
          <Stack gap={UI_SPACE.sm}>
            <Group justify="space-between" wrap="wrap" gap={UI_SPACE.sm}>
              <Group gap={UI_SPACE.sm} wrap="wrap">
                <Text fw={600}>{s.name}</Text>
                <Text size="sm" c="dimmed">{s.user}@{s.host}:{s.port}</Text>
                <Badge color={s.trusted ? "green" : "yellow"}>{s.trusted ? "Fingerprint confirmed" : "Confirm fingerprint"}</Badge>
              </Group>
              <Group gap={UI_SPACE.sm} wrap="wrap">
                {s.trusted
                  ? <AppButton compact intent="secondary" loading={busy === s.id} onClick={() => void check(s.id, "test")}>Test connection</AppButton>
                  : <AppButton compact loading={busy === s.id} confirmTitle="Trust this server?" confirmLabel="It matches" confirmMessage={`Run "ssh-keygen -lf /etc/ssh/ssh_host_*_key.pub" on the server. Continue only if one line shows ${s.fingerprint}`} onClick={() => void check(s.id, "trust", { fingerprint: s.fingerprint })}>Confirm fingerprint</AppButton>}
                <AppButton compact intent="danger" confirmTitle="Remove server" confirmLabel="Remove" confirmMessage={`Remove ${s.name} and its stored key? Applications must be removed first.`} onClick={() => void act(s.id, () => api.remove(`${PATHS.servers}/${encodeURIComponent(s.id)}`))}>Remove</AppButton>
              </Group>
            </Group>
            <Code>{s.fingerprint}</Code>
            {results[s.id]?.checks.map((c) => (
              <Group key={c.name} gap={UI_SPACE.sm} wrap="nowrap">
                <Badge color={c.ok ? "green" : "red"}>{c.name}</Badge>
                <Text size="sm">{c.detail}</Text>
              </Group>
            ))}
          </Stack>
        </Paper>
      ))}
      <FormPage opened={Boolean(form)} onClose={() => setForm(null)} centered trapFocus closeOnEscape size="lg" title="Add a server">
        {form && (
          <form onSubmit={(e) => { e.preventDefault(); void act("add", async () => { await api.post(PATHS.servers, { ...form, port: Number(form.port) }); setForm(null); }); }}>
            <Stack gap={UI_SPACE.lg}>
              {error && <NoticeAlert notice={{ ok: false, text: error }} />}
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                {field("name", "Name")}
                {field("host", "IP address or hostname")}
                {field("port", "SSH port")}
                {field("user", "User")}
              </SimpleGrid>
              <AppTextarea label="Private key" required minRows={6} autosize maxRows={12} autoComplete="off" spellCheck={false} description="Stored encrypted and never shown again. Keys with a passphrase are not supported." value={form.privateKey} error={form.privateKey ? errors.privateKey : undefined} onChange={(e) => setForm({ ...form, privateKey: e.currentTarget.value })} />
              <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <AppButton type="button" intent="secondary" onClick={() => setForm(null)}>Cancel</AppButton>
                <AppButton type="submit" loading={busy === "add"} disabled={Object.keys(errors).length > 0}>Add server</AppButton>
              </Group>
            </Stack>
          </form>
        )}
      </FormPage>
    </Stack>
  );
}
