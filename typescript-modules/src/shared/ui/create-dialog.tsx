"use client";

import { FormPage } from "./form-page";
import React, { useState } from "react";
import { newIdempotencyKey } from "../utils.keys";
import { Group, ScrollArea, Stack } from "@mantine/core";
import { BACKEND_CREATE_PATHS } from "../backend-lists";
import { parseProblemPayload, type ProblemDetails } from "../errors/problem";
import { newValueError } from "../utils.create";
import { authHeaders } from "../utils.live";
import { AppButton } from "./action-button";
import { AddRecord } from "./add-record";
import { AppTextInput } from "./inputs";
import { ProblemAlert } from "./problem-alert";

interface DialogBase {
  opened: boolean;
  onClose: () => void;
  title: string;
}

/** Create dialog for entities that have a real create endpoint: reuses the generic AddRecord form for that path. */
export function CreateRecordDialog({ opened, onClose, title, path, token, onSignIn, onCreated }: DialogBase & { path: string; token: string; onSignIn?: () => void; onCreated: (values: Record<string, unknown>, response?: Record<string, unknown>) => void }) {
  return (
    <FormPage opened={opened} onClose={onClose} title={title} size="xl" trapFocus closeOnEscape>
      <ScrollArea.Autosize mah="70vh">
        <AddRecord path={path} token={token} open inDialog onSignIn={onSignIn} onCancel={onClose} onAdded={(values, response) => { onCreated(values ?? {}, response); onClose(); }} />
      </ScrollArea.Autosize>
    </FormPage>
  );
}

export interface ReasonDialogLabels {
  readonly code: string;
  readonly label: string;
  readonly category: string;
  readonly submit: string;
  readonly cancel: string;
}

/** Creates a rollback reason on the backend (request body names are ASSUMED: code, label, category). */
export function CreateReasonDialog({ opened, onClose, title, labels, token, baseUrl = "", existingCodes, onCreated }: DialogBase & {
  labels: ReasonDialogLabels;
  token: string;
  baseUrl?: string;
  existingCodes: readonly string[];
  onCreated: (code: string) => void;
}) {
  const [form, setForm] = useState({ code: "", label: "", category: "" });
  const [error, setError] = useState<ProblemDetails | null>(null);
  const [busy, setBusy] = useState(false);
  const close = () => {
    setForm({ code: "", label: "", category: "" });
    setError(null);
    onClose();
  };
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    e.stopPropagation();
    const problem = newValueError(form.code, existingCodes) || newValueError(form.label, []) || newValueError(form.category, []);
    if (problem) {
      setError({ title: "Validation required", detail: problem });
      return;
    }
    setBusy(true);
    try {
      const res = await fetch(`${baseUrl}${BACKEND_CREATE_PATHS.reasons}`, {
        method: "POST",
        headers: { ...authHeaders(token), "Content-Type": "application/json", "Idempotency-Key": newIdempotencyKey() },
        body: JSON.stringify({ code: form.code.trim(), label: form.label.trim(), category: form.category.trim() })
      });
      if (!res.ok) {
        const body = (await res.json().catch(() => null)) as unknown;
        setError(parseProblemPayload(res.status, body, `Request failed with HTTP status ${res.status}.`));
        return;
      }
      onCreated(form.code.trim());
      close();
    } catch {
      setError({ title: "Network error", detail: "The request could not be sent to the platform server." });
    } finally {
      setBusy(false);
    }
  };
  const field = (key: keyof typeof form, label: string, description: string, focus = false) => (
    <AppTextInput
      label={label}
      description={description}
      required
      data-autofocus={focus || undefined}
      value={form[key]}
      onChange={(e) => {
        setForm((f) => ({ ...f, [key]: e.currentTarget.value }));
        setError(null);
      }}
    />
  );
  return (
    <FormPage opened={opened} onClose={close} title={title} trapFocus closeOnEscape>
      <form onSubmit={(e) => void submit(e)}>
        <Stack gap={16}>
          {field("code", labels.code, "Unique machine identifier code for this rollback reason.", true)}
          {field("label", labels.label, "Human-readable name displayed in rollback pickers.")}
          {field("category", labels.category, "Classification group for categorizing rollback reasons.")}
          {error && <ProblemAlert problem={{ ...error, title: error.title ?? "Request failed" }} />}
          <Group justify="flex-end" gap={8} pt={8} wrap="wrap" style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <AppButton intent="secondary" onClick={close}>{labels.cancel}</AppButton>
            <AppButton type="submit" loading={busy}>{labels.submit}</AppButton>
          </Group>
        </Stack>
      </form>
    </FormPage>
  );
}
