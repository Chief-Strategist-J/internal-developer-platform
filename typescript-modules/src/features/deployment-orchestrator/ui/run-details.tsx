"use client";

import React, { useState } from "react";
import { Alert, Anchor, Badge, Box, Code, CopyButton, Group, ScrollArea, SimpleGrid, Stack, Table, Tabs, Text, Tooltip, VisuallyHidden } from "@mantine/core";
import { IconAlertTriangle, IconCheck, IconChevronDown, IconChevronRight, IconCopy, IconExternalLink, IconListDetails, IconPackage } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppActionIcon, AppButton } from "../../../shared/ui/action-button";
import { InfoHint } from "../../../shared/ui/info-hint";
import { show, tone, word } from "../../../shared/utils.plain";
import { safeHttpUrl } from "../../../shared/utils.url";
import { DEPLOYMENT_HINTS, DEPLOYMENT_STAGE_NOTES } from "../models/deployment-orchestrator.descriptions";
import { COMMIT_SHA_DISPLAY_LENGTH, REASON_SEVERITY_COLOR, guideForFailure, reasonCounts, runFailureReasons, type FailureGuideWire, buildCommandOrDispatch, buildPipelineStages, buildProviderLabel, formatDurationMs, isScanSkipped, isStageRunning, repositoryLinkUrl, runElapsedMs, type DeploymentRunModel } from "../models/deployment-orchestrator.model";
import { OrchestratorSectionCard } from "./orchestrator-panel";

type Row = { label: string; node: React.ReactNode };

const LOG_STYLE: React.CSSProperties = {
  whiteSpace: "pre-wrap",
  overflowWrap: "anywhere",
  fontSize: 12,
  lineHeight: 1.6,
  background: "transparent",
  color: "var(--fg-terminal)",
  padding: UI_SPACE.lg
};
const LOG_HEADER_STYLE: React.CSSProperties = {
  borderBottom: "1px solid rgba(255, 255, 255, 0.08)",
  background: "rgba(255, 255, 255, 0.03)"
};
const LOG_MAX_HEIGHT = 260;
const STAGES_TITLE = "Stages and build logs";
const SUMMARY_TITLE = "Source, build and deployment";
const SUMMARY_COLUMNS = { base: 1, sm: 2, lg: 4 };

function SafeLink({ url, text }: { url: string; text: string }) {
  const href = safeHttpUrl(url);
  if (!href) return <>{text}</>;
  return (
    <Anchor size="sm" href={href} target="_blank" rel="noreferrer" style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
      {text}
      <IconExternalLink size={12} aria-hidden="true" />
      <VisuallyHidden> (opens in a new tab)</VisuallyHidden>
    </Anchor>
  );
}

function Copyable({ value, label }: { value: string; label: string }) {
  return (
    <Group gap={6} wrap="nowrap" align="center">
      <Text size="sm" ff="monospace" miw={0} style={{ overflowWrap: "anywhere" }}>{value}</Text>
      <CopyButton value={value}>
        {({ copied, copy }) => (
          <Tooltip label={copied ? "Copied" : `Copy ${label}`} withArrow>
            <AppActionIcon
              compact
              size="xs"
              variant="subtle"
              color={copied ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.neutral}
              aria-label={`Copy ${label}`}
              style={{ flexShrink: 0 }}
              onClick={copy}
            >
              {copied ? <IconCheck size={12} aria-hidden="true" /> : <IconCopy size={12} aria-hidden="true" />}
            </AppActionIcon>
          </Tooltip>
        )}
      </CopyButton>
    </Group>
  );
}

type Stage = DeploymentRunModel["stages"][number];

function StageLog({ stage }: { stage: Stage }) {
  return (
    <Box
      style={{
        background: "var(--bg-terminal)",
        color: "var(--fg-terminal)",
        borderRadius: "var(--mantine-radius-md)",
        border: "1px solid var(--border-subtle)",
        overflow: "hidden"
      }}
    >
      <Group justify="flex-end" px={UI_SPACE.lg} py={UI_SPACE.sm} wrap="nowrap" style={LOG_HEADER_STYLE}>
        <CopyButton value={stage.message ?? ""}>
          {({ copied, copy }) => (
            <AppButton
              compact
              intent="ghost"
              c="var(--fg-terminal-muted)"
              leftSection={copied ? <IconCheck size={12} aria-hidden="true" /> : <IconCopy size={12} aria-hidden="true" />}
              aria-label={`Copy ${word(stage.stage)} log`}
              onClick={copy}
            >
              {copied ? "Copied" : "Copy"}
            </AppButton>
          )}
        </CopyButton>
      </Group>
      <ScrollArea.Autosize mah={LOG_MAX_HEIGHT} type="auto">
        <Code block style={LOG_STYLE}>{stage.message}</Code>
      </ScrollArea.Autosize>
    </Box>
  );
}

function StageRow({ stage: s }: { stage: Stage }) {
  const logged = Boolean(s.message) && !isScanSkipped(s);
  const [chosen, setChosen] = useState<boolean | null>(null);
  // A failed stage starts open, also when it fails while the page is being watched.
  const open = chosen ?? FAILED_STAGE_STATUSES.includes(s.status);
  const Chevron = open ? IconChevronDown : IconChevronRight;
  return (
    <>
      <Table.Tr>
        <Table.Td fw={500}>
          {logged
            ? <AppButton compact intent="subtle" aria-expanded={open} leftSection={<Chevron size={14} aria-hidden="true" />} onClick={() => setChosen(!open)}>{word(s.stage)}</AppButton>
            : word(s.stage)}
        </Table.Td>
        <Table.Td>
          <Stack gap={2}>
            <Group gap={6} wrap="nowrap">
              <Badge size="xs" variant="light" color={tone(s.status)}>{word(s.status)}</Badge>
              {isStageRunning(s) && <Text span size="xs" c="dimmed">{DEPLOYMENT_STAGE_NOTES.running}</Text>}
            </Group>
            {isScanSkipped(s) && <Text size="xs" c="dimmed" role="note">{s.message} {DEPLOYMENT_STAGE_NOTES.scanSkipped}</Text>}
          </Stack>
        </Table.Td>
        <Table.Td className="tabular-nums">{s.started_at ? show(s.started_at, "started_at") : <Text span size="xs" c="dimmed">—</Text>}</Table.Td>
        <Table.Td className="tabular-nums">{s.finished_at ? show(s.finished_at, "finished_at") : <Text span size="xs" c="dimmed">—</Text>}</Table.Td>
        <Table.Td ta="right" className="tabular-nums">
          {s.duration_ms > 0 || s.finished_at ? formatDurationMs(s.duration_ms) : <Text span size="xs" c="dimmed">—</Text>}
        </Table.Td>
      </Table.Tr>
      {logged && open && (
        <Table.Tr>
          <Table.Td colSpan={5}><StageLog stage={s} /></Table.Td>
        </Table.Tr>
      )}
    </>
  );
}

type Section = { title: string; hint: string; rows: readonly Row[] };

function SummaryTabs({ sections }: { sections: readonly Section[] }) {
  const filled = sections.filter((s) => s.rows.length);
  if (!filled.length) return null;
  return (
    <Tabs defaultValue={filled[0]!.title}>
      <Tabs.List className="portal-tabs-list">
        {filled.map((s) => <Tabs.Tab key={s.title} value={s.title}>{s.title}</Tabs.Tab>)}
      </Tabs.List>
      {filled.map((s) => (
        <Tabs.Panel key={s.title} value={s.title} pt={UI_SPACE.sm}>
          <InfoHint subject={s.title} text={s.hint} />
          <SimpleGrid cols={SUMMARY_COLUMNS} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg} mt={UI_SPACE.sm}>
            {s.rows.map((r) => (
              <Box key={r.label} miw={0} className="tabular-nums" style={{ overflowWrap: "anywhere" }}>
                <Text size="xs" c="dimmed" fw={500}>{r.label}</Text>
                <Box fz="sm" fw={500}>{r.node}</Box>
              </Box>
            ))}
          </SimpleGrid>
        </Tabs.Panel>
      ))}
    </Tabs>
  );
}

const present = (rows: readonly (Row | false | undefined | "")[]): Row[] => rows.filter((r): r is Row => Boolean(r));

const FAILED_STAGE_STATUSES: readonly string[] = ["FAILED", "BLOCKED"];
const REASONS_TITLE = "Everything to fix";

function FailureReasons({ run }: { run: DeploymentRunModel }) {
  const reasons = runFailureReasons(run);
  if (reasons.length === 0) return null;
  const counts = reasonCounts(reasons);
  return (
    <Stack gap={6} mt="sm">
      <Group gap="xs">
        <Text size="sm" fw={600}>{REASONS_TITLE} ({reasons.length})</Text>
        {Object.entries(counts).map(([severity, n]) => (
          <Badge key={severity} size="xs" variant="light" color={REASON_SEVERITY_COLOR[severity as keyof typeof REASON_SEVERITY_COLOR]}>{severity}: {n}</Badge>
        ))}
      </Group>
      <ScrollArea.Autosize mah={360}>
        <Table.ScrollContainer minWidth={520}>
          <Table>
            <Table.Thead><Table.Tr><Table.Th>Severity</Table.Th><Table.Th>Issue</Table.Th><Table.Th>How to fix</Table.Th></Table.Tr></Table.Thead>
            <Table.Tbody>
              {reasons.map((r, i) => (
                <Table.Tr key={`${r.code}-${i}`}>
                  <Table.Td><Badge size="xs" variant="light" color={REASON_SEVERITY_COLOR[r.severity]}>{r.severity}</Badge></Table.Td>
                  <Table.Td><Text size="xs" fw={600}>{r.title}</Text>{r.detail && <Text size="xs" c="dimmed">{r.detail}</Text>}</Table.Td>
                  <Table.Td><Text size="xs">{r.fix}</Text></Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </ScrollArea.Autosize>
    </Stack>
  );
}

function FailureGuide({ run, guides }: { run: DeploymentRunModel; guides: readonly FailureGuideWire[] }) {
  const failed = (run.stages ?? []).find((s) => FAILED_STAGE_STATUSES.includes(s.status));
  const guide = guideForFailure(guides, failed?.stage ?? "", `${run.failure_reason ?? ""} ${failed?.message ?? ""}`);
  if (!guide) return null;
  return (
    <Stack gap={4} mt="xs">
      <Text size="sm" fw={600}>{guide.title}</Text>
      <Text size="sm"><b>Why it failed:</b> {guide.why}</Text>
      <Text size="sm"><b>How to fix it:</b> {guide.fix}</Text>
    </Stack>
  );
}

export function RunDetails({ run: wireRun, guides = [] }: { run: DeploymentRunModel; guides?: readonly FailureGuideWire[] }) {
  // Go serialises a nil slice as "stages": null.
  const run = { ...wireRun, stages: wireRun.stages ?? [] };
  const repository = run.repository_owner && run.repository_name ? `${run.repository_owner}/${run.repository_name}` : run.repository_id;
  const elapsed = runElapsedMs(run);
  const repoLink = repositoryLinkUrl(run);
  const source = present([
    repository && { label: "Repository", node: repoLink ? <SafeLink url={repoLink} text={repository} /> : repository },
    run.ref && { label: "Branch", node: run.ref },
    run.commit_sha && {
      label: "Commit",
      node: (
        <Stack gap={2}>
          <Text size="sm" ff="monospace">{run.commit_sha.slice(0, COMMIT_SHA_DISPLAY_LENGTH)}</Text>
          <Copyable value={run.commit_sha} label="commit SHA" />
        </Stack>
      )
    },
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
    run.build_mode && { label: "Build mode", node: <Badge size="xs" variant="light" color={THEME_STATUS_COLOR.active}>{word(run.build_mode)}</Badge> },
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
    run.image_repository && { label: "Image repository", node: run.image_repository },
    run.image_digest
      ? { label: "Image digest", node: <Copyable value={run.image_digest} label="image digest" /> }
      : { label: "Image", node: `No image yet. ${run.failure_reason || run.stages.find((s) => FAILED_STAGE_STATUSES.includes(s.status))?.message || `Run status: ${word(run.status)}.`}` }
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
    <Stack gap={UI_SPACE.lg}>
      {/* A stage such as publishing can fail while the run itself succeeds; its reason and fix still show. */}
      {(run.failure_reason || runFailureReasons(run).length > 0) && (
        <Alert color={THEME_STATUS_COLOR.danger} title={run.failure_reason ? "Deployment failed" : "Deployed with problems"} icon={<IconAlertTriangle size={16} aria-hidden="true" />} role="alert">
          {run.failure_reason && `${run.failure_reason} See the build logs below for the full output.`}
          <FailureGuide run={run} guides={guides} />
          <FailureReasons run={run} />
        </Alert>
      )}

      <OrchestratorSectionCard title={SUMMARY_TITLE} icon={<IconPackage size={14} aria-hidden="true" />}>
        <SummaryTabs sections={[
          { title: "Source", hint: DEPLOYMENT_HINTS.runSource, rows: source },
          { title: "Build", hint: DEPLOYMENT_HINTS.runBuild, rows: build },
          { title: "Deployment", hint: DEPLOYMENT_HINTS.runDeployment, rows: deployment }
        ]} />
      </OrchestratorSectionCard>

      {run.stages.length > 0 && (
        <OrchestratorSectionCard
          title={STAGES_TITLE}
          count={run.stages.length}
          icon={<IconListDetails size={14} aria-hidden="true" />}
          paddedBody={false}
        >
          <Table.ScrollContainer minWidth={560}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Stage</Table.Th>
                  <Table.Th>Status</Table.Th>
                  <Table.Th>Started</Table.Th>
                  <Table.Th>Finished</Table.Th>
                  <Table.Th ta="right">Duration</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {run.stages.map((s, idx) => <StageRow key={idx} stage={s} />)}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </OrchestratorSectionCard>
      )}
    </Stack>
  );
}
