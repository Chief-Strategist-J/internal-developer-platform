/**
 * Feature readiness probe and live header status badge computation.
 * Probes the feature's configured read endpoints and derives both the
 * StatusTimeline steps and the live FeatureStatusBadge.
 */
"use client";

import { useCallback, useEffect, useState } from "react";
import { Badge } from "@mantine/core";
import { DataSource } from "../shared/ui/live-data";
import { StatusItem, StatusTimeline } from "../shared/ui/status-timeline";
import { authHeaders, readUrl, rowsOf } from "../shared/utils.live";
import { fetchAllPages, fetchFirstPage } from "../shared/utils.pages";

export type FeatureCheck = { label: string; count: number; error?: string };

export interface FeatureBadgeInfo {
  readonly label: string;
  readonly color: string;
}

export function computeFeatureBadge(input: {
  planned: boolean;
  token: string;
  loading: boolean;
  checks: readonly FeatureCheck[] | null;
  sourcesCount: number;
  unset: number;
}): FeatureBadgeInfo {
  if (input.planned) return { label: "Coming soon", color: "gray" };
  if (!input.token) return { label: "Sign in required", color: "yellow" };
  if (input.sourcesCount === 0) return { label: "Needs setup", color: "orange" };
  if (input.loading && !input.checks) return { label: "Checking…", color: "gray" };
  if (!input.checks) return { label: "Checking…", color: "gray" };
  if (input.checks.some((c) => Boolean(c.error))) return { label: "Unavailable", color: "red" };
  const total = input.checks.reduce((n, c) => n + c.count, 0);
  if (total === 0 || input.unset > 0) return { label: "Needs setup", color: "orange" };
  return { label: "Ready", color: "green" };
}

export function FeatureStatusBadge(props: {
  planned: boolean;
  token: string;
  loading: boolean;
  checks: readonly FeatureCheck[] | null;
  sourcesCount: number;
  unset: number;
}) {
  const { label, color } = computeFeatureBadge(props);
  return <Badge variant="dot" color={color}>{label}</Badge>;
}

export function useFeatureChecks(
  planned: boolean,
  sources: readonly DataSource[],
  token: string,
  enabled = true
): { checks: readonly FeatureCheck[] | null; loading: boolean; reload: () => Promise<void> } {
  const [checks, setChecks] = useState<readonly FeatureCheck[] | null>(null);
  const [loading, setLoading] = useState(false);

  const reload = useCallback(async () => {
    if (!enabled || !token || planned || sources.length === 0) {
      setChecks(null);
      setLoading(false);
      return;
    }
    setLoading(true);
    try {
      const results = await Promise.all(
        sources.map(async (s): Promise<FeatureCheck> => {
          try {
            const headers = authHeaders(token);
            const { response: res, body } = await (s.firstPageOnly ? fetchFirstPage : fetchAllPages)(readUrl(s.path, headers), { headers });
            return res.ok
              ? { label: s.label, count: rowsOf(body?.data ?? body).length }
              : { label: s.label, count: 0, error: `HTTP ${res.status}${body?.detail ? ` ${body.detail}` : ""}` };
          } catch (e) {
            return { label: s.label, count: 0, error: e instanceof Error ? e.message : String(e) };
          }
        })
      );
      setChecks(results);
    } finally {
      setLoading(false);
    }
  }, [enabled, planned, sources, token]);

  useEffect(() => {
    void reload();
  }, [reload]);

  return { checks, loading, reload };
}

export function FeatureStatus({
  name,
  planned,
  sources,
  token,
  unset,
  hasConsole,
  hasFlow = true,
  goTo,
  onSignIn,
  checks: checksProp,
  loading: loadingProp,
  onReload
}: {
  name: string;
  planned: boolean;
  sources: readonly DataSource[];
  token: string;
  unset: number;
  hasConsole: boolean;
  hasFlow?: boolean;
  goTo: (tab: string) => void;
  onSignIn: () => void;
  checks?: readonly FeatureCheck[] | null;
  loading?: boolean;
  onReload?: () => Promise<void> | void;
}) {
  const internal = useFeatureChecks(planned, sources, token, checksProp === undefined);
  const checks = checksProp !== undefined ? checksProp : internal.checks;
  const loading = loadingProp !== undefined ? loadingProp : internal.loading;
  const reload = onReload ?? internal.reload;

  const failed = checks?.filter((c) => c.error) ?? [];
  const total = checks?.reduce((n, c) => n + c.count, 0) ?? 0;
  const design = { label: "Open Create & Run", onClick: () => goTo("flow"), subtle: true };
  const items: StatusItem[] = [
    planned
      ? { title: "Build the backend", state: "now", detail: "Designed but not implemented yet.", actions: [design] }
      : { title: "Backend built", state: "done", detail: "This feature is implemented in the platform API." }
  ];
  if (!planned) {
    items.push(
      token
        ? { title: "Signed in", state: "done", detail: "Reading live data for your tenant." }
        : { title: "Sign in", state: "now", detail: "Needed to read live data.", actions: [{ label: "Sign in", onClick: onSignIn }] }
    );
    if (sources.length === 0) {
      items.push({ title: "Add a read API", state: "todo", detail: "There is no endpoint yet to report what this feature is doing.", actions: [design] });
    } else {
      items.push({
        title: "API answering",
        state: !checks ? "todo" : failed.length ? "failed" : "done",
        detail: !checks ? "Checked after sign in." : failed.length ? failed.map((c) => `${c.label}: ${c.error}`).join(" · ") : `${checks.length} of ${checks.length} endpoints answered.`,
        actions: checks ? [{ label: "Check again", onClick: () => void reload(), subtle: true }] : []
      });
      items.push({
        title: total > 0 ? "Data present" : "Create the first record",
        state: !checks ? "todo" : total > 0 ? "done" : "now",
        detail: !checks ? "Checked after sign in." : checks.map((c) => `${c.label}: ${c.error ? "unavailable" : c.count}`).join(" · "),
        actions: [...(hasConsole ? [{ label: "Open console", onClick: () => goTo("console") }] : []), { label: "Open Create & Run", onClick: () => goTo("flow"), subtle: true }]
      });
    }
  }
  items.push(
    unset === 0
      ? { title: "Settings decided", state: "done", detail: "Every setting has a value.", actions: [{ label: "Review", onClick: () => goTo("settings"), subtle: true }] }
      : { title: `Decide ${unset} setting${unset === 1 ? "" : "s"}`, state: "todo", detail: "These have no value yet.", actions: [{ label: "Open settings", onClick: () => goTo("settings") }] }
  );

  const headline = planned ? `${name}: not built yet` : failed.length ? `${name} needs attention` : items.every((i) => i.state === "done") ? `${name} is ready` : `${name}: setup in progress`;
  // Without a "Create & Run" tab, the links that open it go nowhere.
  const shown = hasFlow ? items : items.map((item) => ({ ...item, actions: item.actions?.filter((a) => !a.label.endsWith("Create & Run")) }));
  return <StatusTimeline headline={headline} items={shown} loading={loading} />;
}
