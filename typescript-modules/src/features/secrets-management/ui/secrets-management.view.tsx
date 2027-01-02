"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { FIELD_RULES } from "../../../shared/field-rules";
import { Alert, Badge, Code, Grid, Group, Paper, Stack, Table } from "@mantine/core";
import { IconKey, IconLock, IconRefresh } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppTextInput } from "../../../shared/ui/inputs";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { SecretModel, SecretsManagementHttpAdapter } from "../adapter/secrets-management.adapter";

export function SecretsManagementViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new SecretsManagementHttpAdapter(baseUrl), [baseUrl]);
  const [items, setItems] = useState<readonly SecretModel[]>([]);
  const [next, setNext] = useState("");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [path, setPath] = useState("");
  const [value, setValue] = useState("");
  const [keyUri, setKeyUri] = useState("");
  const [editing, setEditing] = useState<{ secret: SecretModel; action: "version" | "revoke" } | null>(null);
  const [replacement, setReplacement] = useState("");
  const [busy, setBusy] = useState(false);
  const [list, setList] = useState<"loading" | "failed" | "ready">("loading");

  const load = useCallback(async (cursor = "") => {
    if (!token) { setItems([]); setNext(""); return; }
    const res = await api.list(token, cursor);
    if (!res.success) { setNotice({ ok: false, text: res.error.message }); setList((s) => (s === "ready" ? s : "failed")); return; }
    setList("ready");
    setItems((current) => cursor ? [...current, ...res.data.items] : res.data.items);
    setNext(res.data.nextCursor);
  }, [api, token]);

  useEffect(() => { void load(); }, [load]);

  const run = async (action: () => Promise<{ success: boolean; error?: Error }>, done: string) => {
    setBusy(true);
    setNotice(null);
    const res = await action();
    setBusy(false);
    setNotice(res.success ? { ok: true, text: done } : { ok: false, text: res.error?.message ?? "Request failed" });
    setEditing(null);
    setReplacement("");
    if (res.success) { setValue(""); setPath(""); }
    await load();
  };

  if (!token) return <SignInRequired title="Sign in to manage secrets" onSignIn={onSignIn} />;

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <Paper withBorder w="100%" p={16} bg="var(--bg-surface-elevated)">
        <Stack gap={16}>
          <SectionHeader title="New secret" icon={<IconLock size={15} aria-hidden="true" />} />
          <form onSubmit={(e) => { e.preventDefault(); void run(() => api.create(token, path, value), "Secret saved. Its value cannot be shown again."); }}>
            <Grid gap={8} align="flex-end">
              <Grid.Col span={{ base: 12, sm: 5 }}>
                <AppTextInput clearable label="Name" description="Logical secret path referenced by applications and connections" required {...FIELD_RULES.secretPath} value={path} onChange={(e) => setPath(e.currentTarget.value)} />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 5 }}>
                <AppSecretInput label="Value" description="Sensitive secret payload encrypted at rest" required {...FIELD_RULES.secretValue} autoComplete="off" value={value} onChange={(e) => setValue(e.currentTarget.value)} />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 2 }}>
                <AppButton type="submit" fullWidth loading={busy}>Save</AppButton>
              </Grid.Col>
            </Grid>
          </form>
        </Stack>
      </Paper>
      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Secrets"
            count={items.length}
            icon={<IconKey size={15} aria-hidden="true" />}
            actions={
              <AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => void load()}>
                Refresh
              </AppButton>
            }
          />
          <Table.ScrollContainer minWidth={640}>
            <Table>
              <Table.Thead>
                <Table.Tr><Table.Th>Name</Table.Th><Table.Th ta="right">Version</Table.Th><Table.Th>State</Table.Th><Table.Th>Changed</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {items.map((s) => (
                  <Table.Tr key={s.publicId}>
                    <Table.Td><Code>{s.path}</Code></Table.Td>
                    <Table.Td ta="right" className="tabular-nums">{s.version}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={s.state === "active" ? "green" : "gray"}>{s.state === "active" ? "Active" : "Revoked"}</Badge></Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(s.updatedAt).toLocaleString()}</Table.Td>
                    <Table.Td ta="right">
                      {s.state === "active" && (
                        <Group gap={8} justify="flex-end" wrap="nowrap">
                          <AppButton compact intent="secondary" onClick={() => { setReplacement(""); setEditing({ secret: s, action: "version" }); }}>New value</AppButton>
                          <AppButton
                            compact
                            intent="danger"
                            loading={busy}
                            confirmTitle={`Revoke ${s.path}?`}
                            confirmMessage="Every version stops working. This cannot be undone."
                            confirmLabel="Revoke for good"
                            onClick={() => void run(() => api.revoke(token, s), "Secret revoked.")}
                          >
                            Revoke
                          </AppButton>
                        </Group>
                      )}
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!items.length && <Alert variant="light" color="gray">{list === "ready" ? "No secrets yet." : list === "loading" ? "Loading secrets…" : "The secrets could not be loaded. Use Refresh to try again."}</Alert>}
          {next && <AppButton compact intent="secondary" w="fit-content" onClick={() => void load(next)}>Load more</AppButton>}
        </Stack>
      </Paper>
      {editing?.action === "version" && (
        <Paper withBorder w="100%" p={16}>
          <Stack gap={16}>
            <SectionHeader title={`New value for ${editing.secret.path}`} icon={<IconKey size={15} aria-hidden="true" />} />
            <form onSubmit={(e) => { e.preventDefault(); void run(() => api.putVersion(token, editing.secret, replacement), "New version saved."); }}>
              <Grid gap={8} align="flex-end">
                <Grid.Col span={{ base: 12, sm: 8 }}>
                  <AppSecretInput label="Value" description="New secret value stored as the next active version" required {...FIELD_RULES.secretValue} autoComplete="off" value={replacement} onChange={(e) => setReplacement(e.currentTarget.value)} />
                </Grid.Col>
                <Grid.Col span={{ base: 6, sm: 2 }}>
                  <AppButton intent="secondary" fullWidth onClick={() => setEditing(null)}>Cancel</AppButton>
                </Grid.Col>
                <Grid.Col span={{ base: 6, sm: 2 }}>
                  <AppButton type="submit" fullWidth loading={busy}>Save version</AppButton>
                </Grid.Col>
              </Grid>
            </form>
          </Stack>
        </Paper>
      )}
      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Encryption key"
            subtitle="Set once per team, before the first secret."
            icon={<IconKey size={15} aria-hidden="true" />}
          />
          <form onSubmit={(e) => { e.preventDefault(); void run(() => api.registerKey(token, keyUri), "Encryption key set."); }}>
            <Grid gap={8} align="flex-end">
              <Grid.Col span={{ base: 12, sm: 10 }}>
                <AppTextInput clearable label="Key address" description="Cloud Key Management Service URI encrypting this team's secrets" required value={keyUri} onChange={(e) => setKeyUri(e.currentTarget.value)} />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 2 }}>
                <AppButton type="submit" intent="secondary" fullWidth loading={busy}>Set key</AppButton>
              </Grid.Col>
            </Grid>
          </form>
        </Stack>
      </Paper>
    </Stack>
  );
}
