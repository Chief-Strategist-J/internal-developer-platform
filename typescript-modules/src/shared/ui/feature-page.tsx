"use client";

import React from "react";
import { Alert, Badge, Box, Group, Paper, Stack, Tabs, Text, Title } from "@mantine/core";
import { SettingSpec } from "../types/flow.types";
import { guideFor, HowTo } from "./how-to";

export interface FeaturePageProps {
  featureId: string;
  crumb: string;
  title: string;
  subtitle: string;
  badges?: React.ReactNode;
  specs: readonly SettingSpec[];
  console?: React.ReactNode;
  consoleLabel?: string;
  settings: React.ReactNode;
  status: React.ReactNode;
  history?: React.ReactNode;
  extraTabs?: ReadonlyArray<{ id: string; label: string; content: React.ReactNode }>;
  tab: string;
  onTab: (tab: string) => void;
  notice?: { ok: boolean; text: string } | null;
  token?: string;
  onSignIn?: () => void;
}

export function FeaturePage(p: FeaturePageProps) {
  const tasks = guideFor(p.featureId);
  const defaultTab = p.console ? "console" : "settings";
  const activeTab = p.tab === "status" ? defaultTab : p.tab;
  const flowViews = [
    ...(p.console ? [{ id: "console", content: p.console }] : []),
    { id: "status", content: p.status },
    ...(p.extraTabs ?? [])
  ];

  return (
    <Tabs value={activeTab} onChange={(v) => v && p.onTab(v)} keepMounted={false}>
      <Stack gap={16}>
        <Paper bg="var(--bg-surface)" p={16} pb={8}>
          <Group justify="space-between" wrap="wrap" align="center" gap={8}>
            <Box miw={0} style={{ flex: "1 1 240px" }}>
              <Text fz={12} fw={500} tt="uppercase" lts="0.06em" c="dimmed">{p.crumb}</Text>
              <Title order={2} fw={500}>{p.title}</Title>
              <Text size="sm" c="dimmed">{p.subtitle}</Text>
            </Box>
            {p.badges && (
              <Group gap={8} wrap="wrap" justify="flex-end">
                {p.badges}
              </Group>
            )}
          </Group>
          <Tabs.List mt={16} style={{ overflowX: "auto", flexWrap: "nowrap", borderBottom: "none" }}>
            {p.console && <Tabs.Tab value="console">{p.consoleLabel ?? "Console"}</Tabs.Tab>}
            <Tabs.Tab value="settings" rightSection={<Badge size="xs" variant="light" color="gray" className="tabular-nums">{p.specs.length}</Badge>}>Settings</Tabs.Tab>
            {p.history && <Tabs.Tab value="history">History</Tabs.Tab>}
            <Tabs.Tab value="flow">Create &amp; Run</Tabs.Tab>
            {p.extraTabs?.map((t) => <Tabs.Tab key={t.id} value={t.id}>{t.label}</Tabs.Tab>)}
          </Tabs.List>
        </Paper>

        {p.status}

        {p.notice && (
          <Alert role="status" p={8} color={p.notice.ok ? "green" : "red"}>
            {p.notice.text}
          </Alert>
        )}

        {p.console && <Tabs.Panel value="console">{p.console}</Tabs.Panel>}
        <Tabs.Panel value="settings">{p.settings}</Tabs.Panel>
        {p.history && <Tabs.Panel value="history">{p.history}</Tabs.Panel>}
        <Tabs.Panel value="flow">
          <HowTo key={p.featureId} tasks={tasks} token={p.token} onSignIn={p.onSignIn} views={flowViews} />
        </Tabs.Panel>
        {p.extraTabs?.map((t) => <Tabs.Panel key={t.id} value={t.id}>{t.content}</Tabs.Panel>)}
      </Stack>
    </Tabs>
  );
}
