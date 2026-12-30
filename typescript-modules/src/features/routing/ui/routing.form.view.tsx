"use client";

/**
 * Routing form view: renders any field spec, including nested groups and repeated rows.
 */
import { FormPage } from "../../../shared/ui/form-page";
import { useState, type FormEvent } from "react";
import { Fieldset, Group, Stack } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { toBody, type Draft, type Field } from "../models/routing.model";
import { RefInput } from "../../../shared/ui/ref-input";

type FieldsProps = Readonly<{ fields: readonly Field[]; value: Draft; onChange: (next: Draft) => void }>;

function FieldInput({ field, value, onChange }: Readonly<{ field: Field; value: unknown; onChange: (next: unknown) => void }>) {
  if (field.type === "number") return <AppNumberInput label={field.label} required={field.required} value={(value as number) ?? ""} onChange={onChange} />;
  if (field.type === "select") return <AppSelect label={field.label} required={field.required} clearable={!field.required} data={[...field.options!]} value={(value as string) ?? null} onChange={(next) => onChange(next ?? undefined)} />;
  if (field.type === "text") return <RefInput label={field.label} required={field.required} value={(value as string) ?? ""} onChange={(e) => onChange(e.currentTarget.value)} />;
  return <AppTextInput label={field.label} required={field.required} value={(value as string) ?? ""} onChange={(e) => onChange(e.currentTarget.value)} />;
}

function RowsInput({ field, value, onChange }: Readonly<{ field: Field; value: Draft[]; onChange: (next: Draft[]) => void }>) {
  return (
    <Fieldset legend={field.label} my={UI_SPACE.sm}>
      <Stack gap={UI_SPACE.sm}>
        {value.map((row, index) => (
          <Fieldset key={index} legend={`${field.label} ${index + 1}`}>
            <Stack gap={UI_SPACE.sm}>
              <RoutingFields fields={field.fields!} value={row} onChange={(next) => onChange(value.map((old, i) => (i === index ? next : old)))} />
              <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
                <AppButton type="button" compact intent="ghost" color="red" onClick={() => onChange(value.filter((_, i) => i !== index))}>Remove</AppButton>
              </Group>
            </Stack>
          </Fieldset>
        ))}
        <Group wrap="wrap" gap={UI_SPACE.sm}>
          <AppButton type="button" compact intent="subtle" onClick={() => onChange([...value, {}])}>Add to {field.label}</AppButton>
        </Group>
      </Stack>
    </Fieldset>
  );
}

export function RoutingFields({ fields, value, onChange }: FieldsProps) {
  const set = (name: string) => (next: unknown) => onChange({ ...value, [name]: next });
  return (
    <>
      {fields.map((field) => {
        if (field.type === "rows") return <RowsInput key={field.name} field={field} value={(value[field.name] as Draft[]) ?? []} onChange={set(field.name)} />;
        if (field.type === "group") return (
          <Fieldset key={field.name} legend={field.label} my={UI_SPACE.sm}>
            <Stack gap={UI_SPACE.sm}>
              <RoutingFields fields={field.fields!.map((f) => ({ ...f, required: false }))} value={(value[field.name] as Draft) ?? {}} onChange={set(field.name)} />
            </Stack>
          </Fieldset>
        );
        return <FieldInput key={field.name} field={field} value={value[field.name]} onChange={set(field.name)} />;
      })}
    </>
  );
}

export type FormRequest = Readonly<{ title: string; fields: readonly Field[]; initial: Draft; submit: (body: Draft) => Promise<string> }>;

export function RoutingFormDialog({ request, onClose }: Readonly<{ request: FormRequest; onClose: () => void }>) {
  const [draft, setDraft] = useState(request.initial);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const send = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    const message = await request.submit(toBody(request.fields, draft));
    setBusy(false);
    if (message) setError(message);
    else onClose();
  };
  return (
    <FormPage opened size="lg" title={request.title} onClose={onClose} centered trapFocus closeOnEscape>
      <form onSubmit={(event) => void send(event)}>
        <Stack gap={UI_SPACE.lg}>
          <Stack gap={UI_SPACE.sm}>
            <RoutingFields fields={request.fields} value={draft} onChange={setDraft} />
          </Stack>
          {error && <NoticeAlert notice={{ ok: false, text: error }} />}
          <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <AppButton type="button" intent="secondary" onClick={onClose}>Cancel</AppButton>
            <AppButton type="submit" loading={busy}>Submit</AppButton>
          </Group>
        </Stack>
      </form>
    </FormPage>
  );
}
