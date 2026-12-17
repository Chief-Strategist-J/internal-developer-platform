"use client";

import React from "react";
import { Alert, Anchor, Badge, Code, CopyButton, Group, SimpleGrid, Stack, Table, Text, VisuallyHidden } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { InfoHint } from "../../../shared/ui/info-hint";
import { show, tone, word } from "../../../shared/utils.plain";
import { safeHttpUrl } from "../../../shared/utils.url";
import { DEPLOYMENT_HINTS, DEPLOYMENT_KUBERNETES_LINK, DEPLOYMENT_STAGE_NOTES } from "../models/deployment-orchestrator.descriptions";
import { COMMIT_SHA_DISPLAY_LENGTH, buildCommandOrDispatch, buildPipelineStages, buildProviderLabel, canViewInKubernetes, type KubernetesFocusRequest, formatDurationMs, isScanSkipped, isStageRunning, repositoryLinkUrl, runElapsedMs, type DeploymentRunModel } from "../models/deployment-orchestrator.model";

type Row = { label: string; node: React.ReactNode };

/** Only http(s) URLs become links; anything else (for example a javascript: URL from the backend) is plain text. */
function SafeLink({ url, text }: { url: string; text: string }) {
  const href = safeHttpUrl(url);
  if (!href) return <>{text}</>;
  return <Anchor size="sm" href={href} target="_blank" rel="noreferrer">{text}<VisuallyHidden> (opens in a new tab)</VisuallyHidden></Anchor>;
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <Stack gap={0}>
      <Text component="dt" size="xs" c="dimmed">{label}</Text>
      <Text component="dd" m={0} size="sm" style={{ overflowWrap: "anywhere" }}>{children}</Text>
    </Stack>
  );
}

function Copyable({ value, label }: { value: string; label: string }) {
  return (
    <Group gap={8} wrap="nowrap" align="flex-start">
      <Text size="sm" ff="monospace" miw={0} style={{ overflowWrap: "anywhere" }}>{value}</Text>
      <CopyButton value={value}>
        {({ copied, copy }) => <AppButton compact intent="ghost" aria-label={`Copy ${label}`} style={{ flexShrink: 0 }} onClick={copy}>{copied ? "Copied" : "Copy"}</AppButton>}
      </CopyButton>
    </Group>
  );
}

function Section({ title, hint, rows }: { title: string; hint: string; rows: readonly Row[] }) {
  if (!rows.length) return null;
  return (
    <Stack gap={8} component="section" aria-label={title}>
      <Group gap={4} wrap="nowrap"><Text fw={600} size="sm">{title}</Text><InfoHint subject={title} text={hint} /></Group>
      <SimpleGrid component="dl" m={0} cols={{ base: 1, sm: 2, lg: 3 }} spacing={8} verticalSpacing={8}>
        {rows.map((r) => <Field key={r.label} label={r.label}>{r.node}</Field>)}
      </SimpleGrid>
    </Stack>
  );
}

const present = (rows: readonly (Row | false | undefined | "")[]): Row[] => rows.filter((r): r is Row => Boolean(r));

export function RunDetails({ run, onViewInKubernetes }: { run: DeploymentRunModel; onViewInKubernetes?: (focus: KubernetesFocusRequest) => void }) {
  const repository = run.repository_owner && run.repository_name ? `${run.repository_owner}/${run.repository_name}` : run.repository_id;
  const elapsed = runElapsedMs(run);
  const repoLink = repositoryLinkUrl(run);
  const source = present([
    repository && { label: "Repository", node: repoLink ? <Anchor size="sm" href={repoLink} target="_blank" rel="noreferrer">{repository}<VisuallyHidden> (opens in a new tab)</VisuallyHidden></Anchor> : repository },
    run.ref && { label: "Branch", node: run.ref },
    run.commit_sha && { label: "Commit", node: <Stack gap={0}><Text size="sm" ff="monospace">{run.commit_sha.slice(0, COMMIT_SHA_DISPLAY_LENGTH)}</Text><Copyable value={run.commit_sha} label="commit SHA" /></Stack> },
    run.commit_message && { label: "Commit message", node: run.commit_message },
    run.commit_author && { label: "Commit author", node: run.commit_author },
    run.dockerfile_path && { label: "Dockerfile", node: run.dockerfile_path },
    run.context_dir && { label: "Context directory", node: run.context_dir },
    run.compose_file && { label: "Compose file", node: run.compose_file },
    run.compose_service && { label: "Compose service", node: run.compose_service },
    run.build_target && { label: "Build target", node: run.build_target }
  ]);
  const buildStage = buildPipelineStages(run).find((s) => s.id === "build");
  const buildDuration = run.build_duration_ms ?? buildStage?.durationMs;
  const buildStarted = run.build_started_at ?? buildStage?.startedAt;
  const buildFinished = run.build_finished_at ?? buildStage?.finishedAt;
  const buildCommandLabel = run.build_mode === "local" ? "CLI command" : run.build_mode === "ci" ? "CI workflow dispatch" : "Build process";
  const build = present([
    run.build_mode && { label: "Build mode", node: <Badge size="xs" variant="light">{word(run.build_mode)}</Badge> },
    (run.build_provider || run.build_mode) && { label: "Build provider", node: word(buildProviderLabel(run)) },
    run.build_mode && {
      label: buildCommandLabel,
      node: run.ci_run_url
        ? <SafeLink url={run.ci_run_url} text={run.ci_run_id ? `Run ${run.ci_run_id}` : run.ci_run_url} />
        : <Code style={{ overflowWrap: "anywhere", whiteSpace: "pre-wrap" }}>{buildCommandOrDispatch(run)}</Code>
    },
    !run.build_mode && run.ci_run_url && { label: "CI run", node: <SafeLink url={run.ci_run_url} text={run.ci_run_id ? `Run ${run.ci_run_id}` : run.ci_run_url} /> },
    buildDuration !== undefined && { label: "Build duration", node: formatDurationMs(buildDuration) },
    buildStarted && { label: "Build started", node: show(buildStarted, "build_started_at") },
    buildFinished && { label: "Build finished", node: show(buildFinished, "build_finished_at") },
    buildStage?.reason && { label: "Build note", node: buildStage.reason },
    run.image_repository && { label: "Image repository", node: run.image_repository },
    run.image_digest && { label: "Image digest", node: <Copyable value={run.image_digest} label="image digest" /> }
  ]);
  const deployment = present([
    run.environment && { label: "Environment", node: word(run.environment) },
    run.namespace && { label: "Namespace", node: run.namespace },
    run.replicas !== undefined && { label: "Replicas", node: String(run.replicas) },
    run.strategy && { label: "Strategy", node: word(run.strategy) },
    run.strategy_id && { label: "Strategy plan", node: <Text size="sm" ff="monospace" style={{ overflowWrap: "anywhere" }}>{run.strategy_id}</Text> },
    run.rolled_back_from_run_id && { label: "Rolled back from run", node: <Text size="sm" ff="monospace" style={{ overflowWrap: "anywhere" }}>{run.rolled_back_from_run_id}</Text> },
    run.rollback_reason && { label: "Rollback reason", node: run.rollback_reason },
    run.port !== undefined && { label: "Port", node: String(run.port) },
    run.endpoint_url && { label: "Endpoint", node: <SafeLink url={run.endpoint_url} text={run.endpoint_url} /> },
    run.triggered_by && { label: "Triggered by", node: run.triggered_by },
    run.created_at && { label: "Created", node: show(run.created_at, "created_at") },
    run.updated_at && { label: "Updated", node: show(run.updated_at, "updated_at") },
    elapsed !== undefined && { label: "Total elapsed", node: formatDurationMs(elapsed) }
  ]);

  return (
    <Stack gap={16}>
      {onViewInKubernetes && canViewInKubernetes(run) && (
        <Group gap={4} wrap="nowrap">
          <AppButton compact intent="secondary" onClick={() => onViewInKubernetes({ runId: run.id })}>{DEPLOYMENT_KUBERNETES_LINK.label}</AppButton>
          <InfoHint subject={DEPLOYMENT_KUBERNETES_LINK.label} text={DEPLOYMENT_KUBERNETES_LINK.hint} />
        </Group>
      )}
      <Section title="Source" hint={DEPLOYMENT_HINTS.runSource} rows={source} />
      <Section title="Build" hint={DEPLOYMENT_HINTS.runBuild} rows={build} />
      <Section title="Deployment" hint={DEPLOYMENT_HINTS.runDeployment} rows={deployment} />
      <Stack gap={8} component="section" aria-label="Status">
        <Group gap={8}>
          <Text fw={600} size="sm">Status</Text>
          <InfoHint subject="Status" text={DEPLOYMENT_HINTS.runStatus} />
          <Badge size="xs" variant="light" color={tone(run.status)}>{word(run.status)}</Badge>
        </Group>
        {run.failure_reason && <Alert p={8} color="red">{run.failure_reason}</Alert>}
        {run.stages.length > 0 && (
          <Table.ScrollContainer minWidth={600}>
            <Table striped highlightOnHover fz="sm" verticalSpacing={8}>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Stage</Table.Th>
                  <Table.Th>Status</Table.Th>
                  <Table.Th>Started</Table.Th>
                  <Table.Th>Finished</Table.Th>
                  <Table.Th ta="right">Duration</Table.Th>
                  <Table.Th>Message</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {run.stages.map((s, idx) => (
                  <Table.Tr key={idx}>
                    <Table.Td>{word(s.stage)}</Table.Td>
                    <Table.Td>
                      <Badge size="xs" variant="light" color={tone(s.status)}>{word(s.status)}</Badge>
                      {isStageRunning(s) && <Text span size="xs"> {DEPLOYMENT_STAGE_NOTES.running}</Text>}
                    </Table.Td>
                    <Table.Td className="tabular-nums">{s.started_at ? show(s.started_at, "started_at") : ""}</Table.Td>
                    <Table.Td className="tabular-nums">{s.finished_at ? show(s.finished_at, "finished_at") : ""}</Table.Td>
                    <Table.Td ta="right" className="tabular-nums">{s.duration_ms > 0 || s.finished_at ? formatDurationMs(s.duration_ms) : ""}</Table.Td>
                    <Table.Td>{s.message}{isScanSkipped(s) && <Text size="xs" role="note">{DEPLOYMENT_STAGE_NOTES.scanSkipped}</Text>}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </Stack>
    </Stack>
  );
}
