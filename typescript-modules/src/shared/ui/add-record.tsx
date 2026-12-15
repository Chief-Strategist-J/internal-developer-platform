"use client";

import React, { useEffect, useRef, useState } from "react";
import { Alert, Box, Group, ScrollArea, SimpleGrid, Stack, Table } from "@mantine/core";
import { useLocalStorage } from "@mantine/hooks";
import { derivedNumberValue, FORM_DERIVED_NUMBERS, FORM_FIELD_SOURCES, FORM_LIST_KINDS, optionsForFormField } from "../backend-lists";
import { FORM_FIELD_TEXTS } from "../form-field-hints";
import { useListRows } from "../use-backend-list";
import { CREATE_OPTION_VALUE, withCreateOption } from "../utils.create";
import { newIdempotencyKey } from "../utils.keys";
import { shouldClearPick, shouldFillDerived } from "../utils.picks";
import { CreateRecordDialog } from "./create-dialog";
import { LabelWithHint } from "./info-hint";
import FORMS from "../create-forms.json";
import { useMasterData } from "../master-data";
import TITLES from "../plain-titles.json";
import { Action, buildRequest } from "../utils.actions";
import { authHeaders, cell, readUrl, rowsOf } from "../utils.live";
import { choices, listPaths, masterKeyFor, Rows, slug } from "../utils.lookups";
import { label, problem, word } from "../utils.plain";
import { ActionLifecycle, AppButton } from "./action-button";
import { AppAutocomplete, AppCheckbox, AppJsonInput, AppNumberInput, AppSelect, AppTagsInput } from "./inputs";

const PLAIN = TITLES as unknown as Record<string, [string, string]>;
const ACTIONS: Record<string, Action> = Object.fromEntries(
  Object.entries(FORMS as Record<string, Action>).map(([path, a]) => [path, { ...a, title: PLAIN[path]?.[0] ?? a.title, help: PLAIN[path]?.[1] }])
);

export function createFields(path: string): Action["fields"] | undefined {
  return ACTIONS[path]?.fields;
}

export function actionsOf(feature: string): Array<[string, Action]> {
  return Object.entries(ACTIONS).filter(([, a]) => a.feature === feature);
}

const TENANT_FIELDS = ["tenantId", "tenant_id", "tenant_ref"];
const IDEMPOTENCY_FIELDS = ["idempotencyKey"];
const NEW_ID_FIELDS = ["id", "runId"];
const TECHNICAL_FIELDS = ["publicId", "correlationId", "externalId", ...IDEMPOTENCY_FIELDS];
const APP_NAME_FIELDS = ["appName", "service_name", "workloadName"];

function isMonospaceField(name: string, type: string): boolean {
  if (type === "json") return true;
  return /(?:^id$|Id$|_id$|sha$|Sha$|_sha$|digest$|Digest$|jti$|Key$)/i.test(name);
}

function validateFields(
  visibleFields: readonly Action["fields"][number][],
  currentValues: Record<string, unknown>
): Record<string, string> {
  const errors: Record<string, string> = {};
  for (const f of visibleFields) {
    const val = currentValues[f.name];
    if (f.required && f.type !== "boolean") {
      const empty =
        f.type === "strings"
          ? !Array.isArray(val) || val.length === 0
          : val === undefined || val === null || val === "";
      if (empty) {
        errors[f.name] = `${label(f.name)} is required`;
        continue;
      }
    }
    if (f.type === "json" && typeof val === "string" && val.trim() !== "") {
      try {
        JSON.parse(val);
      } catch {
        errors[f.name] = "Enter valid JSON";
      }
    }
  }
  return errors;
}

interface AddRecordProps { path: string; token: string; open?: boolean; onAdded?: (values?: Record<string, unknown>) => void }

export function AddRecord({ path, token, open = false, onAdded }: AddRecordProps) {
  const action = ACTIONS[path];
  const [opened, setOpened] = useState(false);
  const [values, setValues] = useState<Record<string, unknown>>({});
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [result, setResult] = useState<Array<Record<string, unknown>> | null>(null);
  const [saving, setSaving] = useState(false);
  const [lifecycle, setLifecycle] = useState<ActionLifecycle>("idle");
  const master = useMasterData();
  const [lists, setLists] = useState<Record<string, Rows>>({});
  const [used, setUsed] = useLocalStorage<Record<string, string[]>>({ key: "idp-used-values", defaultValue: {} });
  const shown = open || opened;
  const sources = FORM_FIELD_SOURCES[path] ?? {};
  const derivedSpecs = FORM_DERIVED_NUMBERS[path] ?? {};
  const texts = FORM_FIELD_TEXTS[path] ?? {};
  const api = useListRows(FORM_LIST_KINDS(path), token, shown);
  const [creatingFor, setCreatingFor] = useState<string | null>(null);
  const lastParent = useRef<Record<string, string>>({});
  const touched = useRef<Set<string>>(new Set());
  const recentlyCreated = useRef<Set<string>>(new Set());
  // Keep API-backed fields valid: clear a pick that is no longer offered, and refill derived numbers when their parent changes.
  useEffect(() => {
    if (!api.loaded) return;
    setValues((v) => {
      let next = v;
      for (const [name, src] of Object.entries(sources)) {
        const current = v[name];
        const offered = optionsForFormField(src, api.rows[src.kind] ?? [], v).some((o) => o.value === current);
        if (shouldClearPick({ value: current, offered, listLoaded: api.loaded, listError: api.errors[src.kind] ?? "", recentlyCreated: recentlyCreated.current })) next = { ...next, [name]: "" };
      }
      for (const [name, spec] of Object.entries(derivedSpecs)) {
        const parent = String(v[spec.parent] ?? "");
        const derived = derivedNumberValue(spec, api.rows[spec.kind] ?? [], v);
        if (spec.readOnly) {
          if (next[name] !== (derived ?? "")) next = { ...next, [name]: derived ?? "" };
        } else if (lastParent.current[name] !== parent) {
          lastParent.current[name] = parent;
          if (shouldFillDerived(next[name], touched.current.has(name))) next = { ...next, [name]: derived ?? "" };
        }
      }
      return next;
    });
  }, [api.rows, api.errors, api.loaded, values]);
  useEffect(() => {
    if (!shown || !token || !action) return;
    let alive = true;
    for (const list of listPaths(path, action.fields)) {
      void fetch(readUrl(list, authHeaders(token)), { headers: authHeaders(token) })
        .then(async (r) => (r.ok ? rowsOf((await r.json() as { data?: unknown }).data) : []))
        .then((rows) => { if (alive) setLists((all) => ({ ...all, [list]: rows })); })
        .catch(() => undefined);
    }
    return () => { alive = false; };
  }, [shown, token, path, result]);
  if (!action) return null;
  const { fields } = action;
  const tenant = token ? authHeaders(token)["X-Tenant-ID"] ?? "" : "";
  const appName = fields.find((f) => APP_NAME_FIELDS.includes(f.name))?.name;
  const automatic = (f: Action["fields"][number]) => !f.inPath && (TECHNICAL_FIELDS.includes(f.name) || NEW_ID_FIELDS.includes(f.name) || (f.name === "serviceId" && Boolean(appName)));
  const asked = fields.filter((f) => !automatic(f) && !(tenant && TENANT_FIELDS.includes(f.name)));
  const optionsFor = (f: Action["fields"][number]) => {
    const key = masterKeyFor(f.name);
    return choices(f, path, lists, [...(used[f.name] ?? []), ...(key ? master.values[key] : [])]);
  };
  const visible = [...asked].sort((a, b) => Number(b.required) - Number(a.required));

  const set = (name: string, value: unknown) => {
    if (lifecycle !== "idle") setLifecycle("idle");
    touched.current.add(name);
    setValues((v) => ({ ...v, [name]: value }));
    setFieldErrors((prev) => {
      if (!(name in prev)) return prev;
      const next = { ...prev };
      delete next[name];
      return next;
    });
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setResult(null);
    const clientErrors = validateFields(visible, values);
    if (Object.keys(clientErrors).length > 0) {
      setFieldErrors(clientErrors);
      setError("Please fix the highlighted fields.");
      setLifecycle("error");
      return;
    }
    setFieldErrors({});
    setSaving(true);
    setLifecycle("loading");
    try {
      const key = newIdempotencyKey();
      const own = Object.fromEntries(fields.filter((f) => tenant && TENANT_FIELDS.includes(f.name)).map((f) => [f.name, tenant]));
      const filled: Record<string, unknown> = { ...values, ...own };
      const app = String((appName ? values[appName] : values["name"]) ?? "");
      if (appName && appName !== "service_name") filled[appName] = slug(app);
      for (const f of fields.filter(automatic)) {
        if (IDEMPOTENCY_FIELDS.includes(f.name)) filled[f.name] = key;
        else if (f.name === "serviceId") filled[f.name] = (lists["/api/v1/services"] ?? []).find((s) => s["name"] === app)?.["id"] ?? slug(app);
        else if (NEW_ID_FIELDS.includes(f.name)) filled[f.name] = `${slug(app) || "item"}-${key.slice(0, 8)}`;
      }
      const request = buildRequest(path, fields, filled);
      const res = await fetch(request.url, {
        method: "POST",
        headers: { ...authHeaders(token), "Content-Type": "application/json", "Idempotency-Key": key, "X-Idempotency-Key": key, "X-Request-ID": key, "X-Correlation-ID": key, "X-Client-ID": "developer-portal" },
        body: JSON.stringify(request.body)
      });
      const reply = await res.json().catch(() => null) as {
        data?: unknown;
        detail?: string;
        title?: string;
        errors?: Record<string, string>;
        fieldErrors?: Record<string, string>;
      } | null;
      if (!res.ok) {
        const serverFieldErrors = reply?.fieldErrors ?? reply?.errors;
        if (serverFieldErrors && typeof serverFieldErrors === "object") {
          const mapped: Record<string, string> = {};
          for (const [k, v] of Object.entries(serverFieldErrors)) {
            if (typeof v === "string" && v) mapped[k] = v;
          }
          if (Object.keys(mapped).length > 0) setFieldErrors(mapped);
        }
        const detail = reply?.detail ?? reply?.title;
        setError(detail ? `${problem(res.status)}\n\nDetails for support: ${detail}` : problem(res.status));
        setLifecycle("error");
        return;
      }
      setResult(rowsOf(reply?.data ?? reply ?? {}));
      setLifecycle("created");
      const typed = Object.entries(values).filter((entry): entry is [string, string] => typeof entry[1] === "string" && entry[1] !== "" && !TENANT_FIELDS.includes(entry[0]));
      setUsed((before) => ({ ...before, ...Object.fromEntries(typed.map(([name, value]) => [name, [...new Set([value, ...(before[name] ?? [])])].slice(0, 10)])) }));
      onAdded?.(filled);
    } catch (err) {
      if (err instanceof SyntaxError) {
        setFieldErrors(validateFields(visible, values));
        setError("One of the advanced boxes is not filled in correctly.");
      } else {
        setError("We could not reach the system. Check your connection and try again.");
      }
      setLifecycle("error");
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      {!open && (
        <AppButton compact intent={opened ? "secondary" : "primary"} aria-expanded={opened} onClick={() => setOpened(!opened)}>
          {opened ? "Close" : "Add"}
        </AppButton>
      )}
      {Object.entries(sources).filter(([, s]) => s.createPath).map(([name, s]) => (
        <CreateRecordDialog
          key={name}
          opened={creatingFor === name}
          onClose={() => setCreatingFor(null)}
          title={texts[name]?.createTitle ?? ""}
          path={s.createPath!}
          token={token}
          onCreated={(created) => {
            void api.reload();
            const made = String(created[s.valueKey] ?? created[name] ?? "");
            if (made) { recentlyCreated.current.add(made); set(name, made); }
          }}
        />
      ))}
      {(open || opened) && <Box mt={8} w="100%">
        {!token && <Alert p={8}>Please sign in first, using the button at the top right.</Alert>}
        {token && (
          <form onSubmit={submit} noValidate>
            <Stack gap={8}>
              <SimpleGrid
                cols={{
                  base: 1,
                  sm: visible.length > 1 ? 2 : 1,
                  lg: visible.length > 4 ? 3 : visible.length > 1 ? 2 : 1
                }}
                spacing={8}
                verticalSpacing={8}
              >
                {visible.map((f) => {
                  const fieldLabel = f.name === appName ? "Application" : label(f.name);
                  const fieldError = fieldErrors[f.name];
                  const mono = isMonospaceField(f.name, f.type);
                  const common = {
                    label: fieldLabel,
                    required: f.required,
                    showOptional: !f.required,
                    error: fieldError
                  };
                  if (f.type === "enum") {
                    return (
                      <AppSelect
                        key={f.name}
                        {...common}
                        description="Select one of the allowed options supported by this endpoint."
                        monospace={mono}
                        searchable
                        clearable={!f.required}
                        data={(f.options ?? []).map((value) => ({ value, label: word(value) }))}
                        value={(values[f.name] as string) ?? null}
                        onChange={(v) => set(f.name, v ?? "")}
                      />
                    );
                  }
                  if (f.type === "boolean") {
                    return (
                      <Box key={f.name} pt={{ base: 8, sm: 16 }}>
                        <AppCheckbox
                          label={texts[f.name] ? <LabelWithHint label={fieldLabel} hint={texts[f.name]!.hint} /> : fieldLabel}
                          description={texts[f.name]?.description ?? "Enable or disable this boolean option for the submission."}
                          showOptional={!f.required}
                          error={fieldError}
                          checked={Boolean(values[f.name])}
                          onChange={(e) => set(f.name, e.currentTarget.checked)}
                        />
                      </Box>
                    );
                  }
                  const text = texts[f.name];
                  if (f.type === "integer" || f.type === "number") {
                    return (
                      <AppNumberInput
                        key={f.name}
                        {...common}
                        {...(text ? { label: <LabelWithHint label={fieldLabel} hint={text.hint} /> } : {})}
                        readOnly={derivedSpecs[f.name]?.readOnly}
                        description={text?.description ?? "Enter a numeric value expected by this field."}
                        monospace={mono}
                        showStepper
                        allowDecimal={f.type === "number"}
                        value={(values[f.name] as number) ?? ""}
                        onChange={(v) => set(f.name, v === "" ? "" : Number(v))}
                      />
                    );
                  }
                  if (f.type === "strings") {
                    return (
                      <AppTagsInput
                        key={f.name}
                        {...common}
                        description="Type each value and press Enter to add it to the list."
                        monospace={mono}
                        clearable
                        data={optionsFor(f)}
                        placeholder="Search and pick"
                        value={(values[f.name] as string[]) ?? []}
                        onChange={(v) => set(f.name, v)}
                      />
                    );
                  }
                  if (f.type === "json") {
                    return (
                      <AppJsonInput
                        key={f.name}
                        {...common}
                        monospace
                        clearable
                        copyable
                        description="Advanced. Paste what your technical team gave you."
                        autosize
                        minRows={2}
                        formatOnBlur
                        validationError="This does not look complete"
                        value={(values[f.name] as string) ?? ""}
                        onChange={(v) => set(f.name, v)}
                      />
                    );
                  }
                  const source = sources[f.name];
                  if (source) {
                    const apiOptions = optionsForFormField(source, api.rows[source.kind] ?? [], values);
                    return (
                      <AppSelect
                        key={f.name}
                        {...common}
                        label={<LabelWithHint label={fieldLabel} hint={text?.hint ?? ""} />}
                        description={text?.description}
                        monospace={mono}
                        searchable
                        clearable={!f.required}
                        data={source.createPath && text?.create ? withCreateOption(apiOptions, text.create) : apiOptions}
                        emptyMessage={api.errors[source.kind] ?? text?.empty}
                        value={(values[f.name] as string) || null}
                        onChange={(v) => (v === CREATE_OPTION_VALUE ? setCreatingFor(f.name) : set(f.name, v ?? ""))}
                      />
                    );
                  }
                  const options = optionsFor(f);
                  return (
                    <AppAutocomplete
                      key={f.name}
                      {...common}
                      description="Choose a saved value or enter a custom value."
                      monospace={mono}
                      clearable
                      data={options}
                      limit={50}
                      placeholder={options.length > 0 ? "Search and pick" : "Nothing saved yet: type it once, then pick it"}
                      value={(values[f.name] as string) ?? ""}
                      onChange={(v) => set(f.name, v)}
                    />
                  );
                })}
              </SimpleGrid>
              {error && <Alert p={8} color="red" title="That did not work" style={{ whiteSpace: "pre-line" }}>{error}</Alert>}
              {result && (
                <Alert p={8} color="green" title="Done. This is what happened:">
                  <ScrollArea.Autosize mah={260}>
                    <Table>
                      <Table.Thead><Table.Tr>{Object.keys(result[0] ?? {}).map((c) => <Table.Th key={c}>{label(c)}</Table.Th>)}</Table.Tr></Table.Thead>
                      <Table.Tbody>{result.map((row, i) => <Table.Tr key={i}>{Object.keys(result[0] ?? {}).map((c) => <Table.Td key={c} style={{ overflowWrap: "anywhere" }}>{c === "field" ? label(String(row[c])) : cell(row[c], c === "value" ? String(row["field"] ?? c) : c)}</Table.Td>)}</Table.Tr>)}</Table.Tbody>
                    </Table>
                  </ScrollArea.Autosize>
                </Alert>
              )}
              <Group justify="flex-end" gap={8}>
                <AppButton
                  type="submit"
                  loading={saving}
                  lifecycle={lifecycle}
                  loadingText="Submitting…"
                  createdText="Submitted"
                  errorText="Retry submit"
                >
                  Submit
                </AppButton>
              </Group>
            </Stack>
          </form>
        )}
      </Box>}
    </>
  );
}
