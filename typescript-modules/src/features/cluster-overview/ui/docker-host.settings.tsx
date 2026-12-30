"use client";

import { useEffect, useState } from "react";
import { Alert, Badge, Group, Stack, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppTextInput } from "../../../shared/ui/inputs";
import { InfoHint, LabelWithHint } from "../../../shared/ui/info-hint";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionCard } from "../../../shared/ui/section-card";
import type { DockerHostHttpAdapter } from "../adapter/docker-host.adapter";
import { DESCRIPTIONS } from "../constants/cluster-overview.constants";
import { DOCKER_SETTING_HINTS, DOCKER_SETTING_LABELS, DOCKER_SETTINGS_TEXT as T, DOCKER_SOURCE_LABELS, DOCKER_SOURCE_TONES } from "../constants/docker-host.constants";
import { settingsBody, settingsCeiling, settingsForm, settingsIfMatch, type SettingsForm } from "../controller/docker-host.helpers";
import { DOCKER_SETTING_KEYS, type DockerSettingKey, type DockerSettingsWire } from "../models/docker-host.model";
import { useActions } from "./cluster-management.tab";
import { useResource } from "./cluster-overview.resource";

const isNumeric = (key: DockerSettingKey, s: DockerSettingsWire) => settingsCeiling(s, key) !== undefined;

function SettingRow({ settingKey, data, form, onChange }: { settingKey: DockerSettingKey; data: DockerSettingsWire; form: SettingsForm; onChange: (key: DockerSettingKey, value: string) => void }) {
  const label = <LabelWithHint label={DOCKER_SETTING_LABELS[settingKey]} hint={DOCKER_SETTING_HINTS[settingKey]} />;
  const ceiling = settingsCeiling(data, settingKey);
  const source = data.source[settingKey];
  return (
    <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
      {isNumeric(settingKey, data)
        ? <AppNumberInput label={label} w={{ base: "100%", sm: 260 }} min={1} max={ceiling} allowDecimal={false} value={form[settingKey]} onChange={(v) => onChange(settingKey, String(v))} />
        : <AppTextInput label={label} w={{ base: "100%", sm: 260 }} value={form[settingKey]} onChange={(e) => onChange(settingKey, e.currentTarget.value)} />}
      <Badge size="sm" variant="light" color={DOCKER_SOURCE_TONES[source]}>{DOCKER_SOURCE_LABELS[source]}</Badge>
      {ceiling !== undefined && <Text size="xs" c="dimmed" className="tabular-nums">{`${T.ceilingPrefix} ${ceiling}`}</Text>}
    </Group>
  );
}

/** Settings sub-tab: GET/PUT/DELETE /api/v1/docker/settings. Effective values with their source, the six editable fields, and the server-only values read-only. */
export function DockerSettingsPanel({ api }: { api: DockerHostHttpAdapter }) {
  const res = useResource<DockerSettingsWire>(() => api.settings(), false, "docker-settings");
  const act = useActions(res.reload);
  const [form, setForm] = useState<SettingsForm | null>(null);
  const data = res.data;
  useEffect(() => { if (data) setForm(settingsForm(data)); }, [data]);
  const body = data && form ? settingsBody(data, form) : null;
  const changed = data !== null && form !== null && DOCKER_SETTING_KEYS.some((k) => form[k].trim() !== String(data.settings[k]));
  return (
    <SectionCard title={T.title} badge={<InfoHint subject={T.title} text={DESCRIPTIONS.dockerSettings} />}>
      <Stack gap={UI_SPACE.lg}>
        {res.notice && <NoticeAlert notice={res.notice} />}
        {act.banner}
        {!data && res.loading && <Text size="sm" c="dimmed">{T.loading}</Text>}
        {data && form && (
          <>
            {DOCKER_SETTING_KEYS.map((k) => <SettingRow key={k} settingKey={k} data={data} form={form} onChange={(key, value) => setForm({ ...form, [key]: value })} />)}
            {changed && body === null && <Alert color={THEME_STATUS_COLOR.pending} role="alert">{T.invalid}</Alert>}
            <Group gap={UI_SPACE.sm} wrap="wrap" pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton compact disabled={!changed || body === null} onClick={() => body && void act.run((k) => api.putSettings(body, k, settingsIfMatch(data.version)))}>{T.save}</AppButton>
              <AppButton compact intent="secondary" disabled={data.version === 0} confirmMessage={T.resetConfirm} confirmLabel={T.reset} onClick={() => void act.run((k) => api.resetSettings(k, settingsIfMatch(data.version)))}>{T.reset}</AppButton>
            </Group>
            <Stack gap={4} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <Group gap={4} wrap="wrap"><Text fw={600} size="sm">{T.serverOnlyTitle}</Text><InfoHint subject={T.serverOnlyTitle} text={DESCRIPTIONS.dockerSettingsServerOnly} /></Group>
              <Text size="sm" className="tabular-nums">{`${T.engineApiVersion}: ${data.serverOnly.engineApiVersion}`}</Text>
              <Text size="sm" className="tabular-nums">{`${T.maxResponseBytes}: ${data.serverOnly.maxResponseBytes}`}</Text>
              <Text size="xs" c="dimmed">{T.allowListNote}</Text>
            </Stack>
          </>
        )}
      </Stack>
    </SectionCard>
  );
}
