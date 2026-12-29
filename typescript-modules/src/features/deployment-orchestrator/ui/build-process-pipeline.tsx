"use client";

import { Alert, Anchor, Badge, Box, Code, Group, Paper, Progress, SimpleGrid, Stack, Text, ThemeIcon, VisuallyHidden } from "@mantine/core";
import { IconAlertTriangle, IconCircleCheck, IconCircleDashed, IconClock, IconExternalLink, IconGitBranch, IconPlayerPlay } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { InfoHint } from "../../../shared/ui/info-hint";
import { show, tone, word } from "../../../shared/utils.plain";
import { safeHttpUrl } from "../../../shared/utils.url";
import { DEPLOYMENT_HINTS, DEPLOYMENT_PIPELINE } from "../models/deployment-orchestrator.descriptions";
import { buildPipelineStages, formatDurationMs, stageSummary, type DeploymentRunModel, type PipelineStageStatus, type PipelineStageView } from "../models/deployment-orchestrator.model";
import { OrchestratorSectionCard } from "./orchestrator-panel";

const STAGE_LABEL_WIDTH = 64;
const STAGE_HEADER_MIN_HEIGHT = 40;
const PROGRESS_FULL = 100;

function stageBadgeColor(status: PipelineStageStatus): string {
  if (status === "RUNNING") return THEME_STATUS_COLOR.active;
  if (status === "QUEUED") return THEME_STATUS_COLOR.pending;
  if (status === "SKIPPED") return THEME_STATUS_COLOR.neutral;
  return tone(status);
}

function StageStatusIcon({ status }: { status: PipelineStageStatus }) {
  if (status === "PASSED") return <IconCircleCheck size={14} aria-hidden="true" />;
  if (status === "RUNNING") return <IconPlayerPlay size={14} aria-hidden="true" />;
  if (status === "FAILED") return <IconAlertTriangle size={14} aria-hidden="true" />;
  if (status === "QUEUED") return <IconClock size={14} aria-hidden="true" />;
  return <IconCircleDashed size={14} aria-hidden="true" />;
}

function StageMetaRow({ label, value }: { label: string; value: string }) {
  return (
    <Group gap={UI_SPACE.sm} wrap="nowrap" align="baseline">
      <Text size="xs" c="dimmed" miw={STAGE_LABEL_WIDTH} style={{ flexShrink: 0 }}>{label}</Text>
      <Text size="xs" fw={500} className="tabular-nums" style={{ overflowWrap: "anywhere" }}>{value}</Text>
    </Group>
  );
}

function StageCard({ stage, run }: { stage: PipelineStageView; run: DeploymentRunModel }) {
  const color = stageBadgeColor(stage.status);
  const ciHref = stage.id === "build" && run.ci_run_url ? safeHttpUrl(run.ci_run_url) : null;
  const commandLabel = run.build_mode === "ci" ? "CI dispatch" : run.build_mode === "local" ? "CLI command" : "Build target";
  const hasMeta = Boolean(stage.provider || stage.startedAt || stage.finishedAt || stage.durationMs !== undefined);

  return (
    <Paper
      withBorder
      p={0}
      radius="md"
      bg="var(--bg-surface)"
      component="section"
      aria-label={stage.title}
      style={{
        overflow: "hidden",
        display: "flex",
        flexDirection: "column",
        height: "100%",
        borderColor: stage.status === "RUNNING" ? "var(--color-primary)" : undefined
      }}
    >
      <Box h={2} bg={`var(--mantine-color-${color}-6)`} style={{ flexShrink: 0 }} />
      <Stack gap={UI_SPACE.sm} p={UI_SPACE.lg} style={{ flex: 1 }}>
        <Group justify="space-between" align="flex-start" gap={UI_SPACE.sm} wrap="nowrap" mih={STAGE_HEADER_MIN_HEIGHT}>
          <Group gap={UI_SPACE.sm} align="flex-start" wrap="nowrap" miw={0}>
            <ThemeIcon size={22} radius="sm" variant="light" color={color} style={{ flexShrink: 0, marginTop: 1 }}>
              <StageStatusIcon status={stage.status} />
            </ThemeIcon>
            <Text fw={600} size="sm" lh={1.35} style={{ overflowWrap: "anywhere" }}>{stage.title}</Text>
          </Group>
          <Badge size="xs" variant="light" color={color} style={{ flexShrink: 0 }}>{word(stage.status)}</Badge>
        </Group>

        <Text size="xs" c="dimmed" style={{ overflowWrap: "anywhere" }}>{stage.subtitle}</Text>

        {stage.commandOrDispatch && (
          <Box p={UI_SPACE.sm} bg="var(--bg-surface-elevated)" style={{ borderRadius: "var(--mantine-radius-sm)", border: "1px solid var(--border-subtle)" }}>
            <Stack gap={4}>
              <Text fz="11px" fw={500} tt="uppercase" lts="0.04em" c="var(--text-muted)">{commandLabel}</Text>
              {ciHref ? (
                <Anchor size="xs" href={ciHref} target="_blank" rel="noreferrer" style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
                  {stage.commandOrDispatch}
                  <IconExternalLink size={12} aria-hidden="true" />
                  <VisuallyHidden> (opens in a new tab)</VisuallyHidden>
                </Anchor>
              ) : (
                <Code style={{ overflowWrap: "anywhere", whiteSpace: "pre-wrap", padding: 0, background: "transparent", fontSize: 12 }}>{stage.commandOrDispatch}</Code>
              )}
            </Stack>
          </Box>
        )}

        {hasMeta && (
          <Stack gap={4} mt="auto" pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            {stage.provider && <StageMetaRow label="Provider" value={word(stage.provider)} />}
            {stage.durationMs !== undefined && <StageMetaRow label="Duration" value={formatDurationMs(stage.durationMs)} />}
            {stage.startedAt && <StageMetaRow label="Started" value={show(stage.startedAt, "started_at")} />}
            {stage.finishedAt && <StageMetaRow label="Finished" value={show(stage.finishedAt, "finished_at")} />}
          </Stack>
        )}

        {stage.reason && (
          <Alert
            p={UI_SPACE.sm}
            mt={hasMeta ? 0 : "auto"}
            color={stage.status === "SKIPPED" ? THEME_STATUS_COLOR.pending : THEME_STATUS_COLOR.danger}
            icon={<IconAlertTriangle size={14} aria-hidden="true" />}
            role={stage.status === "SKIPPED" ? "note" : "alert"}
          >
            <Stack gap={4}>
              <Text size="xs" style={{ overflowWrap: "anywhere" }}>{stageSummary(stage.reason)}</Text>
              {stage.reason.includes("\n") && <Text size="xs" c="dimmed">Full output is under Build logs in Run details.</Text>}
            </Stack>
          </Alert>
        )}
      </Stack>
    </Paper>
  );
}

export function BuildProcessPipeline({ run }: { run: DeploymentRunModel }) {
  const stages = buildPipelineStages(run);
  const completedCount = stages.filter((s) => s.status === "PASSED" || s.status === "SKIPPED").length;
  const hasFailed = stages.some((s) => s.status === "FAILED");
  const progressValue = stages.length > 0 ? (completedCount / stages.length) * PROGRESS_FULL : 0;
  const progressColor = hasFailed ? THEME_STATUS_COLOR.danger : completedCount === stages.length ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.active;

  return (
    <OrchestratorSectionCard
      title={DEPLOYMENT_PIPELINE.title}
      icon={<IconGitBranch size={14} aria-hidden="true" />}
      badge={
        <>
          <Badge size="xs" variant="light" color={progressColor} className="tabular-nums">{completedCount}/{stages.length} stages</Badge>
          <InfoHint subject={DEPLOYMENT_PIPELINE.title} text={DEPLOYMENT_HINTS.buildProcess} />
        </>
      }
    >
      <Progress value={progressValue} color={progressColor} size="xs" radius="xl" aria-label="Pipeline stage progress" />
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={UI_SPACE.sm} verticalSpacing={UI_SPACE.sm}>
        {stages.map((stage) => (
          <StageCard key={stage.id} stage={stage} run={run} />
        ))}
      </SimpleGrid>
    </OrchestratorSectionCard>
  );
}
