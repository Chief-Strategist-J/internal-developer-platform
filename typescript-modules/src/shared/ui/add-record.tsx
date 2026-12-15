"use client";

import React, { useEffect, useState } from "react";
import { useLocalStorage } from "@mantine/hooks";
import { useMasterData } from "../master-data";
import { choices, listPaths, masterKeyFor, Rows, slug } from "../utils.lookups";
import { Alert, Autocomplete, Button, Box, Checkbox, JsonInput, NumberInput, ScrollArea, Select, SimpleGrid, Stack, Table, TagsInput } from "@mantine/core";
import FORMS from "../create-forms.json";
import TITLES from "../plain-titles.json";
import { label, problem, word } from "../utils.plain";
import { authHeaders, cell, rowsOf, readUrl } from "../utils.live";
import { Action, buildRequest } from "../utils.actions";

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
// Created by the system, so nobody has to make one up.
const NEW_ID_FIELDS = ["id", "runId"];
const TECHNICAL_FIELDS = ["publicId", "correlationId", "externalId", ...IDEMPOTENCY_FIELDS];
const APP_NAME_FIELDS = ["appName", "service_name", "workloadName"];

interface AddRecordProps { path: string; token: string; open?: boolean; onAdded?: () => void }

/** The form appears on the page itself: behind its button, or straight away with `open`. */
export function AddRecord({ path, token, open = false, onAdded }: AddRecordProps) {
  const action = ACTIONS[path];
  const [opened, setOpened] = useState(false);
  const [values, setValues] = useState<Record<string, unknown>>({});
  const [error, setError] = useState("");
  const [result, setResult] = useState<Array<Record<string, unknown>> | null>(null);
  const [saving, setSaving] = useState(false);
  const master = useMasterData();
  const [lists, setLists] = useState<Record<string, Rows>>({});
  const [used, setUsed] = useLocalStorage<Record<string, string[]>>({ key: "idp-used-values", defaultValue: {} });
  const shown = open || opened;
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
  // The system fills these in, so people are never asked for them.
  const appName = fields.find((f) => APP_NAME_FIELDS.includes(f.name))?.name;
  const automatic = (f: Action["fields"][number]) => !f.inPath && (TECHNICAL_FIELDS.includes(f.name) || NEW_ID_FIELDS.includes(f.name) || (f.name === "serviceId" && Boolean(appName)));
  const asked = fields.filter((f) => !automatic(f) && !(tenant && TENANT_FIELDS.includes(f.name)));
  const optionsFor = (f: Action["fields"][number]) => {
    const key = masterKeyFor(f.name);
    return choices(f, path, lists, [...(used[f.name] ?? []), ...(key ? master.values[key] : [])]);
  };
  // Every field shows at once, the required ones first.
  const visible = [...asked].sort((a, b) => Number(b.required) - Number(a.required));

  const set = (name: string, value: unknown) => setValues((v) => ({ ...v, [name]: value }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError("");
    setResult(null);
    try {
      const key = crypto.randomUUID();
      const own = Object.fromEntries(fields.filter((f) => tenant && TENANT_FIELDS.includes(f.name)).map((f) => [f.name, tenant]));
      const filled: Record<string, unknown> = { ...values, ...own };
      const app = String((appName ? values[appName] : values["name"]) ?? "");
      // The cluster only accepts lowercase-with-dashes names.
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
      const reply = await res.json().catch(() => null) as { data?: unknown; detail?: string; title?: string } | null;
      if (!res.ok) {
        const detail = reply?.detail ?? reply?.title;
        setError(detail ? `${problem(res.status)}\n\nDetails for support: ${detail}` : problem(res.status));
        return;
      }
      setResult(rowsOf(reply?.data ?? reply ?? {}));
      const typed = Object.entries(values).filter((e): e is [string, string] => typeof e[1] === "string" && e[1] !== "" && !TENANT_FIELDS.includes(e[0]));
      setUsed((before) => ({ ...before, ...Object.fromEntries(typed.map(([name, value]) => [name, [...new Set([value, ...(before[name] ?? [])])].slice(0, 10)])) }));
      onAdded?.();
    } catch (err) {
      setError(err instanceof SyntaxError ? "One of the advanced boxes is not filled in correctly." : "We could not reach the system. Check your connection and try again.");
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      {!open && <Button size="xs" variant={opened ? "default" : "filled"} aria-expanded={opened} onClick={() => setOpened(!opened)}>{opened ? "Close" : "Add"}</Button>}
      {(open || opened) && <Box mt="xs" w="100%">
        {!token && <Alert>Please sign in first, using the button at the top right.</Alert>}
        {token && (
          <form onSubmit={submit}>
            <Stack gap="xs">
              <SimpleGrid cols={{ base: 1, sm: visible.length > 2 ? 2 : 1 }} spacing="sm" verticalSpacing="xs">
              {visible.map((f) => {
                const common = { label: label(f.name), required: f.required };
                if (f.type === "enum") return <Select key={f.name} {...common} data={(f.options ?? []).map((value) => ({ value, label: word(value) }))} value={(values[f.name] as string) ?? null} onChange={(v) => set(f.name, v ?? "")} comboboxProps={{ zIndex: 500 }} />;
                if (f.type === "boolean") return <Checkbox key={f.name} pt={{ base: 0, sm: 22 }} label={common.label} checked={Boolean(values[f.name])} onChange={(e) => set(f.name, e.currentTarget.checked)} />;
                if (f.type === "integer" || f.type === "number") return <NumberInput key={f.name} {...common} allowDecimal={f.type === "number"} value={(values[f.name] as number) ?? ""} onChange={(v) => set(f.name, v === "" ? "" : Number(v))} />;
                if (f.type === "strings") return <TagsInput key={f.name} {...common} data={optionsFor(f)} placeholder="Search and pick" value={(values[f.name] as string[]) ?? []} onChange={(v) => set(f.name, v)} comboboxProps={{ zIndex: 500 }} />;
                if (f.type === "json") return <JsonInput key={f.name} {...common} description="Advanced. Paste what your technical team gave you." autosize minRows={2} formatOnBlur validationError="This does not look complete" value={(values[f.name] as string) ?? ""} onChange={(v) => set(f.name, v)} />;
                const options = optionsFor(f);
                return <Autocomplete key={f.name} {...common} {...(f.name === appName ? { label: "Application" } : {})} data={options} limit={50} placeholder={options.length > 0 ? "Search and pick" : "Nothing saved yet: type it once, then pick it"} value={(values[f.name] as string) ?? ""} onChange={(v) => set(f.name, v)} comboboxProps={{ zIndex: 500 }} />;
              })}
              </SimpleGrid>
              {error && <Alert color="red" title="That did not work" style={{ whiteSpace: "pre-line" }}>{error}</Alert>}
              {result && (
                <Alert color="green" title="Done. This is what happened:">
                  <ScrollArea.Autosize mah={260}>
                    <Table fz="xs">
                      <Table.Thead><Table.Tr>{Object.keys(result[0] ?? {}).map((c) => <Table.Th key={c}>{label(c)}</Table.Th>)}</Table.Tr></Table.Thead>
                      <Table.Tbody>{result.map((row, i) => <Table.Tr key={i}>{Object.keys(result[0] ?? {}).map((c) => <Table.Td key={c} style={{ overflowWrap: "anywhere" }}>{c === "field" ? label(String(row[c])) : cell(row[c], c === "value" ? String(row["field"] ?? c) : c)}</Table.Td>)}</Table.Tr>)}</Table.Tbody>
                    </Table>
                  </ScrollArea.Autosize>
                </Alert>
              )}
              <Button type="submit" loading={saving} style={{ alignSelf: "flex-start" }}>Submit</Button>
            </Stack>
          </form>
        )}
      </Box>}
    </>
  );
}
