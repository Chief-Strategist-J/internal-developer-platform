/**
 * Blueprint: the form for the tenant's service template policy.
 * Invariants: no value is pre-filled; only what the tenant saved is shown.
 */
"use client";

import { useState } from "react";
import { Group, Modal, Stack } from "@mantine/core";
import { FieldProblem } from "../../../shared/errors/problem";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppTagsInput, AppTextInput } from "../../../shared/ui/inputs";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { saveTemplatePolicy, type PolicyValues, type TemplatePolicy } from "../adapter/template-policy.adapter";

interface PolicyField {
  readonly key: string;
  readonly label: string;
  readonly kind: "number" | "text" | "list";
  readonly optional?: boolean;
}

export const POLICY_FIELDS: readonly PolicyField[] = [
  { key: "allowedRuntimes", label: "Allowed runtimes", kind: "list" },
  { key: "allowedSigningKeyIds", label: "Allowed signing key IDs", kind: "list" },
  { key: "allowedUnsafeFeatures", label: "Allowed unsafe features", kind: "list", optional: true },
  { key: "requiredPolicySha", label: "Required policy SHA", kind: "text" },
  { key: "defaultGeneratorVersion", label: "Generator version", kind: "text" },
  { key: "routineUpgradeSlaDays", label: "Days to apply a routine upgrade", kind: "number" },
  { key: "securityUpgradeSlaDays", label: "Days to apply a security upgrade", kind: "number" },
  { key: "maxServiceNameLength", label: "Longest service name (up to 63)", kind: "number" },
  { key: "maxParametersCount", label: "Most template parameters", kind: "number" },
  { key: "maxRenderedFiles", label: "Most rendered files", kind: "number" },
  { key: "maxRenderedTotalBytes", label: "Most rendered bytes", kind: "number" },
  { key: "maxConflictStreakForOffPath", label: "Merge conflicts in a row before off path", kind: "number" },
  { key: "defaultTier", label: "Default service tier", kind: "text" },
  { key: "defaultReplicas", label: "Default replicas", kind: "number" },
  { key: "defaultCpuRequest", label: "Default CPU request", kind: "text" },
  { key: "defaultCpuLimit", label: "Default CPU limit", kind: "text" },
  { key: "defaultMemoryRequest", label: "Default memory request", kind: "text" },
  { key: "defaultMemoryLimit", label: "Default memory limit", kind: "text" },
];

export const emptyPolicyFields = (values: PolicyValues) =>
  POLICY_FIELDS.filter((f) => !f.optional && (f.kind === "list" ? !(values[f.key] as readonly string[] | undefined)?.length : !values[f.key])).map((f) => f.key);

type Props = Readonly<{ token: string; baseUrl: string; policy: TemplatePolicy; onClose: () => void; onSaved: () => void }>;

export function TemplatePolicyDialog({ token, baseUrl, policy, onClose, onSaved }: Props) {
  const [values, setValues] = useState<PolicyValues>(policy.settings ?? {});
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<FieldProblem>();
  const set = (key: string, value: PolicyValues[string]) => setValues((v) => ({ ...v, [key]: value }));
  const save = async () => {
    setBusy(true);
    setRefused(undefined);
    try {
      const all = Object.fromEntries(POLICY_FIELDS.map((f) => [f.key, values[f.key] ?? (f.kind === "list" ? [] : f.kind === "number" ? 0 : "")]));
      await saveTemplatePolicy(baseUrl, token, all, policy.version);
      onSaved();
      onClose();
    } catch (e) {
      setRefused(e instanceof FieldProblem ? e : new FieldProblem(e instanceof Error ? e.message : String(e), {}));
      setBusy(false);
    }
  };
  const field = (f: PolicyField) => {
    const common = { key: f.key, label: f.label, required: !f.optional, error: refused?.fields[f.key] };
    if (f.kind === "number") return <AppNumberInput {...common} min={1} allowDecimal={false} value={(values[f.key] as number) || ""} onChange={(v) => set(f.key, typeof v === "number" ? v : null)} />;
    if (f.kind === "list") return <AppTagsInput {...common} value={[...((values[f.key] as readonly string[]) ?? [])]} onChange={(v) => set(f.key, v)} />;
    return <AppTextInput {...common} value={(values[f.key] as string) ?? ""} onChange={(e) => set(f.key, e.currentTarget.value)} />;
  };
  return (
    <Modal opened onClose={onClose} title="Template policy">
      <form onSubmit={(e) => { e.preventDefault(); void save(); }}>
        <Stack gap={8}>
          {POLICY_FIELDS.map(field)}
          {refused && <ProblemAlert problem={{ detail: refused.message }} />}
          <Group justify="flex-end">
            <AppButton compact type="submit" loading={busy} disabled={emptyPolicyFields(values).length > 0}>Save</AppButton>
          </Group>
        </Stack>
      </form>
    </Modal>
  );
}
