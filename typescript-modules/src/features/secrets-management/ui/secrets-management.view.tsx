"use client";

import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Fieldset, Group, PasswordInput, Stack, Table, Text, TextInput } from "@mantine/core";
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
      <Fieldset legend="New secret">
        <form onSubmit={(e) => { e.preventDefault(); void run(() => api.create(token, path, value), "Secret saved. Its value cannot be shown again."); }}>
          <Group align="end">
            <TextInput label="Name" placeholder="db/password" required value={path} onChange={(e) => setPath(e.currentTarget.value)} />
            <PasswordInput label="Value" required autoComplete="off" w={260} value={value} onChange={(e) => setValue(e.currentTarget.value)} />
            <Button type="submit" loading={busy}>Save</Button>
          </Group>
        </form>
      </Fieldset>
      <Table.ScrollContainer minWidth={600}>
  <Table striped>
          <Table.Thead><Table.Tr><Table.Th>Name</Table.Th><Table.Th>Version</Table.Th><Table.Th>State</Table.Th><Table.Th>Changed</Table.Th><Table.Th /></Table.Tr></Table.Thead>
          <Table.Tbody>
            {items.map((s) => (
              <Table.Tr key={s.publicId}>
                <Table.Td>{s.path}</Table.Td>
                <Table.Td>{s.version}</Table.Td>
                <Table.Td><Badge variant="dot" color={s.state === "active" ? "green" : "gray"}>{s.state === "active" ? "Active" : "Revoked"}</Badge></Table.Td>
                <Table.Td>{new Date(s.updatedAt).toLocaleString()}</Table.Td>
                <Table.Td>
                  {s.state === "active" && (
                    <Group gap="xs" justify="end">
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
      {!items.length && <Text size="sm" c="dimmed">No secrets yet.</Text>}
      {next && <Button variant="default" w="fit-content" onClick={() => void load(next)}>Load more</Button>}
      {editing?.action === "version" && (
        <Fieldset legend={`New value for ${editing.secret.path}`}>
          <form onSubmit={(e) => { e.preventDefault(); void run(() => api.putVersion(token, editing.secret, replacement), "New version saved."); }}>
            <Group align="end">
              <PasswordInput label="Value" required autoComplete="off" w={260} value={replacement} onChange={(e) => setReplacement(e.currentTarget.value)} />
              <Button type="submit" loading={busy}>Save version</Button>
              <Button variant="default" onClick={() => setEditing(null)}>Cancel</Button>
            </Group>
          </form>
        </Fieldset>
      )}
      {editing?.action === "revoke" && (
        <Alert color="red" title={`Revoke ${editing.secret.path}?`}>
          <Text size="sm" mb="xs">Every version stops working. This cannot be undone.</Text>
          <Group>
            <Button color="red" loading={busy} onClick={() => void run(() => api.revoke(token, editing.secret), "Secret revoked.")}>Revoke for good</Button>
            <Button variant="default" onClick={() => setEditing(null)}>Cancel</Button>
          </Group>
        </Alert>
      )}
      <Fieldset legend="Encryption key (set once per team, before the first secret)">
        <form onSubmit={(e) => { e.preventDefault(); void run(() => api.registerKey(token, keyUri), "Encryption key set."); }}>
          <Group align="end">
            <TextInput label="Key address" placeholder="dev://my-team" required w={260} value={keyUri} onChange={(e) => setKeyUri(e.currentTarget.value)} />
            <Button type="submit" variant="default" loading={busy}>Set key</Button>
          </Group>
        </form>
      </Fieldset>
    </Stack>
  );
}
