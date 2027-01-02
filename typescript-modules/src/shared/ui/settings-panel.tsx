"use client";

import { useState } from "react";
import { Alert, Anchor, Badge, Group, Paper, Stack, Text } from "@mantine/core";
import { IconRotate } from "@tabler/icons-react";
import { MasterKey, useMasterData } from "../master-data";
import { LiveSettings, SettingSpec } from "../types/flow.types";
import { changedSettings, humanDuration } from "../utils.settings";
import { ActionLifecycle, AppButton } from "./action-button";
import { AppNumberInput, AppSelect, AppTagsInput, AppTextInput } from "./inputs";
import { SectionHeader } from "./section-header";

const CHOICES: Readonly<Record<string, MasterKey>> = {
  first_deploy_approver_role: "approverRoles", slo_segments: "segments", signal: "signals",
  mode: "enforcementModes", block_severity: "severities", regions: "regions", allocation_basis: "allocationBases",
  traefik_image: "traefikImages", acme_directory_url: "acmeDirectories"
};

export function SettingsPanel({ specs, live, note, onSave }: {
  specs: readonly SettingSpec[];
  live?: LiveSettings | null;
  note?: string;
  onSave?: (changes: Record<string, unknown>) => Promise<boolean>;
}) {
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [filter, setFilter] = useState("");
  const [saveLifecycle, setSaveLifecycle] = useState<ActionLifecycle>("idle");
  const master = useMasterData();
  const dirty = Object.keys(changedSettings(specs, draft)).length;
  const negative = specs.some((s) => s.kind === "number" && Number(draft[s.key]) < 0);
  const shown = specs.filter((s) => `${s.label} ${s.help} ${s.group} ${s.key}`.toLowerCase().includes(filter.toLowerCase()));
  const groups = [...new Set(shown.map((s) => s.group))];
  const edit = (key: string, value: string) => {
    if (saveLifecycle !== "idle") setSaveLifecycle("idle");
    setDraft((d) => ({ ...d, [key]: value }));
  };

  const field = (spec: SettingSpec, current: string, edited: boolean) => {
    const value = draft[spec.key] ?? current;
    const common = {
      "aria-label": spec.label,
      disabled: !onSave,
      w: { base: "100%", sm: 320 },
      hint: spec.limit ? `Allowed: ${spec.limit}` : undefined,
      status: edited ? ("warning" as const) : ("idle" as const)
    } as const;
    const list = CHOICES[spec.key] ? master.values[CHOICES[spec.key]!] : null;
    if (spec.kind === "list") {
      return (
        <AppTagsInput
          {...common}
          clearable
          data={list ?? []}
          value={value.split(",").map((v) => v.trim()).filter(Boolean)}
          onChange={(v) => edit(spec.key, v.join(", "))}
        />
      );
    }
    if (list) {
      return (
        <AppSelect
          {...common}
          searchable
          allowDeselect={false}
          placeholder="Choose…"
          data={[...new Set([...list, ...(value ? [value] : [])])]}
          value={value || null}
          onChange={(v) => edit(spec.key, v ?? "")}
        />
      );
    }
    if (spec.kind === "number") {
      return (
        <AppNumberInput
          {...common}
          showStepper
          min={0}
          placeholder="not set"
          value={value === "" ? "" : Number(value)}
          onChange={(v) => edit(spec.key, String(v))}
        />
      );
    }
    return (
      <AppTextInput
        {...common}
        clearable
        placeholder="not set"
        value={value}
        onChange={(e) => edit(spec.key, e.currentTarget.value)}
      />
    );
  };

  const handleSave = async () => {
    if (!onSave) return;
    setSaveLifecycle("loading");
    const ok = await onSave(changedSettings(specs, draft));
    setSaveLifecycle(ok ? "success" : "error");
    if (ok) setDraft({});
  };

  return (
    <Stack gap={16}>
      {note && <Alert variant="light"><Text size="sm">{note}</Text></Alert>}
      <AppTextInput
        isSearch
        clearable
        w={{ base: "100%", sm: 320 }}
        aria-label="Find a setting"
        description="Filter available configuration options by name or group."
        placeholder={`Find in ${specs.length} settings…`}
        value={filter}
        onChange={(e) => setFilter(e.currentTarget.value)}
      />
      {groups.map((group) => {
        const groupSpecs = shown.filter((s) => s.group === group);
        return (
          <Paper key={group} p={16}>
            <Stack gap={8}>
              <SectionHeader title={group} count={groupSpecs.length} />
              {groupSpecs.map((spec, idx) => {
                const stored = live?.settings[spec.key];
                const current = stored ? String(Array.isArray(stored.value) ? stored.value.join(", ") : stored.value) : spec.fallback;
                const edited = spec.key in draft && draft[spec.key] !== current;
                const duration = spec.key.endsWith("_seconds") ? humanDuration(Number(draft[spec.key] ?? current)) : "";
                return (
                  <Group
                    key={spec.key}
                    justify="space-between"
                    align="flex-start"
                    wrap="wrap"
                    py={8}
                    gap={8}
                    style={idx > 0 ? { borderTop: "1px solid var(--border-subtle)" } : undefined}
                  >
                    <Stack gap={8} flex="1 1 260px">
                      <Group gap={8}>
                        <Text fw={500} size="sm">{spec.label}</Text>
                        {edited ? <Badge size="xs" color="orange">Edited</Badge> : stored?.source === "tenant" && <Badge size="xs" variant="light" color="olive">Your override</Badge>}
                      </Group>
                      {spec.help && <Text size="sm" c="dimmed">{spec.help}</Text>}
                    </Stack>
                    <Stack gap={8} w={{ base: "100%", sm: 320 }}>
                      {field(spec, current, edited)}
                      {CHOICES[spec.key] && <Anchor size="sm" w="fit-content" href="#master-data" target="_blank">Add choices in Master data (new tab)</Anchor>}
                      {spec.key.endsWith("_seconds") && <Text size="sm" c="dimmed" mih={20}>{duration && `= ${duration}`}</Text>}
                    </Stack>
                  </Group>
                );
              })}
            </Stack>
          </Paper>
        );
      })}
      {groups.length === 0 && <Text c="dimmed">No setting matches “{filter}”.</Text>}
      {onSave && dirty > 0 && (
        <Paper p={16} bg="var(--bg-surface-elevated)" style={{ position: "sticky", bottom: 8, zIndex: 5 }}>
          <Group justify="space-between" wrap="wrap" gap={8}>
            <Text size="sm">{dirty} unsaved change{dirty === 1 ? "" : "s"}{live ? "" : " (sign in to save)"}</Text>
            <Group gap={8}>
              <AppButton intent="secondary" leftSection={<IconRotate size={14} />} onClick={() => { setDraft({}); setSaveLifecycle("idle"); }}>Discard</AppButton>
              <AppButton
                disabled={!live || negative}
                lifecycle={saveLifecycle}
                loadingText="Saving…"
                successText="Saved"
                errorText="Save failed"
                onClick={() => void handleSave()}
              >
                Save changes
              </AppButton>
            </Group>
          </Group>
        </Paper>
      )}
    </Stack>
  );
}
