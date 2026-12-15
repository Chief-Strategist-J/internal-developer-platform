"use client";

import React, { useEffect, useState } from "react";
import { Alert, Button, Group, Paper, SimpleGrid, Stack, TextInput, Title } from "@mantine/core";
import { EnvironmentManagementHttpAdapter, PreviewEdgeSettings } from "../adapter/environment-management.adapter";

const EMPTY: PreviewEdgeSettings = { dnsProjectId: "", dnsZone: "", iapBackendService: "" };
const FIELDS: readonly { key: keyof PreviewEdgeSettings; label: string; description: string }[] = [
  { key: "dnsProjectId", label: "Cloud DNS project ID", description: "Google Cloud project that holds the preview web addresses" },
  { key: "dnsZone", label: "DNS managed zone", description: "Network services > Cloud DNS > zone name" },
  { key: "iapBackendService", label: "IAP backend service", description: "Security > Identity-Aware Proxy > backend service name" }
];

export function PreviewEdgeSettingsForm({ api, token }: { api: EnvironmentManagementHttpAdapter; token: string }) {
  const [values, setValues] = useState<PreviewEdgeSettings>(EMPTY);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void api.getPreviewEdgeSettings(token).then((res) => {
      if (res.success) setValues(res.data);
      else setNotice({ ok: false, text: res.error.message });
    });
  }, [api, token]);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.savePreviewEdgeSettings(token, values);
    setBusy(false);
    if (res.success) setValues(res.data);
    setNotice(res.success ? { ok: true, text: "Saved." } : { ok: false, text: res.error.message });
  };

  return (
    <Paper withBorder p="md">
      <Stack gap="sm">
        <Title order={4}>Preview environment teardown (Google Cloud, platform admin only)</Title>
        <form onSubmit={(e) => void save(e)}>
          <Stack gap="sm">
            {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}
            <SimpleGrid cols={{ base: 1, md: 3 }}>
              {FIELDS.map((f) => (
                <TextInput key={f.key} label={f.label} description={f.description} value={values[f.key]} onChange={(e) => { const value = e.currentTarget.value; setValues((v) => ({ ...v, [f.key]: value })); }} />
              ))}
            </SimpleGrid>
            <Group justify="flex-end">
              <Button type="submit" loading={busy}>Save</Button>
            </Group>
          </Stack>
        </form>
      </Stack>
    </Paper>
  );
}
