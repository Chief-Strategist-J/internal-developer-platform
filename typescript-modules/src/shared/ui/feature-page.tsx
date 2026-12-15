"use client";

import React from "react";
import { Alert, Badge, Box, Group, Stack, Tabs, Text, Title } from "@mantine/core";
import { SettingSpec } from "../types/flow.types";
import { guideFor, HowTo } from "./how-to";

export interface FeaturePageProps {
  featureId: string;
  crumb: string;
  title: string;
  subtitle: string;
  badges?: React.ReactNode;
  specs: readonly SettingSpec[];
  settings: React.ReactNode;
  status: React.ReactNode;
  history?: React.ReactNode;
  extraTabs?: ReadonlyArray<{ id: string; label: string; content: React.ReactNode }>;
  tab: string;
  onTab: (tab: string) => void;
  notice?: { ok: boolean; text: string } | null;
  token?: string;
}

export function FeaturePage(p: FeaturePageProps) {
  const tasks = guideFor(p.featureId);

  return (
    <Stack gap="sm">
      <Group justify="space-between" wrap="wrap" align="flex-start" pb="xs" style={{ borderBottom: "1px solid var(--border-subtle)" }}>
        <Box miw={0} style={{ flex: "1 1 240px" }}>
          <Text size="xs" c="dimmed">{p.crumb}</Text>
          <Title order={2}>{p.title}</Title>
          <Text size="sm" c="dimmed">{p.subtitle}</Text>
        </Box>
        {p.badges}
      </Group>
      {p.notice && <Alert role="status" py={6} color={p.notice.ok ? "green" : "red"}>{p.notice.text}</Alert>}
      <Tabs value={p.tab} onChange={(v) => v && p.onTab(v)} keepMounted={false}>
        <Tabs.List mb="sm" style={{ overflowX: "auto", flexWrap: "nowrap" }}>
          <Tabs.Tab value="flow">How it works</Tabs.Tab>
          {p.history && <Tabs.Tab value="history">History</Tabs.Tab>}
          <Tabs.Tab value="status">Current status</Tabs.Tab>
          {p.extraTabs?.map((t) => <Tabs.Tab key={t.id} value={t.id}>{t.label}</Tabs.Tab>)}
          <Tabs.Tab value="settings" rightSection={<Badge size="xs" variant="light" color="gray">{p.specs.length}</Badge>}>Settings</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="flow"><HowTo key={p.featureId} tasks={tasks} token={p.token} views={[{ id: "status", content: p.status }, ...(p.extraTabs ?? [])]} /></Tabs.Panel>
        {p.history && <Tabs.Panel value="history">{p.history}</Tabs.Panel>}
        <Tabs.Panel value="status">{p.status}</Tabs.Panel>
        {p.extraTabs?.map((t) => <Tabs.Panel key={t.id} value={t.id}>{t.content}</Tabs.Panel>)}
        <Tabs.Panel value="settings">{p.settings}</Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
