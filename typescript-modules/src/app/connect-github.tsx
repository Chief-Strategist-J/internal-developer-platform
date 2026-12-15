"use client";

import React, { useMemo, useState } from "react";
import { Button, PasswordInput, Popover, Stack, Text } from "@mantine/core";
import { IconBrandGithub } from "@tabler/icons-react";
import { SecretsManagementHttpAdapter, type SecretModel } from "../features/secrets-management/index";
import { SourceControlHttpAdapter } from "../features/source-control-integration/index";

const SECRET_PATH = "source-control/github";
const CONNECTION = { name: "github", providerType: "github", authScheme: "token", baseUrl: "", credentialRef: SECRET_PATH };

// The token is stored in Secrets; the connection only keeps the secret's path.
export function ConnectGitHub({ token, baseUrl }: { token: string; baseUrl: string }) {
  const api = useMemo(() => new SourceControlHttpAdapter(baseUrl), [baseUrl]);
  const secrets = useMemo(() => new SecretsManagementHttpAdapter(baseUrl), [baseUrl]);
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<{ text: string; bad?: boolean }>({ text: "" });
  const fail = (e: Error) => setStatus({ text: e.message, bad: true });

  const current = async () => {
    const res = await api.connections(token);
    if (!res.success) { fail(res.error); return null; }
    return res.data.find((c) => c.name === CONNECTION.name && c.state !== "REVOKED");
  };

  const refresh = async () => {
    const c = await current();
    if (c !== null) setStatus({ text: c ? `Connection "${c.name}" is ${c.state.toLowerCase()}.` : "Not connected." });
  };

  const findSecret = async (): Promise<SecretModel | undefined | Error> => {
    let cursor = "";
    do {
      const page = await secrets.list(token, cursor);
      if (!page.success) return page.error;
      const found = page.data.items.find((s) => s.path === SECRET_PATH);
      if (found) return found;
      cursor = page.data.nextCursor;
    } while (cursor);
    return undefined;
  };

  const connect = async () => {
    setBusy(true);
    try {
      const stored = await findSecret();
      if (stored instanceof Error) return fail(stored);
      const saved = stored ? await secrets.putVersion(token, stored, value) : await secrets.create(token, SECRET_PATH, value);
      if (!saved.success) return fail(saved.error);
      const existing = await current();
      if (existing === null) return;
      const res = existing ? await api.act(token, existing, "verify") : await api.createConnection(token, CONNECTION);
      if (!res.success) return fail(res.error);
      setValue("");
      setStatus({ text: `Connection "${res.data.name}" is ${res.data.state.toLowerCase()}.` });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Popover width={360} position="bottom-end" shadow="md" trapFocus onChange={(opened) => { if (opened && token) void refresh(); }}>
      <Popover.Target><Button variant="default" size="xs" leftSection={<IconBrandGithub size={14} />}>Connect GitHub</Button></Popover.Target>
      <Popover.Dropdown>
        {!token ? <Text size="xs" c="dimmed">Sign in first.</Text> : (
          <form onSubmit={(e) => { e.preventDefault(); void connect(); }}>
            <Stack gap="xs">
              <PasswordInput size="xs" w="100%" label="GitHub personal access token" description="Saved in Secrets as source-control/github." autoComplete="off" value={value} onChange={(e) => setValue(e.currentTarget.value)} />
              <Button type="submit" size="xs" fullWidth loading={busy} disabled={!value.trim()}>Connect</Button>
              {status.text && <Text size="xs" c={status.bad ? "red" : "dimmed"} role="status">{status.text}</Text>}
            </Stack>
          </form>
        )}
      </Popover.Dropdown>
    </Popover>
  );
}
