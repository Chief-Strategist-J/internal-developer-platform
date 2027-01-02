"use client";

import { useState } from "react";
import { Alert, Badge, Collapse, Group, Stack, Text } from "@mantine/core";
import { IconCheck, IconAlertTriangle } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs/fields";
import { SETTING_KEEP_IMAGES, SETTING_LEVEL_COLOR, SETTING_LEVEL_LABEL, SETTING_LEVEL_ORDER, type BuildSettingsWire, type SettingItemWire, unmetCriticalCount } from "../models/deployment-orchestrator.model";

const PANEL_TITLE = "Requirements & settings";
const SAVE_LABEL = "Save";

interface RowProps {
  readonly item: SettingItemWire;
  readonly onSave: (value: string) => Promise<string>;
}

function SettingRow({ item, onSave }: RowProps) {
  const toggle = item.key === SETTING_KEEP_IMAGES;
  const [draft, setDraft] = useState(item.value);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const save = async () => {
    setSaving(true);
    setError(await onSave(draft.trim()));
    setSaving(false);
  };
  return (
    <Stack gap={UI_SPACE.sm} py={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
      <Group gap={UI_SPACE.sm} wrap="wrap">
        <Badge size="xs" variant="light" color={SETTING_LEVEL_COLOR[item.level]}>{SETTING_LEVEL_LABEL[item.level]}</Badge>
        <Text size="sm" fw={600}>{item.title}</Text>
        <Badge size="xs" variant="dot" color={item.met ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{item.met ? "Ready" : "Needs attention"}</Badge>
        {item.value && !item.editable && <Text size="xs" c="dimmed" ff="monospace">{item.value}</Text>}
      </Group>
      <Text size="xs" c="dimmed"><b>Why it matters:</b> {item.why}</Text>
      {!item.met && <Text size="xs"><b>How to fix:</b> {item.fix}</Text>}
      {!item.editable && item.readOnlyReason && <Text size="xs" c="dimmed">{item.readOnlyReason}</Text>}
      {item.editable && (
        <Group gap={UI_SPACE.sm} align="flex-end" wrap="wrap">
          {toggle
            ? <AppSelect aria-label={item.title} allowDeselect={false} data={[...(item.options ?? [])]} value={draft} onChange={(v) => setDraft(v ?? item.value)} error={error || undefined} w={{ base: "100%", sm: 260 }} />
            : <AppTextInput aria-label={item.title} value={draft} onChange={(e) => setDraft(e.currentTarget.value)} error={error || undefined} w={{ base: "100%", sm: 260 }} />}
          {!toggle && item.options?.map((o) => <AppButton key={o.value} compact intent="secondary" onClick={() => setDraft(o.value)}>{o.label}</AppButton>)}
          <AppButton compact intent="primary" loading={saving} disabled={!draft.trim() || draft.trim() === item.value} onClick={() => void save()}>{SAVE_LABEL}</AppButton>
        </Group>
      )}
    </Stack>
  );
}

export interface BuildSettingsPanelProps {
  readonly settings: BuildSettingsWire | null;
  readonly onSave: (key: string, value: string) => Promise<string>;
}

export function BuildSettingsPanel({ settings, onSave }: Readonly<BuildSettingsPanelProps>) {
  const unmet = unmetCriticalCount(settings);
  const [open, setOpen] = useState(unmet > 0);
  if (!settings) return null;
  return (
    <Stack gap={UI_SPACE.sm}>
      <Alert
        color={unmet > 0 ? THEME_STATUS_COLOR.danger : THEME_STATUS_COLOR.ok}
        icon={unmet > 0 ? <IconAlertTriangle size={16} aria-hidden="true" /> : <IconCheck size={16} aria-hidden="true" />}
        title={unmet > 0 ? `${PANEL_TITLE}: ${unmet} critical item${unmet === 1 ? "" : "s"} need attention` : `${PANEL_TITLE}: all critical items are ready`}
      >
        <AppButton size="xs" intent="subtle" onClick={() => setOpen((o) => !o)}>{open ? "Hide details" : "Show details"}</AppButton>
      </Alert>
      <Collapse expanded={open}>
        {SETTING_LEVEL_ORDER.map((level) => (settings.items ?? []).filter((i) => i.level === level).map((i) => <SettingRow key={i.key} item={i} onSave={(value) => onSave(i.key, value)} />))}
      </Collapse>
    </Stack>
  );
}
