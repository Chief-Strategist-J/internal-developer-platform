"use client";

import React, { useEffect, useState } from "react";
import { Group, Paper, SimpleGrid, Stack } from "@mantine/core";
import { ActionLifecycle, AppButton } from "../../../shared/ui/action-button";
import { AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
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
  const [lifecycle, setLifecycle] = useState<ActionLifecycle>("idle");

  useEffect(() => {
    void api.getPreviewEdgeSettings(token).then((res) => {
      if (res.success) setValues(res.data);
      else setNotice({ ok: false, text: res.error.message });
    });
  }, [api, token]);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setLifecycle("loading");
    const res = await api.savePreviewEdgeSettings(token, values);
    setBusy(false);
    if (res.success) setValues(res.data);
    setLifecycle(res.success ? "success" : "error");
    setNotice(res.success ? { ok: true, text: "Saved." } : { ok: false, text: res.error.message });
  };

  return (
    <Paper withBorder p={16} w="100%">
      <Stack gap={8}>
        <SectionHeader title="Preview environment teardown (Google Cloud, platform admin only)" />
        <form onSubmit={(e) => void save(e)}>
          <Stack gap={8}>
            {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
            <SimpleGrid cols={{ base: 1, md: 3 }} spacing={8} verticalSpacing={8}>
              {FIELDS.map((f) => (
                <AppTextInput
                  key={f.key}
                  clearable
                  label={f.label}
                  description={f.description}
                  value={values[f.key]}
                  onChange={(e) => {
                    const value = e.currentTarget.value;
                    setLifecycle("idle");
                    setValues((v) => ({ ...v, [f.key]: value }));
                  }}
                />
              ))}
            </SimpleGrid>
            <Group justify="flex-end" gap={8}>
              <AppButton type="submit" loading={busy} lifecycle={lifecycle} loadingText="Saving…" successText="Saved" errorText="Save failed">Save</AppButton>
            </Group>
          </Stack>
        </form>
      </Stack>
    </Paper>
  );
}
