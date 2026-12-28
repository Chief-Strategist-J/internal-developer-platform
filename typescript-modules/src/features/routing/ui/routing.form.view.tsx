"use client";

/**
 * Routing form view: renders any field spec, including nested groups and repeated rows.
 */
import { useState, type FormEvent } from "react";
import { Alert, Button, Fieldset, Group, Modal, NumberInput, Select, TextInput } from "@mantine/core";
import { toBody, type Draft, type Field } from "../models/routing.model";

type FieldsProps = Readonly<{ fields: readonly Field[]; value: Draft; onChange: (next: Draft) => void }>;

function FieldInput({ field, value, onChange }: Readonly<{ field: Field; value: unknown; onChange: (next: unknown) => void }>) {
  if (field.type === "number") return <NumberInput label={field.label} required={field.required} value={(value as number) ?? ""} onChange={onChange} />;
  if (field.type === "select") return <Select label={field.label} required={field.required} clearable={!field.required} data={[...field.options!]} value={(value as string) ?? null} onChange={(next) => onChange(next ?? undefined)} />;
  return <TextInput label={field.label} required={field.required} value={(value as string) ?? ""} onChange={(e) => onChange(e.currentTarget.value)} />;
}

function RowsInput({ field, value, onChange }: Readonly<{ field: Field; value: Draft[]; onChange: (next: Draft[]) => void }>) {
  return (
    <Fieldset legend={field.label} my="xs">
      {value.map((row, index) => (
        <Fieldset key={index} legend={`${field.label} ${index + 1}`} mb="xs">
          <RoutingFields fields={field.fields!} value={row} onChange={(next) => onChange(value.map((old, i) => (i === index ? next : old)))} />
          <Button type="button" mt="xs" size="xs" variant="subtle" color="red" onClick={() => onChange(value.filter((_, i) => i !== index))}>Remove</Button>
        </Fieldset>
      ))}
      <Button type="button" size="xs" variant="light" onClick={() => onChange([...value, {}])}>Add to {field.label}</Button>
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
          <Fieldset key={field.name} legend={field.label} my="xs">
            <RoutingFields fields={field.fields!.map((f) => ({ ...f, required: false }))} value={(value[field.name] as Draft) ?? {}} onChange={set(field.name)} />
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
    <Modal opened size="lg" title={request.title} onClose={onClose}>
      <form onSubmit={(event) => void send(event)}>
        <RoutingFields fields={request.fields} value={draft} onChange={setDraft} />
        {error && <Alert role="alert" color="red" mt="sm">{error}</Alert>}
        <Group mt="md"><Button type="submit" loading={busy}>Submit</Button></Group>
      </form>
    </Modal>
  );
}
