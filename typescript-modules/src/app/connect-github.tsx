"use client";

import { useMemo, useState } from "react";
import { Badge, Popover, Stack, Text } from "@mantine/core";
import { IconBrandGithub } from "@tabler/icons-react";
import { SecretsManagementHttpAdapter, type SecretModel } from "../features/secrets-management/index";
import { SourceControlHttpAdapter } from "../features/source-control-integration/index";
import { ActionLifecycle, AppButton } from "../shared/ui/action-button";
import { AppSecretInput } from "../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../shared/ui/problem-alert";

const SECRET_PATH = "source-control/github";
const CONNECTION = { name: "github", providerType: "github", authScheme: "token", baseUrl: "", credentialRef: SECRET_PATH };

export function formatConnectError(e: Error): string {
  const code = (e as { code?: string }).code ?? "";
  const msg = e.message ?? "";
  if (
    code === "SCI-SECRET-UNRESOLVED" ||
    code === "SCI_SECRET_UNRESOLVED" ||
    msg.includes("SCI-SECRET-UNRESOLVED") ||
    msg.includes("SCI_SECRET_UNRESOLVED") ||
    msg.toLowerCase().includes("credential reference does not resolve")
  ) {
    return "Saved GitHub token could not be resolved for this tenant (or Secrets KMS is unconfigured). Enter a token above to save a fresh version, or check backend KMS config.";
  }
  return msg;
}

export function ConnectGitHub({ token, baseUrl }: { token: string; baseUrl: string }) {
  const api = useMemo(() => new SourceControlHttpAdapter(baseUrl), [baseUrl]);
  const secrets = useMemo(() => new SecretsManagementHttpAdapter(baseUrl), [baseUrl]);
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [lifecycle, setLifecycle] = useState<ActionLifecycle>("idle");
  const [status, setStatus] = useState<{ text: string; bad?: boolean }>({ text: "" });
  const fail = (e: Error) => { setLifecycle("error"); setStatus({ text: formatConnectError(e), bad: true }); };

  // Known only after the popover has checked; nothing is fetched just to draw the header.
  const [connected, setConnected] = useState(false);
  const current = async () => {
    const res = await api.connections(token);
    if (!res.success) { fail(res.error); return null; }
    const found = res.data.find((c) => c.name === CONNECTION.name && c.state !== "REVOKED");
    setConnected(Boolean(found));
    return found;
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
    setLifecycle("loading");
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
      setLifecycle("created");
      setConnected(true);
      setStatus({ text: `Connection "${res.data.name}" is ${res.data.state.toLowerCase()}.` });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Popover width="min(360px, calc(100vw - 24px))" position="bottom-end" shadow="none" trapFocus onChange={(opened) => { if (opened && token) void refresh(); }}>
      <Popover.Target><AppButton compact intent="secondary" leftSection={<IconBrandGithub size={14} />} rightSection={token && connected ? <Badge size="xs" variant="dot" color="green">Connected</Badge> : undefined}>Connect GitHub</AppButton></Popover.Target>
      <Popover.Dropdown p={16}>
        {!token ? <Text size="sm" c="dimmed">Sign in first.</Text> : (
          <form onSubmit={(e) => { e.preventDefault(); void connect(); }}>
            <Stack gap={8}>
              <AppSecretInput
                label="GitHub personal access token"
                description="Saved in Secrets as source-control/github."
                autoComplete="off"
                value={value}
                onChange={(e) => { setLifecycle("idle"); setValue(e.currentTarget.value); }}
              />
              <AppButton
                type="submit"
                fullWidth
                loading={busy}
                lifecycle={lifecycle}
                loadingText="Connecting…"
                createdText="Connected"
                errorText="Retry connect"
                disabled={!value.trim()}
              >
                Connect
              </AppButton>
              {status.text && <NoticeAlert notice={{ ok: !status.bad, severity: status.bad ? "error" : "info", text: status.text }} />}
            </Stack>
          </form>
        )}
      </Popover.Dropdown>
    </Popover>
  );
}
