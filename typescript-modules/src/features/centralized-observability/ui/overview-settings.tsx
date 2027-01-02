/**
 * Blueprint: form for the tenant's overview settings (alert line, host count, slow and region limits).
 * Invariants: nothing is pre-filled beyond what the tenant saved; refused fields show the server's message.
 */
"use client";

import { useEffect, useState } from "react";
import { Group, Modal, NumberInput, Stack } from "@mantine/core";
import { FieldProblem } from "../../../shared/errors/problem";
import { AppButton } from "../../../shared/ui/action-button";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { getSettings, saveSettings } from "../adapter/overview.adapter";
import { SETTING_FIELDS, type OverviewSettings } from "../models/overview.model";
import { TenantSettingsForms } from "./tenant-settings";
import { TableSkeleton } from "../../../shared/ui/shimmer";

export function OverviewSettingsDialog({ token, baseUrl, onClose, onSaved }: Readonly<{ token: string; baseUrl: string; onClose: () => void; onSaved: () => void }>) {
  const [values, setValues] = useState<OverviewSettings>();
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<FieldProblem>();
  const refuse = (e: unknown) => setRefused(e instanceof FieldProblem ? e : new FieldProblem(e instanceof Error ? e.message : String(e), {}));
  useEffect(() => { getSettings(baseUrl, token).then(setValues, refuse); }, [baseUrl, token]);
  const save = async () => {
    if (!values) return;
    setBusy(true);
    setRefused(undefined);
    try {
      await saveSettings(baseUrl, token, values);
      onSaved();
      onClose();
    } catch (e) {
      refuse(e);
      setBusy(false);
    }
  };
  const general = refused && !SETTING_FIELDS.some((f) => refused.fields[f.key]);
  return (
    <Modal opened onClose={onClose} title="Overview settings">
      <form onSubmit={(e) => { e.preventDefault(); void save(); }}>
        <Stack gap={8}>
          {!values && !refused && <TableSkeleton rows={3} columns={3} />}
          {values && SETTING_FIELDS.map((f) => (
            <NumberInput key={f.key} label={f.label} allowDecimal={false} min={0} placeholder="Not set" value={values[f.key] ?? ""} error={refused?.fields[f.key]}
              onChange={(v) => setValues({ ...values, [f.key]: typeof v === "number" ? v : null })} />
          ))}
          {general && <ProblemAlert problem={{ detail: refused.message }} />}
          <Group justify="flex-end"><AppButton compact type="submit" loading={busy} disabled={!values}>Save</AppButton></Group>
        </Stack>
      </form>
      <TenantSettingsForms token={token} baseUrl={baseUrl} />
    </Modal>
  );
}
