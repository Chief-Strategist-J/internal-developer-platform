"use client";

import React, { useEffect, useState } from "react";
import { Group, Modal, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { ActionLifecycle, AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppSwitch, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { StatusAction, StatusItem, StatusTimeline } from "../../../shared/ui/status-timeline";
import { word } from "../../../shared/utils.plain";
import { AutomatedRollbackHttpAdapter } from "../adapter/automated-rollback.adapter";
import { RollbackEventModel } from "../models/automated-rollback.model";
import { ProgressStep, rollbackProgress } from "../models/automated-rollback.progress";

type Dialog = "reconcile" | "reset" | "falsePositive" | null;

function subjectOf(token: string): string {
  try {
    return String(JSON.parse(atob((token.split(".")[1] ?? "").replaceAll("-", "+").replaceAll("_", "/"))).sub ?? "");
  } catch {
    return "";
  }
}

export function RollbackStatus({ api, token, events, reload, notify, goTo, onSignIn }: {
  api: AutomatedRollbackHttpAdapter;
  token: string;
  events: readonly RollbackEventModel[];
  reload: () => Promise<void>;
  notify: (ok: boolean, text: string) => void;
  goTo: (tab: string) => void;
  onSignIn: () => void;
}) {
  const newest = [...events].sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  const [picked, setPicked] = useState<string | null>(null);
  const [dialog, setDialog] = useState<Dialog>(null);
  const [text, setText] = useState("");
  const [healthy, setHealthy] = useState(false);
  const [submitLifecycle, setSubmitLifecycle] = useState<ActionLifecycle>("idle");
  const r = newest.find((e) => e.publicId === picked) ?? newest[0];
  const running = r?.status === "ABORTING" || r?.status === "ABORTED";

  useEffect(() => {
    if (!running) return;
    const timer = setInterval(() => void reload(), 5000);
    return () => clearInterval(timer);
  }, [running, reload]);

  if (!token) {
    return <StatusTimeline headline="Sign in to see where things stand" items={[
      { title: "Sign in", state: "now", detail: "Rollback status is only shown to a signed-in user.", actions: [{ label: "Sign in", onClick: onSignIn }] },
      { title: "Review your rollback rules", state: "todo", detail: "Check the limits that decide when a release is rolled back.", actions: [{ label: "Open settings", onClick: () => goTo("settings"), subtle: true }] }
    ]} />;
  }
  if (!r) {
    return <StatusTimeline headline="All quiet: no rollbacks yet" items={[
      { title: "Signed in", state: "done", detail: "Live data is loading for your tenant." },
      { title: "Review your rollback rules", state: "now", detail: "Check the limits that decide when a release is rolled back.", actions: [{ label: "Open settings", onClick: () => goTo("settings") }] },
      { title: "Roll back a bad release", state: "todo", detail: "Only needed when a release is misbehaving.", actions: [{ label: "Start a rollback", onClick: () => goTo("console"), color: "red" }] }
    ]} />;
  }

  const open = (next: Dialog) => { setText(""); setHealthy(false); setSubmitLifecycle("idle"); setDialog(next); };
  const submit = async () => {
    setSubmitLifecycle("loading");
    const res = dialog === "reconcile" ? await api.reconcileGit(token, r, text.trim(), healthy)
      : dialog === "reset" ? await api.resetBreaker(token, r.serviceName, subjectOf(token), text.trim())
        : await api.markFalsePositive(token, r.publicId, text.trim());
    setSubmitLifecycle(res.success ? "success" : "error");
    notify(res.success, res.success ? "Done." : res.error.message);
    setDialog(null);
    await reload();
  };

  const state = rollbackProgress(r);
  const item = (step: ProgressStep, title: string, detail: string, actions: StatusAction[] = []): StatusItem =>
    ({ title, detail, state: state[step], actions: state[step] === "now" || state[step] === "failed" ? actions : [] });
  const refresh: StatusAction = { label: "Refresh status", onClick: () => void reload(), subtle: true };
  const retry: StatusAction = { label: "Start a new rollback", onClick: () => goTo("console"), color: "red" };
  const failedActions = r.status === "FAILED" ? [retry, refresh] : [refresh];

  const items: StatusItem[] = [
    item("requested", "Rollback requested", `${r.reason} · ${new Date(r.createdAt).toLocaleString()}`),
    item("traffic", "Move all traffic to the good version", r.status === "FAILED" ? "The platform could not finish this safely. Check the cluster, then retry." : `Target: ${r.targetSha}. Runs automatically.`, failedActions),
    item("scaled", "Drain and scale down the bad version", `Removing ${r.abortedSha}. Runs automatically.`),
    item("revert", "Open the revert pull request", r.revertPrUrl ? `Opened: ${r.revertPrUrl}` : "Runs automatically.", [refresh]),
    item("synced", "Merge the revert and confirm Git matches production", "Merge the pull request, wait for Argo CD to sync, then confirm here.", [
      { label: "Confirm revert is live", onClick: () => open("reconcile") },
      ...(r.revertPrUrl?.startsWith("https://") ? [{ label: "Open pull request", onClick: () => window.open(r.revertPrUrl, "_blank", "noreferrer"), subtle: true }] : []),
      refresh
    ]),
    item("unfreeze", "Record the root cause", "Service is recovered. If deploys are blocked by the breaker, reset it with the root cause.", [
      { label: "Reset breaker", onClick: () => open("reset") },
      { label: "This rollback was not needed", onClick: () => open("falsePositive"), subtle: true }
    ])
  ];
  const headline = r.status === "ROLLED_BACK" ? `${r.serviceName} is recovered` : r.status === "FAILED" ? `${r.serviceName}: rollback failed` : `${r.serviceName} is rolling back`;

  return (
    <>
      <StatusTimeline
        headline={headline}
        items={items}
        header={
          <Group justify="space-between" align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
            <AppSelect
              searchable
              w={{ base: "100%", sm: 320 }}
              label="Showing rollback"
              allowDeselect={false}
              value={r.publicId}
              onChange={setPicked}
              data={newest.map((e) => ({ value: e.publicId, label: `${e.serviceName} · ${word(e.status)} · ${new Date(e.createdAt).toLocaleString()}` }))}
            />
            <AppButton compact intent="danger" onClick={() => goTo("console")}>New rollback</AppButton>
          </Group>
        }
      />
      <Modal
        opened={dialog !== null}
        onClose={() => setDialog(null)}
        title={dialog === "reconcile" ? "Confirm the revert is live" : dialog === "reset" ? `Reset breaker for ${r.serviceName}` : "Mark as not needed"}
        centered
        trapFocus
        closeOnEscape
      >
        <Stack gap={UI_SPACE.lg}>
          {dialog === "reconcile" ? (
            <>
              <AppTextInput clearable monospace label="Merged commit" description="The commit Argo CD has synced" value={text} onChange={(e) => setText(e.currentTarget.value)} />
              <AppSwitch label="The rollout is healthy" checked={healthy} onChange={(e) => setHealthy(e.currentTarget.checked)} />
            </>
          ) : (
            <AppTextarea clearable showCount label={dialog === "reset" ? "Root cause" : "Why was it not needed?"} autosize minRows={3} value={text} onChange={(e) => setText(e.currentTarget.value)} />
          )}
          {dialog === "reset" && <Text size="sm" c="dimmed">Recorded as approved by {subjectOf(token)}. New deploys will be allowed again.</Text>}
          <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <AppButton intent="secondary" onClick={() => setDialog(null)}>Cancel</AppButton>
            <AppButton intent="primary" lifecycle={submitLifecycle} disabled={!text.trim() || (dialog === "reconcile" && !healthy)} onClick={() => void submit()}>Confirm</AppButton>
          </Group>
        </Stack>
      </Modal>
    </>
  );
}
