"use client";

import React from "react";
import { Badge, Box, Group, Stack, Tabs, Text, Title } from "@mantine/core";
import { SettingSpec } from "../types/flow.types";
import { guideFor, HowTo } from "./how-to";
import { NoticeAlert } from "./problem-alert";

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
  flowVisible?: boolean;
}

export function FeaturePage(p: FeaturePageProps) {
  const tasks = guideFor(p.featureId);
  const defaultTab = p.console ? "console" : "settings";
  const activeTab = p.tab === "status" ? defaultTab : p.tab;
  const showFlow = p.flowVisible ?? true;
  const flowViews = [
    ...(p.console ? [{ id: "console", content: p.console }] : []),
    { id: "status", content: p.status },
    ...(p.extraTabs ?? [])
  ];

  return (
    <Tabs value={activeTab} onChange={(v) => v && p.onTab(v)} keepMounted={false}>
      <Stack gap={12}>
        <Box
          component="header"
          pt={2}
          pb={0}
          data-testid="feature-header-card"
          className="portal-header-card"
          style={{ borderBottom: "1px solid var(--border-subtle)" }}
        >
          <Group justify="space-between" wrap="nowrap" align="flex-start" gap={8}>
            <Box miw={0} style={{ flex: 1 }}>
              <Text fz={11} fw={500} tt="uppercase" lts="0.06em" c="dimmed" lh="16px" truncate title={p.crumb}>
                {p.crumb}
              </Text>
              <Title
                order={1}
                size="h2"
                fw={600}
                lh="28px"
                style={{
                  fontFamily: "var(--font-display)",
                  letterSpacing: "-0.025em",
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  whiteSpace: "nowrap"
                }}
                title={p.title}
              >
                {p.title}
              </Title>
              <Text size="sm" c="dimmed" lh="20px" truncate title={p.subtitle}>
                {p.subtitle}
              </Text>
            </Box>
            {p.badges && (
              <Group gap={8} wrap="wrap" justify="flex-end" style={{ flexShrink: 0 }} pt={2}>
                {p.badges}
              </Group>
            )}
          </Group>
          <Tabs.List mt={10} className="portal-tabs-list">
            {p.console && <Tabs.Tab value="console">{p.consoleLabel ?? "Console"}</Tabs.Tab>}
            <Tabs.Tab value="settings" rightSection={<Badge size="xs" variant="light" color="gray" className="tabular-nums">{p.specs.length}</Badge>}>Settings</Tabs.Tab>
            {p.history && <Tabs.Tab value="history">History</Tabs.Tab>}
            {showFlow && <Tabs.Tab value="flow">Create &amp; Run</Tabs.Tab>}
            {p.extraTabs?.map((t) => <Tabs.Tab key={t.id} value={t.id}>{t.label}</Tabs.Tab>)}
          </Tabs.List>
        </Box>

        {p.status}

        {p.notice && <NoticeAlert notice={p.notice} role="status" />}

        {p.console && <Tabs.Panel value="console">{p.console}</Tabs.Panel>}
        <Tabs.Panel value="settings">{p.settings}</Tabs.Panel>
        {p.history && <Tabs.Panel value="history">{p.history}</Tabs.Panel>}
        {showFlow && (
          <Tabs.Panel value="flow">
            <HowTo key={p.featureId} tasks={tasks} token={p.token} onSignIn={p.onSignIn} views={flowViews} />
          </Tabs.Panel>
        )}
        {p.extraTabs?.map((t) => <Tabs.Panel key={t.id} value={t.id}>{t.content}</Tabs.Panel>)}
      </Stack>
    </Tabs>
  );
}
