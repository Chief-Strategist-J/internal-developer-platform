"use client";

import React, { useEffect, useState } from "react";
import { ActionIcon, Alert, Badge, Box, Button, Code, Divider, Drawer, List, Flex, Group, Paper, Progress, ScrollArea, Select, Accordion, Stack, Tabs, Text, Title, Tooltip, UnstyledButton } from "@mantine/core";
import { useHotkeys } from "@mantine/hooks";
import { IconBulb, IconChevronLeft, IconChevronRight, IconPlayerPause, IconPlayerPlay } from "@tabler/icons-react";
import { FlowNode, FlowStep, SettingSpec } from "../types/flow.types";
import { FlowDiagram } from "./flow-diagram";
import { FeatureDocs } from "./feature-docs";
import { DocDiagram, diagramsIn } from "../utils.diagrams";

export interface FeaturePageProps {
  featureId: string;
  crumb: string;
  title: string;
  subtitle: string;
  badges?: React.ReactNode;
  nodes: readonly FlowNode[];
  steps: readonly FlowStep[];
  specs: readonly SettingSpec[];
  settingValue?: (key: string) => string;
  settings: React.ReactNode;
  status: React.ReactNode;
  nodeData: (node: FlowNode) => React.ReactNode;
  extraTabs?: ReadonlyArray<{ id: string; label: string; content: React.ReactNode }>;
  tab: string;
  onTab: (tab: string) => void;
  notice?: { ok: boolean; text: string } | null;
}

export function FeaturePage(p: FeaturePageProps) {
  const [index, setIndex] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [diagrams, setDiagrams] = useState<readonly DocDiagram[]>([]);
  const [view, setView] = useState("overview");
  const doc = view === "overview" ? undefined : diagrams[Number(view)];
  const nodes = doc?.nodes ?? p.nodes;
  const steps = doc?.steps ?? p.steps;
  const count = steps.length;
  const [picked, setPicked] = useState<FlowNode | null>(null);
  const step = steps[index] ?? steps[0]!;
  const open = (next: string) => { setPlaying(false); setIndex(0); setView(next); };

  useEffect(() => {
    let alive = true;
    setDiagrams([]);
    open("overview");
    void fetch(`/feature-docs?feature=${p.featureId}&doc=diagrams`).then(async (r) => { const found = r.ok ? diagramsIn(await r.text()) : []; if (alive) setDiagrams(found); });
    return () => { alive = false; };
  }, [p.featureId]);
  const show = (n: number) => { setPlaying(false); setIndex((n + count) % count); };
  useHotkeys([["ArrowRight", () => show(index + 1)], ["ArrowLeft", () => show(index - 1)]]);

  useEffect(() => {
    if (!playing) return;
    const timer = setInterval(() => setIndex((i) => (i + 1) % count), 3000);
    return () => clearInterval(timer);
  }, [playing, count]);

  return (
    <Stack gap="sm">
      <Group justify="space-between" wrap="nowrap" align="flex-end">
        <Box miw={0}>
          <Text size="xs" c="dimmed">{p.crumb}</Text>
          <Title order={2}>{p.title}</Title>
          <Text size="sm" c="dimmed">{p.subtitle}</Text>
        </Box>
        {p.badges}
      </Group>
      {p.notice && <Alert role="status" py={6} color={p.notice.ok ? "green" : "red"}>{p.notice.text}</Alert>}
      <Tabs value={p.tab} onChange={(v) => v && p.onTab(v)} keepMounted={false}>
        <Tabs.List mb="sm">
          <Tabs.Tab value="status">Current status</Tabs.Tab>
          <Tabs.Tab value="flow">How it works</Tabs.Tab>
          {p.extraTabs?.map((t) => <Tabs.Tab key={t.id} value={t.id}>{t.label}</Tabs.Tab>)}
          <Tabs.Tab value="settings" rightSection={<Badge size="xs" variant="light" color="gray">{p.specs.length}</Badge>}>Settings</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="status">{p.status}</Tabs.Panel>
        <Tabs.Panel value="flow">
          <Select
            mb="sm" maw={520} size="xs" aria-label="Choose what to walk through" allowDeselect={false} value={view} onChange={(v) => v && open(v)}
            data={[{ value: "overview", label: "Overview: the whole flow" }, ...diagrams.map((d, i) => ({ value: String(i), label: `${i + 1}. ${d.title} (${d.steps.length} steps)` }))]}
          />
          <Flex direction={{ base: "column", md: "row" }} gap="sm">
            <Paper flex={1} miw={0} p={0} style={{ display: "flex", flexDirection: "column", overflow: "hidden" }}>
              {step.metrics && (
                <Group gap="lg" px="md" py="xs">
                  {step.metrics.map((m) => (
                    <Group key={m.label} gap={6}>
                      <Text size="xs" c="dimmed">{m.label}</Text>
                      <Text size="sm" fw={700} {...(m.tone ? { c: `${m.tone}.7` } : {})}>{m.value}</Text>
                    </Group>
                  ))}
                  <Text size="xs" c="dimmed" ml="auto">example values</Text>
                </Group>
              )}
              {step.metrics && <Divider />}
              <Text size="xs" c="dimmed" px="md" pt={6}>{doc ? "Click any box to see everything it takes part in." : "Click any box to see its real data."}</Text>
              <Box h="max(300px, calc(100vh - 330px))">
                <FlowDiagram key={view} nodes={nodes} step={step} pannable={Boolean(doc)} playing onSelect={(node) => { setPlaying(false); setPicked(node); }} />
              </Box>
              <Divider />
              <Group gap="xs" p="xs" wrap="nowrap">
                <Tooltip label={playing ? "Pause" : "Play all steps"}>
                  <ActionIcon aria-label={playing ? "Pause" : "Play"} size="md" onClick={() => setPlaying(!playing)}>
                    {playing ? <IconPlayerPause size={15} /> : <IconPlayerPlay size={15} />}
                  </ActionIcon>
                </Tooltip>
                <ScrollArea flex={1} type="auto" scrollbarSize={4}>
                  <Group gap={4} wrap="nowrap">
                    {steps.map((s, n) => (
                      <UnstyledButton key={s.name} onClick={() => show(n)} aria-current={n === index ? "step" : undefined} flex="1 0 auto" px={4}>
                        <Progress size={4} value={n <= index ? 100 : 0} mb={4} />
                        <Text size="xs" ta="center" fw={n === index ? 700 : 400} {...(n === index ? {} : { c: "dimmed" })}>{s.name}</Text>
                      </UnstyledButton>
                    ))}
                  </Group>
                </ScrollArea>
              </Group>
            </Paper>

            <Paper w={{ base: "100%", md: 340 }} mah={{ md: "max(380px, calc(100vh - 250px))" }} style={{ overflowY: "auto" }}>
              <Stack gap="sm" h="100%">
                <Group justify="space-between">
                  <Text size="xs" c="dimmed">Step {index + 1} of {count}</Text>
                  <Group gap={4}>
                    <ActionIcon variant="default" size="sm" aria-label="Previous step" disabled={index === 0} onClick={() => show(index - 1)}><IconChevronLeft size={14} /></ActionIcon>
                    <ActionIcon variant="default" size="sm" aria-label="Next step" onClick={() => show(index + 1)}><IconChevronRight size={14} /></ActionIcon>
                  </Group>
                </Group>
                <Title order={4}>{step.title}</Title>
                <Text size="sm" lh={1.55}>{step.body}</Text>
                {Boolean(step.details?.length) && (
                  <>
                    <Divider label="What happens inside" labelPosition="left" />
                    <List type="ordered" size="xs" spacing={6}>
                      {step.details!.map((d) => <List.Item key={d}>{d}</List.Item>)}
                    </List>
                  </>
                )}
                {step.keyIdea && <Alert color="grape" p="xs" icon={<IconBulb size={16} />}>{step.keyIdea}</Alert>}
                {step.settings.length > 0 && (
                  <>
                    <Divider label="Controlled by" labelPosition="left" />
                    <Stack gap={4}>
                      {step.settings.map((key) => {
                        const spec = p.specs.find((s) => s.key === key);
                        return (
                          <Group key={key} justify="space-between" wrap="nowrap" gap="xs">
                            <Text size="xs" c="dimmed">{spec?.label ?? key}</Text>
                            <Code>{(p.settingValue?.(key) ?? spec?.fallback) || "not set"}</Code>
                          </Group>
                        );
                      })}
                    </Stack>
                    <Button variant="subtle" size="compact-xs" w="fit-content" onClick={() => p.onTab("settings")}>Edit in settings →</Button>
                  </>
                )}
                {step.api && <Code fz="xs" w="fit-content">{step.api}</Code>}
                <Button fullWidth mt="auto" onClick={() => show(index + 1)}>{index + 1 === count ? "Start again" : `Next: ${doc ? `step ${index + 2}` : steps[index + 1]?.name}`}</Button>
              </Stack>
            </Paper>
          </Flex>
          <Accordion mt="sm" variant="contained">
            <Accordion.Item value="docs">
              <Accordion.Control><Text size="sm">Written details: what can go wrong, design decisions, business rules</Text></Accordion.Control>
              <Accordion.Panel><FeatureDocs feature={p.featureId} /></Accordion.Panel>
            </Accordion.Item>
          </Accordion>
        </Tabs.Panel>
        {p.extraTabs?.map((t) => <Tabs.Panel key={t.id} value={t.id}><Paper maw={1000}>{t.content}</Paper></Tabs.Panel>)}
        <Tabs.Panel value="settings"><Box maw={820}>{p.settings}</Box></Tabs.Panel>
      </Tabs>
      <Drawer opened={Boolean(picked)} onClose={() => setPicked(null)} position="right" size="xl" title={<Text fw={700}>{picked?.label}</Text>}>
        {picked && !doc && p.nodeData(picked)}
        {picked && doc && (
          <List size="sm" spacing="xs" listStyleType="none">
            {doc.steps.map((s, n) => picked.id in s.tones && (
              <List.Item key={s.name}><Button variant="subtle" size="compact-sm" h="auto" styles={{ label: { whiteSpace: "normal", textAlign: "left" } }} onClick={() => { show(n); setPicked(null); }}>Step {n + 1}: {s.title}</Button></List.Item>
            ))}
          </List>
        )}
      </Drawer>
    </Stack>
  );
}
