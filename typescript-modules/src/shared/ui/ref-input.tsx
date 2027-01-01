"use client";

import React, { createContext, useContext, useEffect, useRef, useState } from "react";
import { Anchor, type ComboboxData, Stack } from "@mantine/core";
import { toSnapshot, type InventoryWire } from "../cluster-inventory";
import { CREATE_PATHS, OPEN_FEATURES, createdRef, kindFor, listPathFor, optionsFor, rowsToRefs, type RefKind, type RefRow, type RefSources } from "../ref-options";
import { UI_SPACE } from "../theme/theme";
import { AppButton } from "./action-button";
import { createFields } from "./add-record";
import { CreateRecordDialog } from "./create-dialog";
import { authHeaders } from "../utils.live";
import { AppAutocomplete, AppSelect, type AppAutocompleteProps } from "./inputs";
import { fetchAllPages } from "../utils.pages";

const EMPTY: RefSources = { tenant: "", snapshot: null, services: [], repositories: [] };
const RefContext = createContext<RefSources & { token: string; baseUrl: string; version: number; refresh: () => void }>({ ...EMPTY, token: "", baseUrl: "", version: 0, refresh: () => {} });

async function read<T>(url: string, token: string): Promise<T | null> {
  const res = await fetchAllPages(url, { headers: authHeaders(token), cache: "no-store" }).catch(() => null);
  return res?.response.ok ? (res.body as T | null) : null;
}

/** Last answer of each list, so a field shows its choices at once and then refreshes them. */
const cache = new Map<string, RefRow[]>();

/** Requests still on the wire, so fields that appear together share one per list. */
const pending = new Map<string, Promise<RefRow[]>>();

function loadRows(kind: RefKind, url: string, token: string): Promise<RefRow[]> {
  const key = `${token} ${url}`;
  const running = pending.get(key);
  if (running) return running;
  const request: Promise<RefRow[]> = read<unknown>(url, token).then((body) => {
    if (body !== null) cache.set(url, rowsToRefs(kind, body));
    return cache.get(url) ?? [];
  }).finally(() => { if (pending.get(key) === request) pending.delete(key); });
  pending.set(key, request);
  return request;
}

const ONE_ANSWER: readonly RefKind[] = ["appId", "deploymentId", "rolloutId", "gatewayId", "serviceId"];
const PREFETCH: readonly RefKind[] = ["cluster", "environment", "appId", "deploymentId"];

export function RefDataProvider({ token, baseUrl, children }: { token: string; baseUrl: string; children: React.ReactNode }) {
  const [sources, setSources] = useState<RefSources>(EMPTY);
  const [version, setVersion] = useState(0);
  useEffect(() => {
    cache.clear();
    if (!token) { setSources(EMPTY); return; }
    const tenant = authHeaders(token)["X-Tenant-ID"] ?? "";
    for (const kind of PREFETCH) {
      const path = listPathFor(kind, { ...EMPTY, tenant });
      if (path) void loadRows(kind, `${baseUrl}${path}`, token);
    }
    let live = true;
    void Promise.all([
      read<{ data?: InventoryWire }>(`${baseUrl}/api/v1/deployments/workloads`, token),
      read<{ data?: { publicId?: string; id?: string; name?: string }[] }>(`${baseUrl}/api/v1/services`, token),
      read<{ data?: { owner: string; name: string }[] }>(`${baseUrl}/api/v1/source-control/repositories`, token)
    ]).then(([inventory, services, repos]) => {
      if (!live) return;
      setSources({
        tenant: authHeaders(token)["X-Tenant-ID"] ?? "",
        snapshot: inventory?.data ? toSnapshot(inventory.data) : null,
        services: (services?.data ?? []).map((s) => ({ id: s.publicId ?? s.id ?? "", name: s.name ?? "" })),
        repositories: (repos?.data ?? []).map((r) => `${r.owner}/${r.name}`)
      });
    });
    return () => { live = false; };
  }, [token, baseUrl, version]);
  // A request sent before a create would answer without the new record.
  const refresh = () => { pending.clear(); setVersion((v) => v + 1); };
  return <RefContext.Provider value={{ ...sources, token, baseUrl, version, refresh }}>{children}</RefContext.Provider>;
}

/** The session and list refresh the provider holds, for other list-backed fields. */
export const useRefSession = () => useContext(RefContext);

type Change = { currentTarget: { value: string }; target: { value: string } };
export type RefInputProps = Omit<AppAutocompleteProps, "onChange" | "data"> & { onChange?: (event: Change) => void; data?: ComboboxData };

export function RefInput({ label, value, onChange, monospace, ...rest }: RefInputProps) {
  const sources = useContext(RefContext);
  const name = label ?? rest["aria-label"];
  const kind = typeof name === "string" ? kindFor(name) : null;
  const [rows, setRows] = useState<RefRow[]>([]);
  const [creating, setCreating] = useState(false);
  const { token, baseUrl, version, refresh } = sources;
  const listPath = kind && token ? listPathFor(kind, sources) : null;
  useEffect(() => {
    if (!listPath || !kind) { setRows([]); return; }
    let live = true;
    setRows(cache.get(`${baseUrl}${listPath}`) ?? []);
    void loadRows(kind, `${baseUrl}${listPath}`, token).then((next) => { if (live) setRows(next); });
    return () => { live = false; };
  }, [listPath, kind, token, baseUrl, version]);
  const names = new Map(rows.map((r) => [r.value, r.label]));
  const given = (rest.data ?? []).flatMap((d) => typeof d === "string" ? [d] : "value" in d ? [String(d.value)] : []);
  const options = [...new Set([...optionsFor(kind, sources), ...names.keys(), ...given])];
  const feature = kind ? OPEN_FEATURES[kind] : undefined;
  // Choices held when the other screen was opened, so the one added there gets picked on return.
  const before = useRef<Set<string> | null>(null);
  const createPath = kind ? CREATE_PATHS[kind] : undefined;
  const canCreate = Boolean(token && createPath && createFields(createPath));
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;
  const emit = (next: string) => onChangeRef.current?.({ currentTarget: { value: next }, target: { value: next } });
  // A required field with a single possible answer is filled in; it stays editable.
  const fills = kind === "cluster" || kind === "tenant" || (Boolean(rest.required) && kind !== null && ONE_ANSWER.includes(kind));
  const only = fills && options.length === 1 ? options[0]! : "";
  // Emptying the field by hand keeps it empty, so it is reported as missing.
  const cleared = useRef(false);
  useEffect(() => {
    if (only && value === "" && !cleared.current) onChangeRef.current?.({ currentTarget: { value: only }, target: { value: only } });
  }, [only, value]);
  const added = before.current ? options.filter((o) => !before.current!.has(o)) : [];
  const picked = added.length === 1 ? added[0]! : "";
  useEffect(() => {
    if (!picked) return;
    before.current = null;
    if (!value) emit(picked);
  }, [picked]);
  return (
    <Stack gap={UI_SPACE.sm}>
      {kind === "serverId" ? (
        <AppSelect label={label} required={rest.required} disabled={rest.disabled} error={rest.error} searchable placeholder="Choose a server" data={rows} value={value ? String(value) : null} onChange={(next) => emit(next ?? "")} />
      ) : <AppAutocomplete
        clearable
        {...rest}
        label={label}
        value={value}
        data={options}
        renderOption={({ option }) => { const name = names.get(option.value); return name && name !== option.value ? `${name} (${option.value})` : option.value; }}
        monospace={monospace ?? (kind === "serviceId" || kind === "imageDigest")}
        onChange={(next) => { cleared.current = next === ""; emit(next); }}
        dropdownMaxHeight={260}
        filter={({ options: all, search }) => {
          const items = all as { value: string; label: string }[];
          const q = search.trim().toLowerCase();
          return !q || items.some((o) => o.value === search) ? items : items.filter((o) => `${names.get(o.value) ?? ""} ${o.value}`.toLowerCase().includes(q));
        }}
      />}
      {canCreate && <AppButton intent="subtle" compact w="fit-content" onClick={() => setCreating(true)}>{options.length ? "Create new" : "None yet: create one"}</AppButton>}
      {!canCreate && token && feature && <Anchor size="sm" w="fit-content" href={`#${feature.id}`} target="_blank" onClick={() => { before.current = new Set(options); window.addEventListener("focus", refresh, { once: true }); }}>{options.length ? "Add" : "None yet: add one"} in {feature.name} (new tab)</Anchor>}
      {canCreate && creating && <CreateRecordDialog opened title={`Create new ${String(label).replace(/ (ID|name)$/i, "").toLowerCase()}`} path={createPath!} token={token} onClose={() => setCreating(false)} onCreated={(values, response) => { refresh(); const made = createdRef(kind!, { ...values, ...response }); if (made) emit(made); }} />}
    </Stack>
  );
}
