"use client";

import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Group, Paper, PasswordInput, Stack, Table, Text, TextInput, Title } from "@mantine/core";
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

  const load = useCallback(async (cursor = "") => {
    if (!token) { setItems([]); setNext(""); return; }
    const res = await api.list(token, cursor);
    if (!res.success) { setNotice({ ok: false, text: res.error.message }); return; }
    setItems((current) => cursor ? [...current, ...res.data.items] : res.data.items);
    setNext(res.data.nextCursor);
  }, [api, token]);

  useEffect(() => { void load(); }, [load]);

  const run = async (action: () => Promise<{ success: boolean; error?: Error }>, done: string) => {
    setBusy(true);
    const res = await action();
    setBusy(false);
    setNotice(res.success ? { ok: true, text: done } : { ok: false, text: res.error?.message ?? "Request failed" });
    // The open panel holds the version it was opened with, so it closes on failure too.
    setEditing(null);
    setReplacement("");
    if (res.success) { setValue(""); setPath(""); }
    await load();
  };

  if (!token) return <SignInRequired title="Sign in to manage secrets" onSignIn={onSignIn} />;

  return (
    <Stack>
      {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>New secret</Title>
          <form onSubmit={(e) => { e.preventDefault(); void run(() => api.create(token, path, value), "Secret saved. Its value cannot be shown again."); }}>
            <Group align="flex-end" wrap="wrap" gap="sm">
              <TextInput label="Name" placeholder="db/password" required w={{ base: "100%", sm: 220 }} value={path} onChange={(e) => setPath(e.currentTarget.value)} />
              <PasswordInput label="Value" required autoComplete="off" w={{ base: "100%", sm: 260 }} value={value} onChange={(e) => setValue(e.currentTarget.value)} />
              <Button type="submit" loading={busy}>Save</Button>
            </Group>
          </form>
        </Stack>
      </Paper>
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Secrets ({items.length})</Title>
          <Table.ScrollContainer minWidth={640}>
            <Table striped>
              <Table.Thead><Table.Tr><Table.Th>Name</Table.Th><Table.Th ta="right">Version</Table.Th><Table.Th>State</Table.Th><Table.Th>Changed</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {items.map((s) => (
                  <Table.Tr key={s.publicId}>
                    <Table.Td><Code>{s.path}</Code></Table.Td>
                    <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums" }}>{s.version}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={s.state === "active" ? "green" : "gray"}>{s.state === "active" ? "Active" : "Revoked"}</Badge></Table.Td>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{new Date(s.updatedAt).toLocaleString()}</Table.Td>
                    <Table.Td ta="right">
                      {s.state === "active" && (
                        <Group gap="xs" justify="flex-end" wrap="nowrap">
                          <Button size="compact-xs" variant="default" onClick={() => { setReplacement(""); setEditing({ secret: s, action: "version" }); }}>New value</Button>
                          <Button size="compact-xs" variant="light" color="red" onClick={() => setEditing({ secret: s, action: "revoke" })}>Revoke</Button>
                        </Group>
                      )}
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!items.length && <Alert variant="light" color="gray">No secrets yet.</Alert>}
          {next && <Button variant="default" w="fit-content" onClick={() => void load(next)}>Load more</Button>}
        </Stack>
      </Paper>
      {editing?.action === "version" && (
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={5}>New value for <Code>{editing.secret.path}</Code></Title>
            <form onSubmit={(e) => { e.preventDefault(); void run(() => api.putVersion(token, editing.secret, replacement), "New version saved."); }}>
              <Group align="flex-end" wrap="wrap" gap="sm">
                <PasswordInput label="Value" required autoComplete="off" w={{ base: "100%", sm: 260 }} value={replacement} onChange={(e) => setReplacement(e.currentTarget.value)} />
                <Button type="submit" loading={busy}>Save version</Button>
                <Button variant="default" onClick={() => setEditing(null)}>Cancel</Button>
              </Group>
            </form>
          </Stack>
        </Paper>
      )}
      {editing?.action === "revoke" && (
        <Alert color="red" title={`Revoke ${editing.secret.path}?`}>
          <Text size="sm" mb="xs">Every version stops working. This cannot be undone.</Text>
          <Group wrap="wrap" gap="xs">
            <Button color="red" loading={busy} onClick={() => void run(() => api.revoke(token, editing.secret), "Secret revoked.")}>Revoke for good</Button>
            <Button variant="default" onClick={() => setEditing(null)}>Cancel</Button>
          </Group>
        </Alert>
      )}
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={5}>Encryption key (set once per team, before the first secret)</Title>
          <form onSubmit={(e) => { e.preventDefault(); void run(() => api.registerKey(token, keyUri), "Encryption key set."); }}>
            <Group align="flex-end" wrap="wrap" gap="sm">
              <TextInput label="Key address" placeholder="dev://my-team" required w={{ base: "100%", sm: 260 }} value={keyUri} onChange={(e) => setKeyUri(e.currentTarget.value)} />
              <Button type="submit" variant="default" loading={busy}>Set key</Button>
            </Group>
          </form>
        </Stack>
      </Paper>
    </Stack>
  );
}
