"use client";

import { useCallback, useEffect, useState } from "react";
import { listRows, listUrl, parseListOptions, type BackendListKind, type BackendListOption, type ListRows } from "./backend-lists";
import { authHeaders } from "./utils.live";
import { fetchAllPages } from "./utils.pages";

/** `rows` is null when the fetch failed, so callers keep what they had instead of treating a failure as an empty list. */
async function fetchRows(kind: BackendListKind, token: string, baseUrl: string): Promise<{ rows: ListRows | null; error: string }> {
  try {
    const headers = authHeaders(token);
    const { response: res, body } = await fetchAllPages(listUrl(kind, baseUrl, headers["X-Tenant-ID"] ?? ""), { headers, cache: "no-store" });
    if (!res.ok) return { rows: null, error: `Could not load ${kind} (HTTP ${res.status}).` };
    return { rows: listRows(body), error: "" };
  } catch {
    return { rows: null, error: `Could not load ${kind}.` };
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
    if (res.rows) setOptions(parseListOptions(kind, res.rows));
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
    setRows((prev) => ({ ...prev, ...Object.fromEntries(results.filter(([, r]) => r.rows).map(([k, r]) => [k, r.rows])) as Partial<Record<BackendListKind, ListRows>> }));
    setErrors(Object.fromEntries(results.filter(([, r]) => r.error).map(([k, r]) => [k, r.error])));
    setLoaded(true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, token, active, baseUrl]);

  useEffect(() => {
    void reload();
  }, [reload]);

  return { rows, errors, error: Object.values(errors)[0] ?? "", loaded, reload };
}
