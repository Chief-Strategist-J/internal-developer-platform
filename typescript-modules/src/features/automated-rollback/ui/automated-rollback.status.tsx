"use client";

import { word } from "../../../shared/utils.plain";
import React, { useEffect, useState } from "react";
import { Button, Group, Modal, Select, Stack, Switch, Text, TextInput, Textarea } from "@mantine/core";
import { StatusAction, StatusItem, StatusTimeline } from "../../../shared/ui/status-timeline";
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
      { title: "Roll back a bad release", state: "todo", detail: "Only needed when a release is misbehaving.", actions: [{ label: "Start a rollback", onClick: () => goTo("trigger"), color: "red" }] }
    ]} />;
  }

  const open = (next: Dialog) => { setText(""); setHealthy(false); setDialog(next); };
  const submit = async () => {
    const res = dialog === "reconcile" ? await api.reconcileGit(token, r, text.trim(), healthy)
      : dialog === "reset" ? await api.resetBreaker(token, r.serviceName, subjectOf(token), text.trim())
        : await api.markFalsePositive(token, r.publicId, text.trim());
    notify(res.success, res.success ? "Done." : res.error.message);
    setDialog(null);
    await reload();
  };

  const state = rollbackProgress(r);
  const item = (step: ProgressStep, title: string, detail: string, actions: StatusAction[] = []): StatusItem =>
    ({ title, detail, state: state[step], actions: state[step] === "now" || state[step] === "failed" ? actions : [] });
  const refresh: StatusAction = { label: "Refresh status", onClick: () => void reload(), subtle: true };
  const retry: StatusAction = { label: "Start a new rollback", onClick: () => goTo("trigger"), color: "red" };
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
          <Group justify="space-between" align="flex-end" wrap="wrap" gap="sm">
            <Select size="xs" w={{ base: "100%", sm: 360 }} label="Showing rollback" allowDeselect={false} value={r.publicId} onChange={setPicked} data={newest.map((e) => ({ value: e.publicId, label: `${e.serviceName} · ${word(e.status)} · ${new Date(e.createdAt).toLocaleString()}` }))} />
            <Button size="xs" color="red" variant="light" onClick={() => goTo("trigger")}>New rollback</Button>
          </Group>
        }
      />
      <Modal opened={dialog !== null} onClose={() => setDialog(null)} title={dialog === "reconcile" ? "Confirm the revert is live" : dialog === "reset" ? `Reset breaker for ${r.serviceName}` : "Mark as not needed"}>
        <Stack>
          {dialog === "reconcile" ? (
            <>
              <TextInput label="Merged commit" description="The commit Argo CD has synced" ff="monospace" value={text} onChange={(e) => setText(e.currentTarget.value)} />
              <Switch label="The rollout is healthy" checked={healthy} onChange={(e) => setHealthy(e.currentTarget.checked)} />
            </>
          ) : (
            <Textarea label={dialog === "reset" ? "Root cause" : "Why was it not needed?"} autosize minRows={3} value={text} onChange={(e) => setText(e.currentTarget.value)} />
          )}
          {dialog === "reset" && <Text size="xs" c="dimmed">Recorded as approved by {subjectOf(token)}. New deploys will be allowed again.</Text>}
          <Group justify="flex-end" wrap="wrap" gap="xs">
            <Button size="xs" variant="default" onClick={() => setDialog(null)}>Cancel</Button>
            <Button size="xs" disabled={!text.trim() || (dialog === "reconcile" && !healthy)} onClick={() => void submit()}>Confirm</Button>
          </Group>
        </Stack>
      </Modal>
    </>
  );
}
