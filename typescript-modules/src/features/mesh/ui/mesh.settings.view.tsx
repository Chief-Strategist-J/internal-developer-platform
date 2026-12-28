"use client";

/**
 * Mesh settings view: the operator limits stored in the database.
 */
import { useState } from "react";
import { Alert, Button, Stack, TextInput } from "@mantine/core";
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
    <Stack maw={480}>
      {error && <Alert role="alert" color="red">{error}</Alert>}
      {SETTINGS_FIELDS.map(([name, label]) => (
        <TextInput key={name} label={label} required inputMode="numeric" value={draft[name]} onChange={(e) => setDraft({ ...draft, [name]: e.currentTarget.value })} />
      ))}
      <Button disabled={!settings || !complete} onClick={() => void save()}>Save settings</Button>
    </Stack>
  );
}
