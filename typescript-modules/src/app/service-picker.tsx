"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Alert, Badge, Box, Divider, Group, List, Paper, SimpleGrid, Stack, Table, Text, ThemeIcon } from "@mantine/core";
import {
  SEARCH_DEBOUNCE_MS, SERVICE_KIND_LABELS, dockerfileDetailEntries, filterServices, isComposeProblem, serviceCountNote, serviceKey,
  serviceSummaryLines, sourceFieldsFromService, type Source
} from "../features/deployment-orchestrator/models/deployment-orchestrator.model";
import { OrchestratorSectionCard } from "../features/deployment-orchestrator/ui/orchestrator-panel";
import { SourceControlHttpAdapter, type DockerfileInspection, type RepositoryService } from "../features/source-control-integration/index";
import { IconAlertTriangle, IconBrandDocker, IconCircle, IconCircleCheckFilled } from "@tabler/icons-react";
import { DEPLOYMENT_HINTS, DEPLOYMENT_SEARCH_NOTICE } from "../features/deployment-orchestrator/models/deployment-orchestrator.descriptions";
import { THEME_STATUS_COLOR, UI_SPACE } from "../shared/theme/theme";
import { InfoHint, LabelWithHint } from "../shared/ui/info-hint";
import { AppTextInput } from "../shared/ui/inputs";
import { Disclosure } from "../shared/ui/disclosure";

const FULL_ROW = { gridColumn: "1 / -1" } as const;
const SUMMARY_LABEL_WIDTH = 72;
const SELECTED_BORDER_OUTLINE = "1px solid var(--color-primary)";
const CARD_TRANSITION = "border-color 150ms var(--ease-ui), background-color 150ms var(--ease-ui)";

export function ServicePicker({ token, value, onChange }: { token: string; value: Source; onChange: (next: Source) => void }) {
  const api = useMemo(() => new SourceControlHttpAdapter(""), []);
  const [services, setServices] = useState<readonly RepositoryService[]>([]);
  const [remote, setRemote] = useState<readonly RepositoryService[] | null>(null);
  const [hasMore, setHasMore] = useState(false);
  const [partial, setPartial] = useState(false);
  const [warnings, setWarnings] = useState<readonly string[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [selectedKey, setSelectedKey] = useState("");
  const [inspection, setInspection] = useState<DockerfileInspection | null>(null);
  const [inspecting, setInspecting] = useState(false);
  const [inspectError, setInspectError] = useState("");
  const valueRef = useRef(value);
  valueRef.current = value;
  const latest = useRef(0);

  const choose = async (s: RepositoryService, ticket: number) => {
    const base = valueRef.current;
    setSelectedKey(serviceKey(s));
    setInspection(null);
    setInspectError("");
    onChange({ ...base, ...sourceFieldsFromService(s) });
    if (!s.dockerfilePath) {
      setInspecting(false);
      return;
    }
    setInspecting(true);
    const res = await api.inspectDockerfile(token, base.repositoryId, base.commitSha, s.dockerfilePath);
    if (ticket !== latest.current) return;
    setInspecting(false);
    if (!res.success) {
      setInspectError(res.error.message);
      return;
    }
    setInspection(res.data ?? null);
    onChange({ ...valueRef.current, detectedPorts: s.ports.length ? s.ports : res.data?.exposedPorts ?? [] });
  };

  useEffect(() => {
    const ticket = ++latest.current;
    setServices([]);
    setRemote(null);
    setHasMore(false);
    setLoaded(false);
    setPartial(false);
    setWarnings([]);
    setError("");
    setQuery("");
    setSelectedKey("");
    setInspection(null);
    setInspecting(false);
    setInspectError("");
    if (!token || !value.repositoryId || !value.commitSha) return;
    const ctl = new AbortController();
    void (async () => {
      const res = await api.services(token, value.repositoryId, value.commitSha, "", ctl.signal);
      if (ticket !== latest.current) return;
      if (!res.success) {
        setError(res.error.message);
        return;
      }
      setServices(res.data.items);
      setHasMore(res.data.hasMore);
      setPartial(res.data.partial);
      setWarnings(res.data.warnings);
      setLoaded(true);
      const buildable = res.data.items.filter((s) => s.buildable);
      if (buildable.length === 1) await choose(buildable[0]!, ticket);
    })();
    return () => ctl.abort();
    // choose reads the latest value through valueRef, so only the commit identity re-triggers loading
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api, token, value.repositoryId, value.commitSha]);

  useEffect(() => {
    if (!hasMore || !query.trim()) {
      setRemote(null);
      return;
    }
    const ctl = new AbortController();
    const timer = setTimeout(() => {
      void api.services(token, valueRef.current.repositoryId, valueRef.current.commitSha, query.trim(), ctl.signal).then((res) => {
        if (res.success) setRemote(res.data.items);
      });
    }, SEARCH_DEBOUNCE_MS);
    return () => {
      clearTimeout(timer);
      ctl.abort();
    };
  }, [api, token, hasMore, query]);

  if (!value.commitSha) return null;
  const problems = services.filter(isComposeProblem);
  const deployable = services.filter((s) => !isComposeProblem(s));
  const visible = (remote ?? filterServices(services, query)).filter((s) => !isComposeProblem(s));
  const countNote = serviceCountNote(deployable.length);

  return (
    <>
      {error && <Alert color={THEME_STATUS_COLOR.danger} role="alert" icon={<IconAlertTriangle size={16} aria-hidden="true" />} style={FULL_ROW}>{error}</Alert>}
      {problems.map((p) => (
        <Alert key={serviceKey(p)} color={THEME_STATUS_COLOR.pending} role="status" icon={<IconAlertTriangle size={16} aria-hidden="true" />} style={FULL_ROW}>Warning - Compose file {p.name}: {p.warnings.join("; ")}. Its services cannot be deployed.</Alert>
      ))}
      {loaded && partial && (
        <Alert color={THEME_STATUS_COLOR.pending} role="status" icon={<IconAlertTriangle size={16} aria-hidden="true" />} title={DEPLOYMENT_SEARCH_NOTICE.title} style={FULL_ROW}>
          <Text size="sm">{DEPLOYMENT_SEARCH_NOTICE.detail}</Text>
          {warnings.length > 0 && <List size="sm" mt={4}>{warnings.map((w) => <List.Item key={w}>{w}</List.Item>)}</List>}
        </Alert>
      )}
      {loaded && !partial && deployable.length === 0 && (
        <Alert color={THEME_STATUS_COLOR.pending} role="status" icon={<IconAlertTriangle size={16} aria-hidden="true" />} style={FULL_ROW}>No Dockerfile or Compose service was found at this commit. Choose another commit or branch.</Alert>
      )}
      {deployable.length > 0 && (
        <Stack gap={UI_SPACE.sm} style={FULL_ROW}>
          <AppTextInput
            isSearch
            clearable
            label={<LabelWithHint label="Search services" hint={DEPLOYMENT_HINTS.services} />}
            description="Filter the services found in this commit by name, path or image."
            placeholder="Type a name, folder or image, for example demo-service"
            value={query}
            onChange={(e) => setQuery(e.currentTarget.value)}
          />
          {countNote && <Text size="xs" c="dimmed" role="status">{countNote}</Text>}
          {visible.length === 0 && <Text size="sm" c="dimmed" role="status">No services match your search.</Text>}
          <SimpleGrid cols={{ base: 1, md: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg} role="radiogroup" aria-label="Services found in this commit">
            {visible.map((s) => {
              const key = serviceKey(s);
              const selected = key === selectedKey;
              const variant = s.dockerfilePath && visible.filter((o) => o.name === s.name).length > 1 ? s.dockerfilePath.split("/").pop() : "";
              return (
                <Paper
                  key={key}
                  withBorder
                  radius="lg"
                  p={UI_SPACE.lg}
                  component="button"
                  type="button"
                  role="radio"
                  aria-checked={selected}
                  disabled={!s.buildable}
                  onClick={() => void choose(s, ++latest.current)}
                  bg={selected ? "var(--bg-surface-elevated)" : "var(--bg-surface)"}
                  style={{
                    textAlign: "left",
                    width: "100%",
                    cursor: s.buildable ? "pointer" : "not-allowed",
                    borderColor: selected ? "var(--color-primary)" : "var(--border-subtle)",
                    outline: selected ? SELECTED_BORDER_OUTLINE : undefined,
                    transition: CARD_TRANSITION,
                    opacity: s.buildable ? 1 : 0.6
                  }}
                >
                  <Stack gap={UI_SPACE.sm}>
                    <Group justify="space-between" wrap="nowrap" align="flex-start">
                      <Group gap={UI_SPACE.sm} wrap="nowrap" miw={0}>
                        <ThemeIcon variant="light" color={selected ? THEME_STATUS_COLOR.active : THEME_STATUS_COLOR.neutral} size="lg" radius="md">
                          <IconBrandDocker size={18} aria-hidden="true" />
                        </ThemeIcon>
                        <Stack gap={0} miw={0}>
                          <Text fw={600} size="sm" truncate>{s.name}</Text>
                          {variant && <Text size="xs" c="dimmed" truncate>{variant}</Text>}
                        </Stack>
                      </Group>
                      {selected
                        ? <IconCircleCheckFilled size={20} color="var(--color-primary)" aria-label="Selected" style={{ flexShrink: 0 }} />
                        : <IconCircle size={20} color="var(--text-muted)" aria-hidden="true" style={{ flexShrink: 0 }} />}
                    </Group>
                    <Group gap={UI_SPACE.sm}>
                      <Badge size="xs" variant="light" color={selected ? THEME_STATUS_COLOR.active : THEME_STATUS_COLOR.neutral}>{SERVICE_KIND_LABELS[s.kind]}</Badge>
                      {!s.buildable && <Badge size="xs" variant="light" color={THEME_STATUS_COLOR.neutral}>Not buildable</Badge>}
                    </Group>
                    <Divider color="var(--border-subtle)" />
                    <Stack gap={4}>
                      {serviceSummaryLines(s).map(([label, text]) => (
                        <Group key={label} gap={UI_SPACE.sm} wrap="nowrap" align="flex-start">
                          <Text size="xs" c="dimmed" w={SUMMARY_LABEL_WIDTH} style={{ flexShrink: 0 }}>{label}</Text>
                          <Text size="xs" ff="monospace" c={label === "Warnings" ? THEME_STATUS_COLOR.warn : undefined} style={{ overflowWrap: "anywhere", minWidth: 0 }}>{label === "Warnings" ? `Warning - ${text}` : text}</Text>
                        </Group>
                      ))}
                    </Stack>
                  </Stack>
                </Paper>
              );
            })}
          </SimpleGrid>
        </Stack>
      )}
      {value.dockerfilePath && (inspecting || inspectError || inspection) && (
        <Box style={FULL_ROW} aria-busy={inspecting}>
          <OrchestratorSectionCard
            title="Dockerfile details"
            icon={<IconBrandDocker size={14} aria-hidden="true" />}
            badge={<InfoHint subject="Dockerfile details" text={DEPLOYMENT_HINTS.dockerfile} />}
            paddedBody={Boolean(inspecting || inspectError)}
          >
            {inspecting && <Text size="sm" c="dimmed" role="status">Reading Dockerfile details...</Text>}
            {inspectError && <Alert color={THEME_STATUS_COLOR.danger} role="alert" icon={<IconAlertTriangle size={16} aria-hidden="true" />}>{inspectError}</Alert>}
            {inspection && (
              <Disclosure label="Show Dockerfile details">
              <Stack gap={0}>
                <Table.ScrollContainer minWidth={360}>
                  <Table>
                    <Table.Thead>
                      <Table.Tr>
                        <Table.Th w="32%">Property</Table.Th>
                        <Table.Th>Value</Table.Th>
                      </Table.Tr>
                    </Table.Thead>
                    <Table.Tbody>
                      {dockerfileDetailEntries(inspection).map(([label, text]) => (
                        <Table.Tr key={label}>
                          <Table.Td c="dimmed" fw={500}>{label}</Table.Td>
                          <Table.Td ff="monospace" fw={500} className="tabular-nums" style={{ overflowWrap: "anywhere" }}>{text}</Table.Td>
                        </Table.Tr>
                      ))}
                    </Table.Tbody>
                  </Table>
                </Table.ScrollContainer>
                {inspection.truncated && (
                  <Text size="xs" c="dimmed" px={UI_SPACE.lg} py={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }} role="note">
                    Note: this Dockerfile was too large to read completely, so the details above may be incomplete.
                  </Text>
                )}
              </Stack>
              </Disclosure>
            )}
          </OrchestratorSectionCard>
        </Box>
      )}
    </>
  );
}
