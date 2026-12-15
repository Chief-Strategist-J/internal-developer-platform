"use client";

import React, { useState } from "react";
import { Alert, Badge, Box, Button, Group, NumberInput, Paper, Select, Stack, TagsInput, Text, TextInput, Title } from "@mantine/core";
import { IconRotate, IconSearch } from "@tabler/icons-react";
import { MasterKey, useMasterData } from "../master-data";
import { LiveSettings, SettingSpec } from "../types/flow.types";
import { changedSettings, humanDuration } from "../utils.settings";

// Settings whose value is picked from a master data list.
const CHOICES: Readonly<Record<string, MasterKey>> = {
  first_deploy_approver_role: "approverRoles", slo_segments: "segments", strategy: "strategies", signal: "signals",
  mode: "enforcementModes", block_severity: "severities", regions: "regions", allocation_basis: "allocationBases"
};

export function SettingsPanel({ specs, live, note, onSave }: {
  specs: readonly SettingSpec[];
  live?: LiveSettings | null;
  note?: string;
  onSave?: (changes: Record<string, unknown>) => Promise<boolean>;
}) {
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [filter, setFilter] = useState("");
  const master = useMasterData();
  const dirty = Object.keys(changedSettings(specs, draft)).length;
  const shown = specs.filter((s) => `${s.label} ${s.help} ${s.group} ${s.key}`.toLowerCase().includes(filter.toLowerCase()));
  const groups = [...new Set(shown.map((s) => s.group))];
  const edit = (key: string, value: string) => setDraft((d) => ({ ...d, [key]: value }));

  const field = (spec: SettingSpec, current: string) => {
    const value = draft[spec.key] ?? current;
    const common = { "aria-label": spec.label, disabled: !onSave, w: { base: "100%", sm: 240 } } as const;
    const list = CHOICES[spec.key] ? master.values[CHOICES[spec.key]!] : null;
    if (spec.kind === "list") return <TagsInput {...common} size="xs" data={list ?? []} value={value.split(",").map((v) => v.trim()).filter(Boolean)} onChange={(v) => edit(spec.key, v.join(", "))} />;
    if (list) return <Select {...common} size="xs" searchable allowDeselect={false} placeholder="Choose…" data={[...new Set([...list, ...(value ? [value] : [])])]} value={value || null} onChange={(v) => edit(spec.key, v ?? "")} />;
    if (spec.kind === "number") return <NumberInput {...common} size="xs" min={0} placeholder="not set" value={value === "" ? "" : Number(value)} onChange={(v) => edit(spec.key, String(v))} />;
    return <TextInput {...common} placeholder="not set" value={value} onChange={(e) => edit(spec.key, e.currentTarget.value)} />;
  };

  return (
    <Stack>
      {note && <Alert variant="light" py={8}>{note}</Alert>}
      <TextInput aria-label="Find a setting" placeholder={`Find in ${specs.length} settings…`} leftSection={<IconSearch size={14} />} value={filter} onChange={(e) => setFilter(e.currentTarget.value)} />
      {groups.map((group) => (
        <Paper key={group} p={0} style={{ overflow: "hidden" }}>
          <Box px="md" py="xs" bg="var(--bg-surface-elevated)"><Title order={4}>{group}</Title></Box>
          {shown.filter((s) => s.group === group).map((spec) => {
            const stored = live?.settings[spec.key];
            const current = stored ? String(Array.isArray(stored.value) ? stored.value.join(", ") : stored.value) : spec.fallback;
            const edited = spec.key in draft && draft[spec.key] !== current;
            const duration = spec.key.endsWith("_seconds") ? humanDuration(Number(draft[spec.key] ?? current)) : "";
            return (
              <Group key={spec.key} justify="space-between" align="flex-start" wrap="wrap" px="md" py="sm" style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <Stack gap={2} flex="1 1 260px">
                  <Group gap="xs">
                    <Text fw={600} size="sm">{spec.label}</Text>
                    {edited ? <Badge size="xs" color="orange">Edited</Badge> : stored?.source === "tenant" && <Badge size="xs" variant="light" color="olive">Your override</Badge>}
                  </Group>
                  {spec.help && <Text size="xs" c="dimmed">{spec.help}</Text>}
                  {spec.limit && <Text size="xs" c="dimmed">Allowed: {spec.limit}</Text>}
                </Stack>
                <Stack gap={2} w={{ base: "100%", sm: "auto" }}>
                  {field(spec, current)}
                  {duration && <Text size="xs" c="dimmed">= {duration}</Text>}
                </Stack>
              </Group>
            );
          })}
        </Paper>
      ))}
      {groups.length === 0 && <Text c="dimmed">No setting matches “{filter}”.</Text>}
      {onSave && dirty > 0 && (
        <Paper shadow="md" style={{ position: "sticky", bottom: 8, zIndex: 5 }}>
          <Group justify="space-between" wrap="wrap" gap="xs">
            <Text size="sm">{dirty} unsaved change{dirty === 1 ? "" : "s"}{live ? "" : " (sign in to save)"}</Text>
            <Group gap="xs">
              <Button variant="default" leftSection={<IconRotate size={14} />} onClick={() => setDraft({})}>Discard</Button>
              <Button disabled={!live} onClick={async () => { if (await onSave(changedSettings(specs, draft))) setDraft({}); }}>Save changes</Button>
            </Group>
          </Group>
        </Paper>
      )}
    </Stack>
  );
}
