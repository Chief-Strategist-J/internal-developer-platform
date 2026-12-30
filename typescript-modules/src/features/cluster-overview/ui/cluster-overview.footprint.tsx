"use client";

import { useEffect, useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppTextInput } from "../../../shared/ui/inputs";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { DESCRIPTIONS, SECTIONS, TEXT } from "../constants/cluster-overview.constants";
import { footprintQueryError, readyText, sortEvents } from "../controller/cluster-overview.helpers";
import type { ClusterFocus, FootprintQuery, FootprintWire } from "../models/cluster-overview.model";
import { DataTable, Hint, ResourceSection, StatusBadge, useResource } from "./cluster-overview.resource";
import { autoscalerColumns, claimColumns, EndpointBadges, eventColumns, ingressColumns, ResourceQuantities, type TabProps } from "./cluster-overview.tabs";

export function FootprintTab({ api, focus }: TabProps & { focus: ClusterFocus | null }) {
  const [runId, setRunId] = useState(focus?.runId ?? "");
  const [service, setService] = useState(focus?.service ?? "");
  const [namespace, setNamespace] = useState(focus?.namespace ?? "");
  const [query, setQuery] = useState<FootprintQuery | null>(focus && !footprintQueryError(focus) ? focus : null);
  const [auto, setAuto] = useState(false);
  const [tried, setTried] = useState(false);
  useEffect(() => {
    if (!focus) return;
    setRunId(focus.runId ?? ""); setService(focus.service ?? ""); setNamespace(focus.namespace ?? "");
    setQuery(footprintQueryError(focus) ? null : focus);
  }, [focus]);
  const resource = useResource<FootprintWire | null>(
    async () => (query ? api.footprint(query) : { ok: true as const, data: null }),
    auto, JSON.stringify(query)
  );
  const invalid = footprintQueryError({ runId, service, namespace });
  return (
    <Stack gap={16}>
      <form noValidate onSubmit={(e) => { e.preventDefault(); setTried(true); if (!invalid) setQuery({ runId, service, namespace }); }}>
        <Stack gap={8}>
          <Group gap={4}><Text fw={600}>{TEXT.footprintSearchTitle}</Text><Hint id="footprint" subject={TEXT.footprintSearchTitle} /></Group>
          <Group align="flex-end" gap={8} wrap="wrap">
            <AppTextInput label={<LabelWithHint label={TEXT.footprintRunId} hint={DESCRIPTIONS.footprintRun} />} error={tried && invalid} value={runId} onChange={(e) => setRunId(e.currentTarget.value)} />
            <AppTextInput label={<LabelWithHint label={TEXT.footprintService} hint={DESCRIPTIONS.footprintService} />} error={tried && invalid} value={service} onChange={(e) => setService(e.currentTarget.value)} />
            <AppTextInput label={TEXT.footprintNamespace} value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
            <AppButton compact type="submit">{TEXT.footprintFind}</AppButton>
          </Group>
          {invalid && <Text size="xs" c="dimmed">{TEXT.footprintNeedInput}</Text>}
        </Stack>
      </form>
      {query && (
        <ResourceSection title={SECTIONS.footprint} hint="footprint" resource={resource} auto={{ value: auto, onChange: setAuto }}>
          {(f) => !f ? null : (
            <Stack gap={UI_SPACE.lg}>
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 5 }} spacing={UI_SPACE.sm} verticalSpacing={UI_SPACE.sm}>
                <Paper withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)" h="100%">
                  <Stack gap={6}>
                    <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.04em", lineHeight: 1.3 }}>{TEXT.footprintNamespace}</Text>
                    <Text size="sm" fw={600} c="var(--text-primary)">{f.namespace || TEXT.emptyValue}</Text>
                  </Stack>
                </Paper>
                <Paper withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)" h="100%">
                  <Stack gap={6}>
                    <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.04em", lineHeight: 1.3 }}>{TEXT.footprintService}</Text>
                    <Text size="sm" fw={600} c="var(--text-primary)">{f.service || TEXT.emptyValue}</Text>
                  </Stack>
                </Paper>
                <Paper withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)" h="100%">
                  <Stack gap={6}>
                    <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.04em", lineHeight: 1.3 }}>{TEXT.footprintResolvedBy}</Text>
                    <Badge size="sm" variant="light" color="gray" w="fit-content">{f.resolvedBy || TEXT.emptyValue}</Badge>
                  </Stack>
                </Paper>
                <Paper withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)" h="100%">
                  <Stack gap={6}>
                    <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.04em", lineHeight: 1.3 }}>{TEXT.footprintRun}</Text>
                    {f.deployRunId ? <Code className="tabular-nums" w="fit-content">{f.deployRunId}</Code> : <Text size="sm" c="dimmed">{TEXT.emptyValue}</Text>}
                  </Stack>
                </Paper>
                <Paper withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)" h="100%">
                  <Stack gap={6}>
                    <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.04em", lineHeight: 1.3 }}>{TEXT.footprintCommit}</Text>
                    {f.commitSha ? <Code className="tabular-nums" w="fit-content">{f.commitSha.slice(0, 8)}</Code> : <Text size="sm" c="dimmed">{TEXT.emptyValue}</Text>}
                  </Stack>
                </Paper>
              </SimpleGrid>
              {f.workloads.length === 0 && f.pods.length === 0 && <Alert variant="light" color="gray">{TEXT.footprintEmpty}</Alert>}
              <DataTable caption={SECTIONS.workloads} rows={f.workloads} rowKey={(w) => `${w.kind}/${w.name}`} columns={[
                { header: "Workload", hint: "workloads", cell: (w) => `${w.kind} ${w.name}` },
                { header: "Ready of desired", hint: "desiredReady", cell: (w) => <StatusBadge status={w.kind === "CronJob" || (w.ready >= w.desired && w.desired > 0) ? "healthy" : "degraded"} label={readyText(w)} /> },
                { header: "Images", cell: (w) => w.images.join(", ") || TEXT.none }
              ]} />
              <DataTable caption={SECTIONS.pods} rows={f.pods} rowKey={(p) => p.name} columns={[
                { header: "Pod", hint: "pods", cell: (p) => p.name },
                { header: "Phase", cell: (p) => <StatusBadge status={p.phase} /> },
                { header: "Restarts", hint: "restarts", cell: (p) => p.restarts },
                { header: "Node", cell: (p) => p.node || TEXT.none },
                { header: "Requests and limits", hint: "resources", cell: (p) => <ResourceQuantities requests={p.requests} limits={p.limits} /> }
              ]} />
              <DataTable caption={SECTIONS.services} rows={f.services} rowKey={(s) => s.name} columns={[
                { header: "Service", hint: "services", cell: (s) => s.name },
                { header: "Type", cell: (s) => s.type },
                { header: "DNS name", hint: "dns", cell: (s) => s.dnsName },
                { header: "Endpoints", hint: "endpoints", cell: (s) => <EndpointBadges ready={s.endpointsReady} notReady={s.endpointsNotReady} /> }
              ]} />
              <DataTable caption={SECTIONS.footprintUrls} rows={f.ingresses} rowKey={(i) => i.name} columns={ingressColumns(false)} />
              <DataTable caption={SECTIONS.footprintVolumes} rows={f.claims} rowKey={(c) => c.name} columns={claimColumns()} />
              <DataTable caption={SECTIONS.footprintAutoscaler} rows={f.autoscalers} rowKey={(a) => a.name} columns={autoscalerColumns()} />
              <DataTable caption={SECTIONS.footprintWarnings} rows={sortEvents(f.warningEvents)} rowKey={(e) => `${e.objectName}/${e.reason}/${e.lastSeen}`} columns={eventColumns()} />
            </Stack>
          )}
        </ResourceSection>
      )}
    </Stack>
  );
}
