"use client";

import React, { useCallback, useEffect, useState } from "react";
import { DataSource } from "../shared/ui/live-data";
import { StatusItem, StatusTimeline } from "../shared/ui/status-timeline";
import { authHeaders, readUrl, rowsOf } from "../shared/utils.live";

type Check = { label: string; count: number; error?: string };

export function FeatureStatus({ name, planned, sources, token, unset, hasConsole, goTo, onSignIn }: {
  name: string;
  planned: boolean;
  sources: readonly DataSource[];
  token: string;
  unset: number;
  hasConsole: boolean;
  goTo: (tab: string) => void;
  onSignIn: () => void;
}) {
  const [checks, setChecks] = useState<readonly Check[] | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    if (!token || planned || sources.length === 0) {
      setChecks(null);
      setLoading(false);
      return;
    }
    setLoading(true);
    try {
      const results = await Promise.all(sources.map(async (s): Promise<Check> => {
        try {
          const headers = authHeaders(token);
          const res = await fetch(readUrl(s.path, headers), { headers });
          const body = await res.json().catch(() => null) as { data?: unknown; detail?: string } | null;
          return res.ok ? { label: s.label, count: rowsOf(body?.data ?? body).length } : { label: s.label, count: 0, error: `HTTP ${res.status}${body?.detail ? ` ${body.detail}` : ""}` };
        } catch (e) {
          return { label: s.label, count: 0, error: e instanceof Error ? e.message : String(e) };
        }
      }));
      setChecks(results);
    } finally {
      setLoading(false);
    }
  }, [planned, sources, token]);

  useEffect(() => { void load(); }, [load]);

  const failed = checks?.filter((c) => c.error) ?? [];
  const total = checks?.reduce((n, c) => n + c.count, 0) ?? 0;
  const design = { label: "Open Create & Run", onClick: () => goTo("flow"), subtle: true };
  const items: StatusItem[] = [
    planned
      ? { title: "Build the backend", state: "now", detail: "Designed but not implemented yet.", actions: [design] }
      : { title: "Backend built", state: "done", detail: "This feature is implemented in the platform API." }
  ];
  if (!planned) {
    items.push(token ? { title: "Signed in", state: "done", detail: "Reading live data for your tenant." } : { title: "Sign in", state: "now", detail: "Needed to read live data.", actions: [{ label: "Sign in", onClick: onSignIn }] });
    if (sources.length === 0) {
      items.push({ title: "Add a read API", state: "todo", detail: "There is no endpoint yet to report what this feature is doing.", actions: [design] });
    } else {
      items.push({
        title: "API answering",
        state: !checks ? "todo" : failed.length ? "failed" : "done",
        detail: !checks ? "Checked after sign in." : failed.length ? failed.map((c) => `${c.label}: ${c.error}`).join(" · ") : `${checks.length} of ${checks.length} endpoints answered.`,
        actions: checks ? [{ label: "Check again", onClick: () => void load(), subtle: true }] : []
      });
      items.push({
        title: total > 0 ? "Data present" : "Create the first record",
        state: !checks ? "todo" : total > 0 ? "done" : "now",
        detail: !checks ? "Checked after sign in." : checks.map((c) => `${c.label}: ${c.error ? "unavailable" : c.count}`).join(" · "),
        actions: [...(hasConsole ? [{ label: "Open console", onClick: () => goTo("console") }] : []), { label: "Open Create & Run", onClick: () => goTo("flow"), subtle: true }]
      });
    }
  }
  items.push(unset === 0
    ? { title: "Settings decided", state: "done", detail: "Every setting has a value.", actions: [{ label: "Review", onClick: () => goTo("settings"), subtle: true }] }
    : { title: `Decide ${unset} setting${unset === 1 ? "" : "s"}`, state: "todo", detail: "These have no value yet.", actions: [{ label: "Open settings", onClick: () => goTo("settings") }] });

  const headline = planned ? `${name}: not built yet` : failed.length ? `${name} needs attention` : items.every((i) => i.state === "done") ? `${name} is ready` : `${name}: setup in progress`;
  return <StatusTimeline headline={headline} items={items} loading={loading} />;
}
