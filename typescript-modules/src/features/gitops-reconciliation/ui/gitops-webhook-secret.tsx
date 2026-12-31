"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Group, Paper, Stack, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { GitOpsReconciliationHttpAdapter, WebhookSecretModel } from "../adapter/gitops-reconciliation.adapter";

/** The tenant's own webhook signing secret. The saved value is never read back. */
export function GitOpsWebhookSecretPanel({ api, token }: { api: GitOpsReconciliationHttpAdapter; token: string }) {
  const [saved, setSaved] = useState<WebhookSecretModel | null>(null);
  const [secret, setSecret] = useState("");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    const res = await api.getWebhookSecret(token);
    if (res.success) setSaved(res.data);
    else setNotice({ ok: false, text: res.error.message });
  }, [api, token]);

  useEffect(() => {
    if (token) void load();
  }, [load, token]);

  const run = async (change: () => ReturnType<GitOpsReconciliationHttpAdapter["getWebhookSecret"]>, done: string) => {
    setBusy(true);
    const res = await change();
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      // A 412 means someone else changed it: show the current state.
      return load();
    }
    setSaved(res.data);
    setSecret("");
    setNotice({ ok: true, text: done });
  };

  return (
    <Paper withBorder p={16} w="100%">
      <form onSubmit={(e) => { e.preventDefault(); if (saved) void run(() => api.saveWebhookSecret(token, secret, saved), "Webhook secret saved."); }}>
        <Stack gap={16}>
          <SectionHeader title="Webhook secret" />
          {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
          <Text size="sm">
            {saved?.configured ? `A secret is saved (updated ${new Date(saved.updatedAt ?? "").toLocaleString()}).` : "No secret is saved for this tenant."} Set the same value on the sender of POST /api/v1/webhooks/gitops.
          </Text>
          <AppSecretInput label={saved?.configured ? "New secret" : "Secret"} description="Signs this tenant's webhooks. Saved to secrets management." required autoComplete="off" value={secret} onChange={(e) => setSecret(e.currentTarget.value)} />
          <Group justify="flex-end" gap={8}>
            {saved?.configured && <AppButton intent="secondary" loading={busy} onClick={() => void run(() => api.removeWebhookSecret(token, saved), "Webhook secret removed.")}>Remove</AppButton>}
            <AppButton type="submit" loading={busy} disabled={!saved}>Save secret</AppButton>
          </Group>
        </Stack>
      </form>
    </Paper>
  );
}
