"use client";

import React from "react";
import { Alert, Anchor, Badge, Code, Group, Paper, SimpleGrid, Stack, Text, VisuallyHidden } from "@mantine/core";
import { InfoHint } from "../../../shared/ui/info-hint";
import { SectionHeader } from "../../../shared/ui/section-header";
import { show, tone, word } from "../../../shared/utils.plain";
import { safeHttpUrl } from "../../../shared/utils.url";
import { DEPLOYMENT_HINTS, DEPLOYMENT_PIPELINE } from "../models/deployment-orchestrator.descriptions";
import { buildPipelineStages, formatDurationMs, type DeploymentRunModel, type PipelineStageStatus, type PipelineStageView } from "../models/deployment-orchestrator.model";

function stageBadgeColor(status: PipelineStageStatus): string {
  if (status === "RUNNING") return "blue";
  if (status === "SKIPPED" || status === "QUEUED") return "yellow";
  return tone(status);
}

function StageCard({ stage, run }: { stage: PipelineStageView; run: DeploymentRunModel }) {
  const color = stageBadgeColor(stage.status);
  const ciHref = stage.id === "build" && run.ci_run_url ? safeHttpUrl(run.ci_run_url) : null;

  return (
    <Paper withBorder p={12} radius="sm" component="section" aria-label={stage.title}>
      <Stack gap={6}>
        <Group justify="space-between" align="flex-start" gap={6} wrap="nowrap">
          <Text fw={600} size="sm" style={{ overflowWrap: "anywhere" }}>{stage.title}</Text>
          <Badge size="xs" variant="light" color={color} style={{ flexShrink: 0 }}>{word(stage.status)}</Badge>
        </Group>
        <Text size="xs" c="dimmed" style={{ overflowWrap: "anywhere" }}>{stage.subtitle}</Text>
        {stage.provider && (
          <Text size="xs"><Text span c="dimmed">Provider: </Text>{word(stage.provider)}</Text>
        )}
        {stage.commandOrDispatch && (
          <Stack gap={2}>
            <Text size="xs" c="dimmed">{run.build_mode === "ci" ? "CI dispatch" : run.build_mode === "local" ? "CLI command" : "Build target"}</Text>
            {ciHref ? (
              <Anchor size="xs" href={ciHref} target="_blank" rel="noreferrer">
                {stage.commandOrDispatch}
                <VisuallyHidden> (opens in a new tab)</VisuallyHidden>
              </Anchor>
            ) : (
              <Code style={{ overflowWrap: "anywhere", whiteSpace: "pre-wrap" }}>{stage.commandOrDispatch}</Code>
            )}
          </Stack>
        )}
        {(stage.startedAt || stage.finishedAt || stage.durationMs !== undefined) && (
          <Stack gap={2}>
            {stage.durationMs !== undefined && (
              <Text size="xs" className="tabular-nums"><Text span c="dimmed">Duration: </Text>{formatDurationMs(stage.durationMs)}</Text>
            )}
            {stage.startedAt && (
              <Text size="xs" className="tabular-nums"><Text span c="dimmed">Started: </Text>{show(stage.startedAt, "started_at")}</Text>
            )}
            {stage.finishedAt && (
              <Text size="xs" className="tabular-nums"><Text span c="dimmed">Finished: </Text>{show(stage.finishedAt, "finished_at")}</Text>
            )}
          </Stack>
        )}
        {stage.reason && (
          <Alert p={6} color={stage.status === "SKIPPED" ? "yellow" : "red"} role={stage.status === "SKIPPED" ? "note" : "alert"}>
            <Text size="xs" style={{ overflowWrap: "anywhere" }}>{stage.reason}</Text>
          </Alert>
        )}
      </Stack>
    </Paper>
  );
}

export function BuildProcessPipeline({ run }: { run: DeploymentRunModel }) {
  const stages = buildPipelineStages(run);

  return (
    <Stack gap={8} component="section" aria-label={DEPLOYMENT_PIPELINE.title}>
      <SectionHeader
        title={DEPLOYMENT_PIPELINE.title}
        badge={
          <>
            <Badge size="xs" variant="light" color={tone(run.status)}>{word(run.status)}</Badge>
            <InfoHint subject={DEPLOYMENT_PIPELINE.title} text={DEPLOYMENT_HINTS.buildProcess} />
          </>
        }
      />
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
        {stages.map((stage) => (
          <StageCard key={stage.id} stage={stage} run={run} />
        ))}
      </SimpleGrid>
    </Stack>
  );
}
