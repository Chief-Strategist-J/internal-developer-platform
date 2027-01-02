"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Alert, Anchor, Badge, Box, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { ClusterSelect } from "../../../shared/ui/cluster-select";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionCard } from "../../../shared/ui/section-card";
import { useBackendList } from "../../../shared/use-backend-list";
import { QuickDeployHttpAdapter } from "../adapter/quick-deploy.adapter";
import { QuickDeployController } from "../controller/quick-deploy.controller";
import { STEP_TITLES, blockers, matchingTrust, serviceId, type StepId, type StepStatus, type Steps } from "../models/quick-deploy.model";
import { QuickDeployState } from "../state/quick-deploy.state";

const STATUS_COLOR: Record<StepStatus, string> = {
  pending: THEME_STATUS_COLOR.neutral, running: THEME_STATUS_COLOR.neutral, done: THEME_STATUS_COLOR.ok, blocked: THEME_STATUS_COLOR.danger
};

const AXIS_INTERVALS = 4;
const TIMELINE_COLUMNS = "minmax(180px, 280px) 1fr 90px";
const TIMELINE_MIN_WIDTH = 560;
const BAR_HEIGHT = 12;
const BAR_MIN_WIDTH = 4;
const PERCENT = 100;
const MS_PER_SECOND = 1000;
const SECONDS_PER_MINUTE = 60;

function duration(ms: number): string {
  const seconds = Math.round(ms / MS_PER_SECOND);
  const minutes = Math.floor(seconds / SECONDS_PER_MINUTE);
  return minutes ? `${minutes} min ${seconds % SECONDS_PER_MINUTE} s` : `${seconds} s`;
}

function TimelineRow({ children }: { children: React.ReactNode }) {
  return <Box style={{ display: "grid", gridTemplateColumns: TIMELINE_COLUMNS, gap: "var(--mantine-spacing-sm)", alignItems: "center" }}>{children}</Box>;
}

function StepTimeline({ steps }: { steps: Steps }) {
  const ids = Object.keys(STEP_TITLES) as StepId[];
  const now = Date.now();
  const starts = ids.flatMap((id) => steps[id].startedAt ?? []);
  const from = starts.length ? Math.min(...starts) : now;
  const to = Math.max(from, ...ids.flatMap((id) => (steps[id].startedAt ? steps[id].finishedAt ?? now : [])));
  const total = Math.max(to - from, 1);
  const spent = (id: StepId) => (steps[id].startedAt ? (steps[id].finishedAt ?? now) - steps[id].startedAt! : 0);
  const slowest = ids.reduce((a, b) => (spent(b) > spent(a) ? b : a));
  const color = (id: StepId) => (id === slowest && steps[id].status === "done" ? THEME_STATUS_COLOR.pending : STATUS_COLOR[steps[id].status]);
  const gridLines = { backgroundImage: "linear-gradient(to right, var(--border-subtle) 1px, transparent 1px)", backgroundSize: `${PERCENT / AXIS_INTERVALS}% 100%` };
  return (
    <Paper withBorder radius="md" p={UI_SPACE.lg} bg="var(--bg-canvas)" style={{ overflowX: "auto" }}>
      <Stack gap={UI_SPACE.sm} miw={TIMELINE_MIN_WIDTH}>
        <Text fz={28} fw={600} className="tabular-nums">{duration(to - from)}</Text>
        <TimelineRow>
          <Text size="xs" c="dimmed">Step</Text>
          <Group justify="space-between" wrap="nowrap">
            {Array.from({ length: AXIS_INTERVALS + 1 }, (_, n) => (
              <Text key={n} size="xs" c="dimmed" className="tabular-nums">{duration((total * n) / AXIS_INTERVALS)}</Text>
            ))}
          </Group>
          <Text size="xs" c="dimmed" ta="right">Duration</Text>
        </TimelineRow>
        {ids.map((id) => {
          const step = steps[id];
          return (
            <TimelineRow key={id}>
              <Box miw={0}>
                <Group gap={6} wrap="nowrap">
                  <Text size="sm" fw={600}>{STEP_TITLES[id]}</Text>
                  <Badge size="xs" variant="light" color={STATUS_COLOR[step.status]}>{step.status}</Badge>
                </Group>
                {id === "exposure" && step.note.startsWith("http")
                  ? <Anchor size="xs" ff="var(--mantine-font-family-monospace)" href={step.note} target="_blank" rel="noopener noreferrer">{step.note}</Anchor>
                  : step.note ? <Text size="xs" c="dimmed" style={{ whiteSpace: "pre-line" }}>{step.note}</Text> : null}
              </Box>
              <Box pos="relative" h={BAR_HEIGHT} style={gridLines}>
                {step.startedAt && (
                  <Box
                    role="img"
                    aria-label={`${STEP_TITLES[id]}: ${duration(spent(id))}`}
                    pos="absolute"
                    h={BAR_HEIGHT}
                    bg={`var(--mantine-color-${color(id)}-6)`}
                    style={{ left: `${((step.startedAt - from) / total) * PERCENT}%`, width: `${(spent(id) / total) * PERCENT}%`, minWidth: BAR_MIN_WIDTH, borderRadius: "var(--mantine-radius-sm)" }}
                  />
                )}
              </Box>
              <Text size="sm" ta="right" className="tabular-nums">{step.startedAt ? duration(spent(id)) : "—"}</Text>
            </TimelineRow>
          );
        })}
      </Stack>
    </Paper>
  );
}

interface Props {
  token: string;
  baseUrl: string;
  pollDecision: (o: { status: string; consecutiveErrors: number; watchedMs: number; hidden: boolean }) => string;
  pollDelayMs: (consecutiveErrors: number) => number;
}

export function QuickDeployView({ token, baseUrl, pollDecision, pollDelayMs }: Readonly<Props>) {
  const [version, setVersion] = useState(0);
  const [hidden, setHidden] = useState(false);
  const watchStart = useRef(0);
  const { state, controller } = useMemo(() => {
    const model = new QuickDeployState();
    return { state: model, controller: new QuickDeployController(model, new QuickDeployHttpAdapter(baseUrl), () => setVersion((v) => v + 1)) };
  }, [baseUrl]);
  const environments = useBackendList("environments", token, baseUrl);
  const { form, lookups, run, steps, service } = state;

  useEffect(() => { if (token) void controller.load(token); }, [controller, token]);
  useEffect(() => {
    const onVisibility = () => setHidden(document.hidden);
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);
  useEffect(() => { watchStart.current = Date.now(); }, [run?.id]);

  const decision = run ? pollDecision({ status: run.status, consecutiveErrors: state.pollErrors, watchedMs: Date.now() - watchStart.current, hidden }) : "done";
  useEffect(() => {
    if (decision !== "poll") return;
    const timer = setTimeout(() => void controller.poll(token), pollDelayMs(state.pollErrors));
    return () => clearTimeout(timer);
  }, [controller, decision, pollDelayMs, state, token, version]);

  const problems = blockers(form, service, lookups.build);
  // The registry lists cloud environment types only; a repository can be approved for an environment that has no record there.
  const trusted = lookups.trusts.filter((t) => t.repositoryId === form.repositoryId).map((t) => ({ value: t.environment, label: t.environment }));
  const environmentOptions = [...new Map([...environments.options, ...trusted].map((o) => [o.value, o])).values()];
  const busy = state.isLoading || decision === "poll" || decision === "pause-hidden";
  const trust = form.serviceName && form.environment && form.repositoryId ? matchingTrust(lookups.trusts, form) : undefined;
  const needsTrust = Boolean(form.serviceName && form.environment && form.repositoryId) && trust?.status !== "APPROVED";
  const started = Object.values(steps).some((s) => s.status !== "pending");
  const missingDetail = Boolean(form.serviceId) && !(form.serviceName && form.namespace && form.port);
  const unmet = lookups.settings.filter((s) => s.level === "critical" && !s.met);
  const text = (key: "serviceName" | "namespace" | "port", label: string) => (
    <AppTextInput label={label} value={form[key]} disabled={busy} onChange={(e) => controller.edit({ [key]: e.currentTarget.value })} />
  );

  return (
    <SectionCard title="Deploy" accentColor={THEME_STATUS_COLOR.active} subtitle="Pick a repository and an environment, then press Deploy. Everything else is filled in for you.">
      <Stack gap={12}>
        {state.errorMessage && <NoticeAlert notice={{ ok: false, text: state.errorMessage }} onClose={() => controller.dismiss()} />}
        <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={12} verticalSpacing={12}>
          <AppSelect label="Repository" required searchable disabled={busy} emptyMessage="Connect a repository under Source control" data={lookups.repositories.map((r) => ({ value: r.repositoryId, label: `${r.owner}/${r.name}` }))} value={form.repositoryId || null} onChange={(v) => void controller.chooseRepository(token, v ?? "")} />
          <AppTextInput label="Branch" required disabled={busy} description={form.commitSha && `Commit ${form.commitSha.slice(0, 8)}`} value={form.branch} onChange={(e) => controller.edit({ branch: e.currentTarget.value, commitSha: "", serviceId: "" })} onBlur={() => { if (!form.commitSha) void controller.loadSource(token); }} />
          <AppSelect label="Service" required disabled={busy} emptyMessage="No Dockerfile found" data={state.services.map((s) => ({ value: serviceId(s), label: `${s.name} (${s.dockerfilePath})` }))} value={form.serviceId || null} onChange={(v) => controller.chooseService(v ?? "")} />
          <AppSelect label="Environment" required searchable disabled={busy} emptyMessage={environments.error || "No environments yet"} data={environmentOptions} value={form.environment || null} onChange={(v) => controller.edit({ environment: v ?? "", namespace: v ?? "" })} />
          <ClusterSelect disabled={busy} value={form.clusterId} onChange={(clusterId) => controller.edit({ clusterId })} />
        </SimpleGrid>
        <Box pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
          <Disclosure label="More options (name, port, rollout plan)" forceOpen={missingDetail}>
            <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={12} verticalSpacing={12}>
              <AppSelect label="Existing application (optional)" searchable clearable disabled={busy} data={lookups.apps.map((a) => ({ value: a.id, label: a.name }))} value={lookups.apps.find((a) => a.name === form.serviceName)?.id ?? null} onChange={(v) => void controller.chooseApplication(token, v ?? "")} />
              {text("serviceName", "Service name")}
              {text("namespace", "Namespace")}
              {text("port", "Port")}
              <AppSelect label="Rollout plan" clearable disabled={busy} description="Without a plan the platform default is used." data={lookups.plans.map((p) => ({ value: p.id, label: p.name }))} value={form.planId || null} onChange={(v) => controller.edit({ planId: v ?? "" })} />
            </SimpleGrid>
          </Disclosure>
        </Box>

        {unmet.map((s) => <Alert key={s.title} role="status" color={THEME_STATUS_COLOR.warn} title={s.title}>{s.fix}</Alert>)}
        {needsTrust && (
          <Alert role="status" color={THEME_STATUS_COLOR.warn} title="Repository is not approved for this service and environment">
            <Stack gap={UI_SPACE.sm} align="flex-start">
              <Text size="sm">{trust ? "An approval is waiting. The build is blocked until it is approved." : "Add it under Identity, Repository approvals (it needs the repository owner ID), then approve it."}</Text>
              {trust?.status === "PENDING_APPROVAL" && (
                <AppButton compact intent="secondary" confirmTitle="Approve repository" confirmMessage={`Let this repository deploy ${trust.serviceName} to ${trust.environment}?`} confirmLabel="Approve" onClick={() => void controller.approve(token, trust)}>Approve</AppButton>
              )}
            </Stack>
          </Alert>
        )}

        <Group
          justify="space-between"
          align="center"
          wrap="wrap"
          gap={8}
          pt={12}
          style={{ borderTop: "1px solid var(--border-subtle)" }}
        >
          <Box style={{ flex: 1, minWidth: 200 }}>
            {problems.length > 0 && (
              <Text size="xs" c="var(--text-secondary)" style={{ whiteSpace: "pre-line" }}>
                {problems.join(" · ")}
              </Text>
            )}
          </Box>
          <Group gap={8} wrap="nowrap">
            {(decision === "errors" || decision === "ceiling") && <AppButton intent="secondary" onClick={() => { watchStart.current = Date.now(); controller.resume(); }}>Resume watching</AppButton>}
            <AppButton loading={busy} disabled={!token || busy || problems.length > 0} onClick={() => void controller.deploy(token)}>Deploy</AppButton>
          </Group>
        </Group>

        <Stack gap={0} aria-live="polite">
          {started && (
            <StepTimeline steps={steps} />
          )}
        </Stack>
      </Stack>
    </SectionCard>
  );
}
