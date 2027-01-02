"use client";

import React, { useState } from "react";
import { Affix, Badge, Box, Group, Paper, Stack, Tabs, Text, Title } from "@mantine/core";
import { UI_SPACE } from "../theme/theme";
import { SettingSpec } from "../types/flow.types";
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
  overview?: React.ReactNode;
}

export function FeaturePage(p: FeaturePageProps) {
  const defaultTab = p.console ? "console" : "settings";
  const activeTab = p.tab === "status" || p.tab === "flow" ? defaultTab : p.tab;
  const [closed, setClosed] = useState<FeaturePageProps["notice"]>(null);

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
            {p.overview && <Tabs.Tab value="overview">Overview</Tabs.Tab>}
            {p.console && <Tabs.Tab value="console">{p.consoleLabel ?? "Console"}</Tabs.Tab>}
            <Tabs.Tab value="settings" rightSection={<Badge size="xs" variant="light" color="gray" className="tabular-nums">{p.specs.length}</Badge>}>Settings</Tabs.Tab>
            {p.history && <Tabs.Tab value="history">History</Tabs.Tab>}
            {p.extraTabs?.map((t) => <Tabs.Tab key={t.id} value={t.id}>{t.label}</Tabs.Tab>)}
          </Tabs.List>
        </Box>

        {/* Floats over the page, so a saved or failed change moves nothing. */}
        {p.notice && p.notice !== closed && (
          <Affix position={{ top: UI_SPACE.lg, right: UI_SPACE.lg }} withinPortal={false}>
            <Paper shadow="md" bg="var(--bg-surface)" w="min(30rem, calc(100vw - 2rem))">
              <NoticeAlert notice={p.notice} role="status" onClose={() => setClosed(p.notice)} />
            </Paper>
          </Affix>
        )}

        {p.overview && <Tabs.Panel value="overview">{p.overview}</Tabs.Panel>}
        {p.console && <Tabs.Panel value="console">{p.console}</Tabs.Panel>}
        <Tabs.Panel value="settings">{p.settings}</Tabs.Panel>
        {p.history && <Tabs.Panel value="history">{p.history}</Tabs.Panel>}
        {p.extraTabs?.map((t) => <Tabs.Panel key={t.id} value={t.id}>{t.content}</Tabs.Panel>)}
      </Stack>
    </Tabs>
  );
}
