"use client";

import { useCallback, useEffect, useState } from "react";
import { listRows, listUrl, parseListOptions, type BackendListKind, type BackendListOption, type ListRows } from "./backend-lists";
import { authHeaders } from "./utils.live";

async function fetchRows(kind: BackendListKind, token: string, baseUrl: string): Promise<{ rows: ListRows; error: string }> {
  try {
    const headers = authHeaders(token);
    const res = await fetch(listUrl(kind, baseUrl, headers["X-Tenant-ID"] ?? ""), { headers, cache: "no-store" });
    if (!res.ok) return { rows: [], error: `Could not load ${kind} (HTTP ${res.status}).` };
    return { rows: listRows(await res.json().catch(() => null)), error: "" };
  } catch {
    return { rows: [], error: `Could not load ${kind}.` };
  }
}

/** Loads a reference list from its owning backend endpoint. `reload` re-reads it, for example after a create dialog. */
export function useBackendList(kind: BackendListKind, token: string, baseUrl = "") {
  const [options, setOptions] = useState<readonly BackendListOption[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");

  const reload = useCallback(async () => {
    if (!token) {
      setOptions([]);
      setLoaded(false);
      return;
    }
    const res = await fetchRows(kind, token, baseUrl);
    setError(res.error);
    setOptions(parseListOptions(kind, res.rows));
    setLoaded(true);
  }, [kind, token, baseUrl]);

  useEffect(() => {
    void reload();
  }, [reload]);

  return { options, loaded, error, reload };
}

/** Loads several lists at once for the generic create form, keyed by list kind. */
export function useListRows(kinds: readonly BackendListKind[], token: string, active: boolean, baseUrl = "") {
  const [rows, setRows] = useState<Partial<Record<BackendListKind, ListRows>>>({});
  const [errors, setErrors] = useState<Partial<Record<BackendListKind, string>>>({});
  const [loaded, setLoaded] = useState(false);
  const key = kinds.join(",");

  const reload = useCallback(async () => {
    if (!token || !active || kinds.length === 0) return;
    const results = await Promise.all(kinds.map(async (k) => [k, await fetchRows(k, token, baseUrl)] as const));
    setRows(Object.fromEntries(results.map(([k, r]) => [k, r.rows])));
    setErrors(Object.fromEntries(results.filter(([, r]) => r.error).map(([k, r]) => [k, r.error])));
    setLoaded(true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, token, active, baseUrl]);

  useEffect(() => {
    void reload();
  }, [reload]);

  return { rows, errors, loaded, reload };
}
