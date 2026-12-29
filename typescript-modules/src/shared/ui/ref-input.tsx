"use client";

import React, { createContext, useContext, useEffect, useRef, useState } from "react";
import { type ComboboxStringData } from "@mantine/core";
import { toSnapshot, type InventoryWire } from "../cluster-inventory";
import { CREATE_PATHS, kindFor, listPathFor, optionsFor, rowsToRefs, type RefRow, type RefSources } from "../ref-options";
import { AppButton } from "./action-button";
import { createFields } from "./add-record";
import { CreateRecordDialog } from "./create-dialog";
import { authHeaders } from "../utils.live";
import { AppAutocomplete, type AppAutocompleteProps } from "./inputs";
import { fetchAllPages } from "../utils.pages";

const EMPTY: RefSources = { tenant: "", snapshot: null, services: [], repositories: [] };
const RefContext = createContext<RefSources & { token: string; baseUrl: string; version: number; refresh: () => void }>({ ...EMPTY, token: "", baseUrl: "", version: 0, refresh: () => {} });

async function read<T>(url: string, token: string): Promise<T | null> {
  const res = await fetchAllPages(url, { headers: authHeaders(token), cache: "no-store" }).catch(() => null);
  return res?.response.ok ? (res.body as T | null) : null;
}

export function RefDataProvider({ token, baseUrl, children }: { token: string; baseUrl: string; children: React.ReactNode }) {
  const [sources, setSources] = useState<RefSources>(EMPTY);
  const [version, setVersion] = useState(0);
  useEffect(() => {
    if (!token) { setSources(EMPTY); return; }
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
  const refresh = () => setVersion((v) => v + 1);
  return <RefContext.Provider value={{ ...sources, token, baseUrl, version, refresh }}>{children}</RefContext.Provider>;
}

type Change = { currentTarget: { value: string }; target: { value: string } };
export type RefInputProps = Omit<AppAutocompleteProps, "onChange" | "data"> & { onChange?: (event: Change) => void; data?: ComboboxStringData };

export function RefInput({ label, value, onChange, monospace, ...rest }: RefInputProps) {
  const sources = useContext(RefContext);
  const kind = typeof label === "string" ? kindFor(label) : null;
  const [rows, setRows] = useState<RefRow[]>([]);
  const [creating, setCreating] = useState(false);
  const { token, baseUrl, version, refresh } = sources;
  const listPath = kind && token ? listPathFor(kind, sources) : null;
  useEffect(() => {
    if (!listPath || !kind) { setRows([]); return; }
    let live = true;
    void read<unknown>(`${baseUrl}${listPath}`, token).then((body) => { if (live) setRows(rowsToRefs(kind, body)); });
    return () => { live = false; };
  }, [listPath, kind, token, baseUrl, version]);
  const names = new Map(rows.map((r) => [r.value, r.label]));
  const options = [...new Set([...optionsFor(kind, sources), ...names.keys()])];
  const createPath = kind ? CREATE_PATHS[kind] : undefined;
  const canCreate = Boolean(token && createPath && createFields(createPath));
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;
  const emit = (next: string) => onChangeRef.current?.({ currentTarget: { value: next }, target: { value: next } });
  const only = (kind === "cluster" || kind === "tenant") && options.length === 1 ? options[0]! : "";
  useEffect(() => {
    if (only && value === "") onChangeRef.current?.({ currentTarget: { value: only }, target: { value: only } });
  }, [only, value]);
  return (
    <>
    <AppAutocomplete
      clearable
      {...rest}
      label={label}
      value={value}
      data={options}
      renderOption={({ option }) => { const name = names.get(option.value); return name && name !== option.value ? `${name} (${option.value})` : option.value; }}
      monospace={monospace ?? (kind === "serviceId" || kind === "imageDigest")}
      onChange={emit}
      dropdownMaxHeight={260}
      filter={({ options: all, search }) => {
        const items = all as { value: string; label: string }[];
        const q = search.trim().toLowerCase();
        return !q || items.some((o) => o.value === search) ? items : items.filter((o) => `${names.get(o.value) ?? ""} ${o.value}`.toLowerCase().includes(q));
      }}
    />
    {canCreate && <AppButton intent="subtle" compact onClick={() => setCreating(true)}>Create new</AppButton>}
    {canCreate && creating && <CreateRecordDialog opened title={`Create new ${String(label).replace(/ (ID|name)$/i, "").toLowerCase()}`} path={createPath!} token={token} onClose={() => setCreating(false)} onCreated={() => refresh()} />}
    </>
  );
}
