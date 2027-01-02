"use client";

import React, { useEffect, useState } from "react";
import { Group, Paper, SimpleGrid, Stack } from "@mantine/core";
import { ActionLifecycle, AppButton } from "../../../shared/ui/action-button";
import { AppAutocomplete, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { listRows } from "../../../shared/backend-lists";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";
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

  const [projects, setProjects] = useState<string[]>([]);

  // Suggestions only: the field stays typeable when there is no Google Cloud connection to read.
  useEffect(() => {
    void fetchAllPages("/api/v1/cloud-connections", { headers: authHeaders(token), cache: "no-store" })
      .then(({ response, body }) => {
        if (!response.ok) return;
        const ids = listRows(body).map((row) => (row["identity"] as { projectId?: string } | undefined)?.projectId ?? "");
        setProjects([...new Set(ids.filter(Boolean))]);
      })
      .catch(() => setProjects([]));
  }, [token]);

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
              {FIELDS.map((f) => {
                const shared = { clearable: true, label: f.label, description: f.description, value: values[f.key] };
                const set = (value: string) => {
                  setLifecycle("idle");
                  setValues((v) => ({ ...v, [f.key]: value }));
                };
                return f.key === "dnsProjectId"
                  ? <AppAutocomplete key={f.key} {...shared} data={projects} onChange={set} />
                  : <AppTextInput key={f.key} {...shared} onChange={(e) => set(e.currentTarget.value)} />;
              })}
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
