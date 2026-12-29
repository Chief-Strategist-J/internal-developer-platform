"use client";

/**
 * Mesh settings view: the operator limits stored in the database.
 */
import { useState } from "react";
import { Group, Stack } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionCard } from "../../../shared/ui/section-card";
import type { MeshController } from "../controller/mesh.controller";
import { SETTINGS_FIELDS, toDraft, type MeshSettings } from "../models/mesh.model";

type Props = Readonly<{ settings: MeshSettings | null; controller: MeshController; token: string; onSaved: () => void }>;

export function MeshSettingsForm({ settings, controller, token, onSaved }: Props) {
  const [draft, setDraft] = useState(() => toDraft(settings));
  const [error, setError] = useState("");
  const complete = Object.values(draft).every((value) => value.trim() !== "");
  const save = async () => {
    const res = await controller.saveSettings(draft, settings?.version ?? 0, token);
    setError(res.success ? "" : res.error.message);
    if (res.success) onSaved();
  };
  return (
    <SectionCard title="Mesh settings" subtitle="Operator limits stored for mesh reads and telemetry windows.">
      <Stack gap={UI_SPACE.lg} maw={480}>
        {error && <NoticeAlert notice={{ ok: false, text: error }} onClose={() => setError("")} />}
        {SETTINGS_FIELDS.map(([name, label]) =>
          name === "windowChoicesMinutes" ? (
            <AppTextInput
              key={name}
              label={label}
              required
              value={draft[name]}
              onChange={(e) => setDraft({ ...draft, [name]: e.currentTarget.value })}
            />
          ) : (
            <AppNumberInput
              key={name}
              label={label}
              required
              showStepper
              allowDecimal={false}
              value={draft[name]}
              onChange={(val) => setDraft({ ...draft, [name]: String(val) })}
            />
          )
        )}
        <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
          <AppButton disabled={!settings || !complete} onClick={() => void save()}>Save settings</AppButton>
        </Group>
      </Stack>
    </SectionCard>
  );
}
