"use client";

import React, { useState } from "react";
import { newIdempotencyKey } from "../utils.keys";
import { Alert, Group, Modal, Stack, Text } from "@mantine/core";
import { BACKEND_CREATE_PATHS } from "../backend-lists";
import { newValueError } from "../utils.create";
import { authHeaders } from "../utils.live";
import { AppButton } from "./action-button";
import { AddRecord } from "./add-record";
import { AppTextInput } from "./inputs";

interface DialogBase {
  opened: boolean;
  onClose: () => void;
  title: string;
}

/** Create dialog for entities that have a real create endpoint: reuses the generic AddRecord form for that path. */
export function CreateRecordDialog({ opened, onClose, title, path, token, onSignIn, onCreated }: DialogBase & { path: string; token: string; onSignIn?: () => void; onCreated: (values: Record<string, unknown>) => void }) {
  return (
    <Modal opened={opened} onClose={onClose} title={title} size="xl" centered radius="lg" padding={16} trapFocus closeOnEscape>
      <AddRecord path={path} token={token} open inDialog onSignIn={onSignIn} onCancel={onClose} onAdded={(values) => { onCreated(values ?? {}); onClose(); }} />
    </Modal>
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
  const [error, setError] = useState<{ title: string; detail: string; meta?: string } | null>(null);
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
        const body = (await res.json().catch(() => null)) as {
          title?: string;
          detail?: string;
          code?: string;
          traceId?: string;
          requestId?: string;
        } | null;
        const meta = [
          `HTTP ${res.status}`,
          body?.code ? `Code: ${body.code}` : "",
          body?.traceId ? `Trace identifier: ${body.traceId}` : "",
          body?.requestId ? `Request identifier: ${body.requestId}` : ""
        ].filter(Boolean).join(" · ");
        setError({
          title: body?.title ?? "Request failed",
          detail: body?.detail ?? `Request failed with HTTP status ${res.status}.`,
          meta
        });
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
    <Modal opened={opened} onClose={close} title={title} trapFocus closeOnEscape>
      <form onSubmit={(e) => void submit(e)} noValidate>
        <Stack gap={8}>
          {field("code", labels.code, "Unique machine identifier code for this rollback reason.", true)}
          {field("label", labels.label, "Human-readable name displayed in rollback pickers.")}
          {field("category", labels.category, "Classification group for categorizing rollback reasons.")}
          {error && (
            <Alert p={8} color="red" title={error.title} role="alert">
              <Stack gap={8}>
                <Text size="sm" fw={500}>{error.detail}</Text>
                {error.meta && <Text size="xs" c="dimmed" ff="monospace" className="tabular-nums">{error.meta}</Text>}
              </Stack>
            </Alert>
          )}
          <Group justify="flex-end" gap={8}>
            <AppButton compact intent="secondary" onClick={close}>{labels.cancel}</AppButton>
            <AppButton compact type="submit" loading={busy}>{labels.submit}</AppButton>
          </Group>
        </Stack>
      </form>
    </Modal>
  );
}
