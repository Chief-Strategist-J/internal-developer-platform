"use client";

import React, { useEffect, useRef, useState } from "react";
import { Alert, Box, Group, Paper, ScrollArea, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { useLocalStorage } from "@mantine/hooks";
import { derivedNumberValue, FORM_DERIVED_NUMBERS, FORM_FIELD_SOURCES, FORM_LIST_KINDS, optionsForFormField } from "../backend-lists";
import { FORM_FIELD_TEXTS } from "../form-field-hints";
import { useListRows } from "../use-backend-list";
import { CREATE_OPTION_VALUE, withCreateOption } from "../utils.create";
import { newIdempotencyKey } from "../utils.keys";
import { shouldClearPick, shouldFillDerived } from "../utils.picks";
import { CreateRecordDialog } from "./create-dialog";
import { CREATE_PATHS, kindFor } from "../ref-options";
import { RefInput } from "./ref-input";
import { LabelWithHint } from "./info-hint";
import FORMS from "../create-forms.json";
import { useMasterData } from "../master-data";
import TITLES from "../plain-titles.json";
import { Action, buildRequest } from "../utils.actions";
import { authHeaders, cell, readUrl, rowsOf } from "../utils.live";
import { choices, listPaths, masterKeyFor, Rows, slug } from "../utils.lookups";
import { label, problem, word } from "../utils.plain";
import { ActionLifecycle, AppButton } from "./action-button";
import { AppAutocomplete, AppCheckbox, AppJsonInput, AppNumberInput, AppSelect, AppTagsInput, AppTextInput } from "./inputs";
import { parseProblemPayload, type ProblemDetails } from "../errors/problem";
import { ProblemAlert } from "./problem-alert";
import { UI_SPACE } from "../theme/theme";
import { fetchAllPages } from "../utils.pages";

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

function parseProjectIdMap(raw: unknown): Record<string, string> {
  if (typeof raw !== "string" || !raw.trim()) return {};
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return {};
    const out: Record<string, string> = {};
    for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
      if (typeof v === "string") out[k] = v;
    }
    return out;
  } catch {
    return {};
  }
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
          : val === undefined || val === null || String(val).trim() === "";
      if (empty) {
        errors[f.name] = `${label(f.name)} is required`;
        continue;
      }
    }
    if (f.requiredUnless && !val && !currentValues[f.requiredUnless]) {
      errors[f.name] = `Enter ${label(f.name)} or ${label(f.requiredUnless)}`;
    }
    if (val !== undefined && val !== null && val !== "") {
      if (f.minLength !== undefined && String(val).trim().length < f.minLength) errors[f.name] = `${label(f.name)} must be at least ${f.minLength} characters`;
      if (f.pattern && !new RegExp(f.pattern).test(String(val))) errors[f.name] = f.patternHint ?? `${label(f.name)} has an invalid format`;
      if (f.min !== undefined && Number(val) < f.min) errors[f.name] = `${label(f.name)} must be at least ${f.min}`;
      if (f.max !== undefined && Number(val) > f.max) errors[f.name] = `${label(f.name)} must be at most ${f.max}`;
    }
    if (f.type === "json" && typeof val === "string" && val.trim() !== "") {
      try {
        const parsed = JSON.parse(val) as unknown;
        if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
          errors[f.name] = "Enter a JSON object (key-value pairs), not a bare number, string, or array.";
          continue;
        }
        if (f.name === "existing_project_ids") {
          for (const [regionKey, projVal] of Object.entries(parsed as Record<string, unknown>)) {
            if (typeof projVal !== "string" || !projVal.trim()) {
              errors[f.name] = `Project identifier for region "${regionKey}" must be a non-empty text string.`;
              break;
            }
          }
        }
      } catch {
        errors[f.name] = "Enter valid JSON object syntax.";
      }
    }
  }
  return errors;
}

interface AddRecordProps {
  path: string;
  token: string;
  open?: boolean;
  inDialog?: boolean;
  maxCols?: 1 | 2 | 3;
  onSignIn?: () => void;
  onCancel?: () => void;
  onAdded?: (values?: Record<string, unknown>, response?: Record<string, unknown>) => void;
}

const KNOWN_DATA_CLASSES = ["eu-pii", "gdpr", "sovereign-eu", "fedramp", "itar", "us-sovereign"] as const;

function inferFieldFromError(
  visibleFields: readonly Action["fields"][number][],
  detailText: string
): Record<string, string> {
  const matched: Record<string, string> = {};
  const patterns: ReadonlyArray<readonly [RegExp, readonly string[]]> = [
    [/region/i, ["regions", "region", "primaryRegion", "drRegion"]],
    [/type_ref|environment type/i, ["type_ref", "environment"]],
    [/class_ref|environment class/i, ["class_ref"]],
    [/data.?class/i, ["data_classes"]],
    [/app_ref|application/i, ["app_ref", "appName", "service_name"]],
    [/role/i, ["requester_roles", "approver_roles"]],
    [/project|existing_project_ids/i, ["existing_project_ids", "gcpProjectId"]]
  ];
  for (const [pattern, candidates] of patterns) {
    if (!pattern.test(detailText)) continue;
    const hit = visibleFields.find((f) => candidates.includes(f.name));
    if (hit) matched[hit.name] = detailText;
  }
  return matched;
}

export function AddRecord({ path, token, open = false, inDialog = false, maxCols, onSignIn, onCancel, onAdded }: AddRecordProps) {
  const action = ACTIONS[path];
  const [opened, setOpened] = useState(false);
  const [values, setValues] = useState<Record<string, unknown>>({});
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState<ProblemDetails | null>(null);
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
      void fetchAllPages(readUrl(list, authHeaders(token)), { headers: authHeaders(token) })
        .then(({ response, body }) => (response.ok ? rowsOf(body?.data) : []))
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
  const envTypes = lists["/v1/env-types"] ?? [];
  const envClasses = lists["/v1/env-classes"] ?? [];
  const selectedEnvType = path === "/v1/environments"
    ? envTypes.find((t) => String(t["id"] ?? "") === String(values["type_ref"] ?? "") || String(t["name"] ?? "") === String(values["type_ref"] ?? ""))
    : undefined;
  const selectedEnvClass = selectedEnvType
    ? envClasses.find((c) => String(c["id"] ?? "") === String(selectedEnvType["class_ref"] ?? ""))
    : undefined;
  const allowedEnvRegions = Array.isArray(selectedEnvClass?.["allowed_regions"])
    ? selectedEnvClass["allowed_regions"].map(String).filter(Boolean)
    : [...new Set(envClasses.flatMap((c) => (Array.isArray(c["allowed_regions"]) ? c["allowed_regions"].map(String) : [])))];
  const classApproverRoles = [...new Set(envClasses.flatMap((c) => (Array.isArray(c["approver_roles"]) ? c["approver_roles"].map(String) : [])))];

  const optionsFor = (f: Action["fields"][number]) => {
    const key = masterKeyFor(f.name);
    const base = choices(f, path, lists, [...(used[f.name] ?? []), ...(key ? master.values[key] : [])]);
    if (path === "/v1/environments") {
      if (f.name === "regions") return [...new Set([...allowedEnvRegions, ...base])];
      if (f.name === "data_classes") return [...new Set([...KNOWN_DATA_CLASSES, ...base])];
      if (f.name === "requester_roles") return [...new Set([...classApproverRoles, ...base])];
    }
    return base;
  };
  const visible = [...asked]
    .filter((f) => !(path === "/v1/environments" && f.name === "existing_project_ids" && values["mode"] !== "adopt"))
    .sort((a, b) => Number(b.required) - Number(a.required));
  const requiredFields = visible.filter((f) => f.required);
  const optionalFields = visible.filter((f) => !f.required);
  const requiredInputs = requiredFields.filter((f) => f.type !== "boolean");
  const requiredBooleans = requiredFields.filter((f) => f.type === "boolean");
  const optionalInputs = optionalFields.filter((f) => f.type !== "boolean");
  const optionalBooleans = optionalFields.filter((f) => f.type === "boolean");

  const set = (name: string, value: unknown) => {
    if (lifecycle !== "idle") setLifecycle("idle");
    touched.current.add(name);
    setValues((v) => {
      const next = { ...v, [name]: value };
      if (path === "/v1/environments" && name === "mode" && value !== "adopt") {
        delete next["existing_project_ids"];
      }
      return next;
    });
    setFieldErrors((prev) => {
      if (!(name in prev)) return prev;
      const next = { ...prev };
      delete next[name];
      return next;
    });
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    // WHY: a create dialog is a portal, so React would bubble its submit into the form that opened it.
    e.stopPropagation();
    setError(null);
    setResult(null);
    const clientErrors = validateFields(visible, values);
    if (Object.keys(clientErrors).length > 0) {
      setFieldErrors(clientErrors);
      setError({
        title: "Validation required",
        detail: "Please complete all highlighted required fields before submitting."
      });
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
        headers: { ...authHeaders(token), "Content-Type": "application/json", "Idempotency-Key": key, "X-Idempotency-Key": key, "X-Request-ID": key, "X-Correlation-ID": key },
        body: JSON.stringify(request.body)
      });
      const reply = await res.json().catch(() => null) as {
        data?: unknown;
        detail?: string;
        title?: string;
        code?: string;
        status?: number;
        traceId?: string;
        requestId?: string;
        errors?: Record<string, string>;
        fieldErrors?: Record<string, string>;
      } | null;
      if (!res.ok) {
        const detailText = reply?.detail ?? problem(res.status);
        const serverFieldErrors = reply?.fieldErrors ?? reply?.errors;
        const mapped: Record<string, string> = {};
        if (serverFieldErrors && typeof serverFieldErrors === "object") {
          for (const [k, v] of Object.entries(serverFieldErrors)) {
            if (typeof v === "string" && v) mapped[k] = v;
          }
        }
        const inferred = Object.keys(mapped).length > 0 ? mapped : inferFieldFromError(visible, detailText);
        if (Object.keys(inferred).length > 0) setFieldErrors(inferred);
        const regionGuidance =
          path === "/v1/environments" && /region/i.test(detailText) && allowedEnvRegions.length > 0
            ? ` Allowed regions for ${String(selectedEnvClass?.["name"] ?? selectedEnvType?.["id"] ?? "selected class")}: ${allowedEnvRegions.join(", ")}.`
            : "";
        setError(parseProblemPayload(res.status, reply, `${detailText}${regionGuidance}`));
        setLifecycle("error");
        return;
      }
      setResult(rowsOf(reply?.data ?? reply ?? {}));
      setLifecycle("created");
      const typed = Object.entries(values).filter((entry): entry is [string, string] => typeof entry[1] === "string" && entry[1] !== "" && !TENANT_FIELDS.includes(entry[0]));
      setUsed((before) => ({ ...before, ...Object.fromEntries(typed.map(([name, value]) => [name, [...new Set([value, ...(before[name] ?? [])])].slice(0, 10)])) }));
      onAdded?.(filled, (reply?.data ?? reply ?? undefined) as Record<string, unknown> | undefined);
    } catch (err) {
      if (err instanceof SyntaxError) {
        setFieldErrors(validateFields(visible, values));
        setError({
          title: "Invalid formatting",
          detail: "One of the JavaScript Object Notation fields does not contain valid syntax."
        });
      } else {
        setError({
          title: "Network error",
          detail: "Could not reach the platform server. Check your connection and try again."
        });
      }
      setLifecycle("error");
    } finally {
      setSaving(false);
    }
  };

  const gridCols = (count: number) => {
    const cap = maxCols ?? (inDialog ? 2 : 3);
    return {
      base: 1,
      sm: count > 1 && cap >= 2 ? 2 : 1,
      lg: count > 4 && cap >= 3 ? 3 : count > 1 && cap >= 2 ? 2 : 1
    };
  };

  const renderFieldControl = (f: Action["fields"][number]) => {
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
        <AppCheckbox
          key={f.name}
          label={texts[f.name] ? <LabelWithHint label={fieldLabel} hint={texts[f.name]!.hint} /> : fieldLabel}
          description={texts[f.name]?.description ?? "Enable or disable this boolean option for the submission."}
          showOptional={!f.required}
          error={fieldError}
          checked={Boolean(values[f.name])}
          onChange={(e) => set(f.name, e.currentTarget.checked)}
        />
      );
    }
    const text = texts[f.name];
    if (f.type === "integer" || f.type === "number") {
      const isReadOnly = Boolean(derivedSpecs[f.name]?.readOnly);
      return (
        <AppNumberInput
          key={f.name}
          {...common}
          {...(text ? { label: <LabelWithHint label={fieldLabel} hint={text.hint} /> } : {})}
          readOnly={isReadOnly}
          styles={isReadOnly ? { input: { backgroundColor: "var(--bg-input-disabled)", cursor: "default" } } : undefined}
          description={text?.description ?? "Enter a numeric value expected by this field."}
          monospace={mono}
          showStepper={!isReadOnly}
          allowDecimal={f.type === "number"}
          value={(values[f.name] as number) ?? ""}
          onChange={(v) => set(f.name, v === "" ? "" : Number(v))}
        />
      );
    }
    if (f.type === "strings") {
      const tagOptions = optionsFor(f);
      const tagDescription =
        path === "/v1/environments" && f.name === "regions"
          ? selectedEnvClass
            ? `Allowed regions for ${String(selectedEnvClass["name"] || selectedEnvClass["id"])}: ${allowedEnvRegions.length > 0 ? allowedEnvRegions.join(", ") : "None configured"}.`
            : allowedEnvRegions.length > 0
              ? `Valid class regions available: ${allowedEnvRegions.join(", ")}. Select an environment type to narrow this list.`
              : "Select cloud regions permitted by the environment class."
          : path === "/v1/environments" && f.name === "data_classes"
            ? "Optional data residency classification tags (eu-pii/gdpr require europe-* regions; fedramp/itar require us-* regions)."
            : "Select an existing option or type a value and press Enter.";
      return (
        <AppTagsInput
          key={f.name}
          {...common}
          description={tagDescription}
          monospace={mono}
          clearable
          data={tagOptions}
          placeholder={tagOptions.length > 0 ? "Search and pick allowed options" : "Type value and press Enter"}
          value={(values[f.name] as string[]) ?? []}
          onChange={(v) => set(f.name, v)}
        />
      );
    }
    if (f.name === "existing_project_ids" && path === "/v1/environments") {
      const pickedRegions = Array.isArray(values["regions"]) ? (values["regions"] as string[]).filter(Boolean) : [];
      const currentMap = parseProjectIdMap(values[f.name]);
      if (pickedRegions.length === 0) {
        return (
          <AppTextInput
            key={f.name}
            label={fieldLabel}
            showOptional
            disabled
            description="Select one or more regions first to assign existing project identifiers per region."
            value=""
            onChange={() => undefined}
          />
        );
      }
      return (
        <Stack key={f.name} gap={8}>
          {pickedRegions.map((regionName) => (
            <AppTextInput
              key={`${f.name}-${regionName}`}
              label={`Existing project identifier (${regionName})`}
              description={`Google Cloud project identifier already provisioned in region ${regionName}.`}
              showOptional
              monospace
              clearable
              error={fieldError}
              value={currentMap[regionName] ?? ""}
              onChange={(e) => {
                const updated = { ...currentMap };
                const valText = e.currentTarget.value.trim();
                if (valText) updated[regionName] = valText;
                else delete updated[regionName];
                set(f.name, Object.keys(updated).length > 0 ? JSON.stringify(updated) : "");
              }}
            />
          ))}
        </Stack>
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
          description="Enter a valid JSON object with string keys and values."
          autosize
          minRows={2}
          formatOnBlur
          validationError="Enter a valid JSON object"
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
    if (path === "/v1/environments" && f.name === "type_ref" && envTypes.length > 0) {
      const typeOptions = envTypes
        .map((t) => {
          const id = String(t["id"] ?? "");
          const name = String(t["name"] ?? "");
          const clsId = String(t["class_ref"] ?? "");
          const cls = envClasses.find((c) => String(c["id"] ?? "") === clsId);
          const regions = Array.isArray(cls?.["allowed_regions"]) ? cls["allowed_regions"].map(String).join(", ") : "";
          if (!id) return null;
          return {
            value: id,
            label: name && name !== id ? `${name} (${id})${regions ? ` — ${regions}` : ""}` : `${id}${regions ? ` — ${regions}` : ""}`
          };
        })
        .filter((o): o is { value: string; label: string } => o !== null);
      return (
        <AppSelect
          key={f.name}
          {...common}
          description={
            selectedEnvClass
              ? `Class: ${String(selectedEnvClass["name"] || selectedEnvClass["id"])} · Allowed regions: ${allowedEnvRegions.join(", ") || "None"}`
              : "Select an environment type backed by a registered environment class."
          }
          monospace={mono}
          searchable
          clearable={!f.required}
          data={typeOptions}
          emptyMessage="No environment types registered yet."
          value={(values[f.name] as string) || null}
          onChange={(v) => set(f.name, v ?? "")}
        />
      );
    }
    const options = optionsFor(f);
    const kind = kindFor(fieldLabel);
    // A form never offers to pick the very thing it creates.
    if (kind && CREATE_PATHS[kind] !== path) {
      return <RefInput key={f.name} {...common} monospace={mono} data={options} limit={50} value={(values[f.name] as string) ?? ""} onChange={(e) => set(f.name, e.currentTarget.value)} />;
    }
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
          onSignIn={onSignIn}
          onCreated={(created) => {
            void api.reload();
            const made = String(created[s.valueKey] ?? created[name] ?? "");
            if (made) { recentlyCreated.current.add(made); set(name, made); }
          }}
        />
      ))}
      {(open || opened) && <Box mt={inDialog ? 0 : UI_SPACE.sm} w="100%">
        {!token && (
          <Alert p={16} color="red" title="Authentication required">
            <Group justify="space-between" align="center" wrap="wrap" gap={8}>
              <Text size="sm">Your session is not signed in. Sign in to submit this form.</Text>
              {onSignIn && <AppButton compact onClick={onSignIn}>Sign in</AppButton>}
            </Group>
          </Alert>
        )}
        {token && (
          <form onSubmit={submit} noValidate>
            <Stack gap={16}>
              {requiredInputs.length > 0 && (
                <SimpleGrid cols={gridCols(requiredInputs.length)} spacing={16} verticalSpacing={16}>
                  {requiredInputs.map(renderFieldControl)}
                </SimpleGrid>
              )}
              {requiredBooleans.length > 0 && (
                <Group wrap="wrap" gap={16}>
                  {requiredBooleans.map(renderFieldControl)}
                </Group>
              )}
              {optionalFields.length > 0 && (
                <Paper withBorder p={16} radius="lg" bg="var(--bg-surface-elevated)">
                  <Stack gap={16}>
                    <Text
                      size="xs"
                      fw={600}
                      tt="uppercase"
                      lts="0.06em"
                      c="var(--text-primary)"
                      pb={8}
                      style={{ borderBottom: "1px solid var(--border-subtle)" }}
                    >
                      Optional settings
                    </Text>
                    {optionalInputs.length > 0 && (
                      <SimpleGrid cols={gridCols(optionalInputs.length)} spacing={16} verticalSpacing={16}>
                        {optionalInputs.map(renderFieldControl)}
                      </SimpleGrid>
                    )}
                    {optionalBooleans.length > 0 && (
                      <Paper withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)">
                        <Group wrap="wrap" gap={UI_SPACE.lg}>
                          {optionalBooleans.map(renderFieldControl)}
                        </Group>
                      </Paper>
                    )}
                  </Stack>
                </Paper>
              )}
              {error && (
                <ProblemAlert
                  p={16}
                  problem={{ ...error, title: error.title ?? "Request failed" }}
                  actions={
                    error.unauthenticated && onSignIn ? (
                      <AppButton compact onClick={() => { setError(null); onSignIn(); }}>
                        Sign in again
                      </AppButton>
                    ) : undefined
                  }
                />
              )}
              {result && (
                <Alert p={UI_SPACE.lg} color="green" title="Done. This is what happened:">
                  <ScrollArea.Autosize mah={260}>
                    <Table.ScrollContainer minWidth={Math.max(Object.keys(result[0] ?? {}).length * 120, 360)}>
                      <Table>
                        <Table.Thead><Table.Tr>{Object.keys(result[0] ?? {}).map((c) => <Table.Th key={c}>{label(c)}</Table.Th>)}</Table.Tr></Table.Thead>
                        <Table.Tbody>{result.map((row, i) => <Table.Tr key={i}>{Object.keys(result[0] ?? {}).map((c) => <Table.Td key={c} style={{ overflowWrap: "anywhere" }}>{c === "field" ? label(String(row[c])) : cell(row[c], c === "value" ? String(row["field"] ?? c) : c)}</Table.Td>)}</Table.Tr>)}</Table.Tbody>
                      </Table>
                    </Table.ScrollContainer>
                  </ScrollArea.Autosize>
                </Alert>
              )}
              <Group justify="flex-end" gap={UI_SPACE.sm} wrap="wrap" pt={inDialog ? UI_SPACE.sm : undefined} style={inDialog ? { borderTop: "1px solid var(--border-subtle)" } : undefined}>
                {onCancel && (
                  <AppButton intent="secondary" onClick={onCancel}>
                    Cancel
                  </AppButton>
                )}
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
