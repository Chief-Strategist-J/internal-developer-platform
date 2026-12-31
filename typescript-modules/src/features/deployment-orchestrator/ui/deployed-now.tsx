"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { Stack, Table, Text } from "@mantine/core";
import { deleteRunImage, listImages, listWorkloads, teardownWorkload } from "../adapter/deployment-orchestrator.images.adapter";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { show } from "../../../shared/utils.plain";
import { authHeaders } from "../../../shared/utils.live";
import type { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import type { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";
import type { AppDeploymentRow } from "../models/deployment-orchestrator.app-deployment.model";
import { builtImages, deployedNow, liveDeployments, type LiveWorkload, type NodeImage } from "../models/deployment-orchestrator.deployed.model";
import { UI_SPACE } from "../../../shared/theme/theme";
import { COMMIT_SHA_DISPLAY_LENGTH } from "../models/deployment-orchestrator.model";
import { ORCHESTRATOR_TH_STYLE, OrchestratorSectionCard } from "./orchestrator-panel";

const DEPLOYED_COLUMNS = ["Application", "Namespace", "Image", "Version", "Ready", "Deployed", ""];
const BUILT_COLUMNS = ["Application", "Image", "Version", "Built", "Running now", ""];

const version = (digest: string) => digest.replace("sha256:", "").slice(0, COMMIT_SHA_DISPLAY_LENGTH) || "—";

type ImageTableProps = { title: string; columns: readonly string[]; rows: readonly { key: string; cells: readonly ReactNode[] }[]; empty: string; loading: boolean; onRefresh: () => void };

function ImageTable({ title, columns, rows, empty, loading, onRefresh }: Readonly<ImageTableProps>) {
  return (
    <OrchestratorSectionCard title={title} count={rows.length} paddedBody={false}
      actions={<AppButton compact intent="secondary" loading={loading} onClick={onRefresh}>Refresh</AppButton>}>
      {rows.length === 0 ? (
        <Text size="sm" c="dimmed" p="md">{empty}</Text>
      ) : (
        <Table.ScrollContainer minWidth={640}>
          <Table>
            <Table.Thead>
              <Table.Tr>{columns.map((name) => <Table.Th key={name || "action"} style={ORCHESTRATOR_TH_STYLE}>{name}</Table.Th>)}</Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {rows.map((row) => (
                <Table.Tr key={row.key}>{row.cells.map((cell, i) => <Table.Td key={columns[i] || "action"}>{cell}</Table.Td>)}</Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </OrchestratorSectionCard>
  );
}

/** Shown above the ways to deploy, so nobody builds or deploys again without seeing what already exists. */
export function DeployedNow({ state, controller, token, baseUrl }: Readonly<{ state: DeploymentOrchestratorState; controller: DeploymentOrchestratorController; token: string; baseUrl: string }>) {
  const [apps, setApps] = useState<AppDeploymentRow[]>([]);
  const [workloads, setWorkloads] = useState<LiveWorkload[]>([]);
  const [present, setPresent] = useState<NodeImage[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState("");
  const reload = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    const [, listed, live, images] = await Promise.all([
      controller.fetchRuns(authHeaders(token)["X-Tenant-ID"] ?? "", token),
      controller.listAppDeployments(token),
      listWorkloads(baseUrl, token),
      listImages(baseUrl, token)
    ]);
    if (listed.success) setApps(listed.data);
    if (live.success) setWorkloads(live.data.workloads);
    if (images.success) setPresent(images.data.images);
    setError([listed, live, images].flatMap((r) => (r.success ? [] : [r.error.message]))[0] ?? "");
    setLoading(false);
  }, [controller, token, baseUrl]);
  useEffect(() => { void reload(); }, [reload]);

  const remove = async (key: string, call: () => ReturnType<typeof teardownWorkload>) => {
    setBusy(key);
    const done = await call();
    await reload();
    if (!done.success) setError(done.error.message);
    setBusy("");
  };
  const deleteButton = (key: string, label: string, question: string, call: () => ReturnType<typeof teardownWorkload>) => (
    <AppButton compact intent="danger" loading={busy === key} disabled={Boolean(busy)} confirmTitle={`${label}?`} confirmMessage={question} confirmLabel={label}
      onClick={() => void remove(key, call)}>{label}</AppButton>
  );
  const running = liveDeployments(workloads, deployedNow(state.runs, apps));
  const problem = error || (state.hasError ? state.errorMessage ?? "" : "");
  const emptyText = (none: string) => (loading ? "Loading…" : token ? none : "Sign in to see this.");
  const refresh = () => void reload();
  return (
    <Stack gap={UI_SPACE.lg}>
      {problem && <NoticeAlert notice={{ ok: false, text: problem }} onClose={() => setError("")} />}
      <ImageTable title="Built images" columns={BUILT_COLUMNS} empty={emptyText("No image has been built yet.")} loading={loading} onRefresh={refresh}
        rows={builtImages(state.runs, running).map((b) => ({ key: b.digest, cells: [b.name, b.image, version(b.digest), show(b.builtAt, "created_at"), b.deployed ? "Yes" : "No",
          b.deployed ? "Tear down first"
            : present.some((p) => p.repository === b.image && p.digest === b.digest)
              ? deleteButton(b.digest, "Delete image", `Are you sure you want to delete ${b.name} version ${version(b.digest)}? This cannot be undone; you would have to build it again.`, () => deleteRunImage(baseUrl, b.runId, token))
              : "Not on this machine"] }))} />
      <ImageTable title="Deployed images" columns={DEPLOYED_COLUMNS} empty={emptyText("Nothing is deployed yet.")} loading={loading} onRefresh={refresh}
        rows={running.map((d) => ({ key: `${d.namespace}/${d.name}`, cells: [d.name, d.namespace, d.image, version(d.digest), `${d.ready}/${d.desired}`, d.deployedAt ? show(d.deployedAt, "created_at") : "—",
          d.namespace.startsWith("docker/") ? "—"
            : deleteButton(`${d.namespace}/${d.name}`, "Tear down", `Are you sure you want to delete ${d.name} from ${d.namespace}? The app stops answering at once. Its image and history stay.`, () => teardownWorkload(baseUrl, d.namespace, d.name, token))] }))} />
    </Stack>
  );
}
