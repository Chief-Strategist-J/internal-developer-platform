"use client";

import React, { useEffect, useMemo, useRef, useState } from "react";
import { Alert, Badge, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import {
  SEARCH_DEBOUNCE_MS, SERVICE_KIND_LABELS, dockerfileDetailEntries, filterServices, isComposeProblem, serviceCountNote, serviceKey,
  serviceSummaryLines, sourceFieldsFromService, type Source
} from "../features/deployment-orchestrator/models/deployment-orchestrator.model";
import { SourceControlHttpAdapter, type DockerfileInspection, type RepositoryService } from "../features/source-control-integration/index";
import { IconAlertTriangle } from "@tabler/icons-react";
import { DEPLOYMENT_HINTS, DEPLOYMENT_SEARCH_NOTICE } from "../features/deployment-orchestrator/models/deployment-orchestrator.descriptions";
import { InfoHint, LabelWithHint } from "../shared/ui/info-hint";
import { AppTextInput } from "../shared/ui/inputs";

const FULL_ROW = { gridColumn: "1 / -1" } as const;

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
      {error && <Alert p={8} color="red" role="alert" style={FULL_ROW}>{error}</Alert>}
      {problems.map((p) => (
        <Alert key={serviceKey(p)} p={8} color="yellow" role="status" style={FULL_ROW}>Warning - Compose file {p.name}: {p.warnings.join("; ")}. Its services cannot be deployed.</Alert>
      ))}
      {loaded && partial && (
        <Alert p={8} color="yellow" role="status" icon={<IconAlertTriangle size={16} aria-hidden />} title={DEPLOYMENT_SEARCH_NOTICE.title} style={FULL_ROW}>
          <Text size="sm">{DEPLOYMENT_SEARCH_NOTICE.detail}</Text>
          {warnings.length > 0 && <ul style={{ margin: 0, paddingInlineStart: 20 }}>{warnings.map((w) => <li key={w}><Text size="sm" span>{w}</Text></li>)}</ul>}
        </Alert>
      )}
      {loaded && !partial && deployable.length === 0 && (
        <Alert p={8} color="yellow" role="status" style={FULL_ROW}>No Dockerfile or Compose service was found at this commit. Choose another commit or branch.</Alert>
      )}
      {deployable.length > 0 && (
        <Stack gap={8} style={FULL_ROW}>
          <AppTextInput
            clearable
            label={<LabelWithHint label="Search services" hint={DEPLOYMENT_HINTS.services} />}
            description="Filter the services found in this commit by name, path or image."
            value={query}
            onChange={(e) => setQuery(e.currentTarget.value)}
          />
          {countNote && <Text size="sm" role="status">{countNote}</Text>}
          {visible.length === 0 && <Text size="sm" role="status">No services match your search.</Text>}
          <Stack gap={8} role="radiogroup" aria-label="Services found in this commit">
            {visible.map((s) => {
              const key = serviceKey(s);
              const selected = key === selectedKey;
              return (
                <Paper
                  key={key}
                  withBorder
                  p={8}
                  component="button"
                  type="button"
                  role="radio"
                  aria-checked={selected}
                  disabled={!s.buildable}
                  onClick={() => void choose(s, ++latest.current)}
                  style={{ textAlign: "left", width: "100%", cursor: s.buildable ? "pointer" : "not-allowed", borderWidth: selected ? 2 : 1 }}
                >
                  <Group gap={8} wrap="wrap">
                    <Text fw={600} size="sm">{s.name}</Text>
                    <Badge size="xs" variant="light">{SERVICE_KIND_LABELS[s.kind]}</Badge>
                    {selected && <Badge size="xs" variant="filled">Selected</Badge>}
                    {!s.buildable && <Badge size="xs" variant="light" color="gray">Not buildable</Badge>}
                  </Group>
                  {serviceSummaryLines(s).map(([label, text]) => (
                    <Text key={label} size="xs"><Text span c="dimmed">{label}: </Text>{label === "Warnings" ? `Warning - ${text}` : text}</Text>
                  ))}
                </Paper>
              );
            })}
          </Stack>
        </Stack>
      )}
      {value.dockerfilePath && (inspecting || inspectError || inspection) && (
        <Paper withBorder p={8} component="section" aria-label="Dockerfile details" aria-busy={inspecting} style={FULL_ROW}>
          <Stack gap={8}>
            <Group gap={4} wrap="nowrap"><Text fw={600} size="sm">Dockerfile details</Text><InfoHint subject="Dockerfile details" text={DEPLOYMENT_HINTS.dockerfile} /></Group>
            {inspecting && <Text size="sm" c="dimmed" role="status">Reading Dockerfile details...</Text>}
            {inspectError && <Alert p={8} color="red" role="alert">{inspectError}</Alert>}
            {inspection && (
              <>
                <SimpleGrid component="dl" m={0} cols={{ base: 1, sm: 2, lg: 3 }} spacing={8} verticalSpacing={8}>
                  {dockerfileDetailEntries(inspection).map(([label, text]) => (
                    <Stack key={label} gap={0}>
                      <Text component="dt" size="xs" c="dimmed">{label}</Text>
                      <Text component="dd" m={0} size="sm" style={{ overflowWrap: "anywhere" }}>{text}</Text>
                    </Stack>
                  ))}
                </SimpleGrid>
                {inspection.truncated && <Text size="sm" role="note">Note: this Dockerfile was too large to read completely, so the details above may be incomplete.</Text>}
              </>
            )}
          </Stack>
        </Paper>
      )}
    </>
  );
}
