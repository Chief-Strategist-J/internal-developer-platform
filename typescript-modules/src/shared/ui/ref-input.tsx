"use client";

import React, { createContext, useContext, useEffect, useState } from "react";
import { Autocomplete, type AutocompleteProps, type ComboboxStringData } from "@mantine/core";
import { authHeaders } from "../utils.live";
import { toSnapshot, type InventoryWire } from "../cluster-inventory";
import { kindFor, optionsFor, type RefSources } from "../ref-options";

const EMPTY: RefSources = { tenant: "", snapshot: null, services: [], repositories: [] };
const RefContext = createContext<RefSources>(EMPTY);

async function read<T>(url: string, token: string): Promise<T | null> {
  const res = await fetch(url, { headers: authHeaders(token), cache: "no-store" }).catch(() => null);
  return res?.ok ? ((await res.json().catch(() => null)) as T | null) : null;
}

export function RefDataProvider({ token, baseUrl, children }: { token: string; baseUrl: string; children: React.ReactNode }) {
  const [sources, setSources] = useState<RefSources>(EMPTY);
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
  }, [token, baseUrl]);
  return <RefContext.Provider value={sources}>{children}</RefContext.Provider>;
}

type Change = { currentTarget: { value: string }; target: { value: string } };
export type RefInputProps = Omit<AutocompleteProps, "onChange" | "data"> & { onChange?: (event: Change) => void; data?: ComboboxStringData };

// Same props as TextInput; the label decides which live values are offered. Typing stays possible for new values.
export function RefInput({ label, value, onChange, ...rest }: RefInputProps) {
  const sources = useContext(RefContext);
  const kind = typeof label === "string" ? kindFor(label) : null;
  const options = optionsFor(kind, sources);
  const emit = (next: string) => onChange?.({ currentTarget: { value: next }, target: { value: next } });
  // Only one possible answer: fill it in.
  const only = (kind === "cluster" || kind === "tenant") && options.length === 1 ? options[0]! : "";
  useEffect(() => { if (only && value === "") emit(only); }, [only, value]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <Autocomplete
      size="xs"
      {...rest} label={label} value={value} data={options} onChange={emit} maxDropdownHeight={260}
      filter={({ options: all, search }) => {
        const items = all as { value: string; label: string }[];
        const q = search.trim().toLowerCase();
        return !q || items.some((o) => o.value === search) ? items : items.filter((o) => o.label.toLowerCase().includes(q));
      }}
    />
  );
}
