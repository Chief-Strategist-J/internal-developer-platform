"use client";

import React from "react";
import { Alert, Anchor, Badge, Box, Code, Group, Progress, Stack, Text, Tooltip, VisuallyHidden } from "@mantine/core";
import { IconAlertTriangle, IconExternalLink, IconGitBranch } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { InfoHint } from "../../../shared/ui/info-hint";
import { show, tone, word } from "../../../shared/utils.plain";
import { safeHttpUrl } from "../../../shared/utils.url";
import { DEPLOYMENT_HINTS, DEPLOYMENT_PIPELINE } from "../models/deployment-orchestrator.descriptions";
import { buildPipelineStages, formatDurationMs, stageSummary, type DeploymentRunModel, type PipelineStageStatus, type PipelineStageView } from "../models/deployment-orchestrator.model";
import { OrchestratorSectionCard } from "./orchestrator-panel";

const PROGRESS_FULL = 100;
const AXIS_INTERVALS = 4;
const TIMELINE_COLUMNS = "minmax(180px, 260px) 1fr 80px";
const TIMELINE_MIN_WIDTH = 560;
const BAR_MIN_WIDTH = 4;
const BAR_HEIGHT = 12;
const PERCENT = 100;

function stageBadgeColor(status: PipelineStageStatus): string {
  if (status === "RUNNING") return THEME_STATUS_COLOR.active;
  if (status === "QUEUED") return THEME_STATUS_COLOR.pending;
  if (status === "SKIPPED") return THEME_STATUS_COLOR.neutral;
  return tone(status);
}

// Steps run one after another; a step's own records give its time, so the build total (which includes fetching the source) is not counted twice.
function stepDurationMs(stage: PipelineStageView): number | undefined {
  const recorded = stage.stages.reduce((sum, s) => sum + (s.duration_ms > 0 ? s.duration_ms : 0), 0);
  return recorded > 0 ? recorded : stage.durationMs;
}

function TimelineRow({ children }: { children: React.ReactNode }) {
  return <Box style={{ display: "grid", gridTemplateColumns: TIMELINE_COLUMNS, gap: "var(--mantine-spacing-sm)", alignItems: "center" }}>{children}</Box>;
}

function StageBar({ stage, offsetMs, totalMs }: { stage: PipelineStageView; offsetMs: number; totalMs: number }) {
  const duration = stepDurationMs(stage);
  const shown = duration !== undefined || stage.status === "RUNNING";
  const when = [
    duration !== undefined ? formatDurationMs(duration) : word(stage.status),
    stage.startedAt ? `started ${show(stage.startedAt, "started_at")}` : "",
    stage.finishedAt ? `finished ${show(stage.finishedAt, "finished_at")}` : ""
  ].filter(Boolean).join(", ");
  return (
    <Box pos="relative" h={BAR_HEIGHT} bg="var(--bg-surface-elevated)">
      {shown && (
        <Tooltip label={when} withArrow>
          <Box
            role="img"
            aria-label={when}
            pos="absolute"
            h={BAR_HEIGHT}
            bg={`var(--mantine-color-${stageBadgeColor(stage.status)}-6)`}
            style={{
              left: `${(offsetMs / totalMs) * PERCENT}%`,
              width: `${((duration ?? 0) / totalMs) * PERCENT}%`,
              minWidth: BAR_MIN_WIDTH
            }}
          />
        </Tooltip>
      )}
    </Box>
  );
}

function StageTimeline({ stages, run }: { stages: readonly PipelineStageView[]; run: DeploymentRunModel }) {
  const durations = stages.map((stage) => stepDurationMs(stage) ?? 0);
  const offsets = durations.map((_, i) => durations.slice(0, i).reduce((sum, ms) => sum + ms, 0));
  const totalMs = durations.reduce((sum, ms) => sum + ms, 0) || 1;
  return (
    <Box style={{ overflowX: "auto" }}>
      <Stack gap={UI_SPACE.sm} miw={TIMELINE_MIN_WIDTH}>
        <TimelineRow>
          <Text size="xs" c="dimmed">Stage</Text>
          <Group justify="space-between" wrap="nowrap">
            {Array.from({ length: AXIS_INTERVALS + 1 }, (_, n) => (
              <Text key={n} size="xs" c="dimmed" className="tabular-nums">{formatDurationMs(Math.round((totalMs * n) / AXIS_INTERVALS))}</Text>
            ))}
          </Group>
          <Text size="xs" c="dimmed" ta="right">Duration</Text>
        </TimelineRow>
        {stages.map((stage, i) => (
          <Box key={stage.id} component="section" aria-label={stage.title}>
            <TimelineRow>
              <Box miw={0}>
                <Group gap={6} wrap="nowrap">
                  <Text size="sm" fw={600}>{stage.title}</Text>
                  <Badge size="xs" variant="light" color={stageBadgeColor(stage.status)} style={{ flexShrink: 0 }}>{word(stage.status)}</Badge>
                </Group>
                <Text size="xs" c="dimmed" style={{ overflowWrap: "anywhere" }}>{stage.subtitle}{stage.provider ? ` · ${word(stage.provider)}` : ""}</Text>
              </Box>
              <StageBar stage={stage} offsetMs={offsets[i]!} totalMs={totalMs} />
              <Text size="sm" ta="right" className="tabular-nums">{durations[i]! > 0 ? formatDurationMs(durations[i]!) : "—"}</Text>
            </TimelineRow>
            <StageNotes stage={stage} run={run} />
          </Box>
        ))}
      </Stack>
    </Box>
  );
}

function StageNotes({ stage, run }: { stage: PipelineStageView; run: DeploymentRunModel }) {
  const ciHref = stage.id === "build" && run.ci_run_url ? safeHttpUrl(run.ci_run_url) : null;
  const commandLabel = run.build_mode === "ci" ? "CI dispatch" : run.build_mode === "local" ? "CLI command" : "Build target";
  return (
    <>
      {stage.commandOrDispatch && (
        <Group gap={6} mt={4} wrap="nowrap" align="baseline">
          <Text size="xs" c="dimmed" style={{ flexShrink: 0 }}>{commandLabel}:</Text>
          {ciHref ? (
            <Anchor size="xs" href={ciHref} target="_blank" rel="noreferrer" style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
              {stage.commandOrDispatch}
              <IconExternalLink size={12} aria-hidden="true" />
              <VisuallyHidden> (opens in a new tab)</VisuallyHidden>
            </Anchor>
          ) : (
            <Code style={{ overflowWrap: "anywhere", whiteSpace: "pre-wrap", padding: 0, background: "transparent", fontSize: 12 }}>{stage.commandOrDispatch}</Code>
          )}
        </Group>
      )}
      {stage.reason && (
        <Alert
          p={UI_SPACE.sm}
          mt={4}
          color={stage.status === "SKIPPED" ? THEME_STATUS_COLOR.pending : THEME_STATUS_COLOR.danger}
          icon={<IconAlertTriangle size={14} aria-hidden="true" />}
          role={stage.status === "SKIPPED" ? "note" : "alert"}
        >
          <Stack gap={4}>
            <Text size="xs" style={{ overflowWrap: "anywhere" }}>{stageSummary(stage.reason)}</Text>
            {stage.reason.includes("\n") && <Text size="xs" c="dimmed">Full output is under Stages and build logs in Run details.</Text>}
          </Stack>
        </Alert>
      )}
    </>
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
      <StageTimeline stages={stages} run={run} />
    </OrchestratorSectionCard>
  );
}
