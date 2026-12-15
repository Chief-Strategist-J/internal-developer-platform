"use client";

import React from "react";
import { Group, Paper, SimpleGrid, Text, ThemeIcon } from "@mantine/core";
import {
  IconAlertTriangle, IconGitBranch, IconPlugConnected, IconRocket, IconShieldCheck, IconTerminal2
} from "@tabler/icons-react";
import { KpiSummary, ScmTab } from "../../models/source-control-integration.model";

export interface KpiStripProps {
  kpi: KpiSummary;
  activeTab: ScmTab;
  onNavigate: (tab: ScmTab) => void;
}

export function KpiStrip({ kpi, activeTab, onNavigate }: KpiStripProps) {
  const cards: Array<{
    tab: ScmTab;
    label: string;
    value: string;
    hint: string;
    color: string;
    Icon: typeof IconPlugConnected;
  }> = [
    {
      tab: "overview",
      label: "Connections Health",
      value: `${kpi.activeConnections}/${kpi.totalConnections} Active`,
      hint: "Providers & auth",
      color: kpi.activeConnections > 0 ? "olive" : "gray",
      Icon: IconPlugConnected
    },
    {
      tab: "repositories",
      label: "Repositories",
      value: `${kpi.loadedRepositories}${kpi.repositoriesHasMore ? "+" : ""}`,
      hint: kpi.repositoriesHasMore ? "More available" : "Loaded",
      color: "olive",
      Icon: IconGitBranch
    },
    {
      tab: "repositories",
      label: "Branch Protection",
      value: kpi.branchProtected ? `Protected (${kpi.requiredApprovals})` : "Unprotected",
      hint: kpi.branchProtected ? `${kpi.requiredApprovals} approvals req.` : "No rule active",
      color: kpi.branchProtected ? "green" : "orange",
      Icon: IconShieldCheck
    },
    {
      tab: "actions",
      label: "Recent CI Pass Rate",
      value: kpi.ciTotal > 0 ? `${kpi.ciPassed}/${kpi.ciTotal}` : "0/0",
      hint: kpi.ciTotal > 0 ? "Workflow & CI runs" : "No runs loaded",
      color: kpi.ciTotal > 0 && kpi.ciPassed === kpi.ciTotal ? "green" : "olive",
      Icon: IconRocket
    },
    {
      tab: "local",
      label: "Local Workspace",
      value: kpi.workspaceState,
      hint: kpi.workspaceState === "Not cloned" ? "Click to clone" : kpi.workspaceClean ? "Clean tree" : "Dirty tree",
      color: kpi.workspaceClean ? "olive" : "orange",
      Icon: IconTerminal2
    },
    {
      tab: "dlq",
      label: "Webhook DLQ",
      value: `${kpi.dlqCount} Failed`,
      hint: kpi.dlqCount > 0 ? "Needs triage" : "Queue healthy",
      color: kpi.dlqCount > 0 ? "red" : "green",
      Icon: IconAlertTriangle
    }
  ];

  return (
    <SimpleGrid cols={{ base: 2, sm: 3, lg: 6 }} spacing="xs">
      {cards.map((c) => {
        const Icon = c.Icon;
        const isActive = activeTab === c.tab;
        return (
          <Paper
            key={c.label}
            component="button"
            type="button"
            withBorder
            h="100%"
            p="xs"
            bg={isActive ? "var(--bg-surface-elevated)" : "var(--bg-surface)"}
            onClick={() => onNavigate(c.tab)}
            style={{
              textAlign: "left",
              cursor: "pointer",
              display: "flex",
              flexDirection: "column",
              justifyContent: "space-between",
              transition: "border-color 150ms ease, background-color 150ms ease",
              borderColor: isActive ? "var(--color-primary)" : undefined,
              boxShadow: isActive ? "0 0 0 1px var(--color-primary)" : undefined
            }}
          >
            <Group justify="space-between" wrap="nowrap" gap="xs">
              <Text size="xs" c="dimmed" fw={500} truncate>
                {c.label}
              </Text>
              <ThemeIcon size="xs" variant="light" color={c.color}>
                <Icon size={12} aria-hidden="true" />
              </ThemeIcon>
            </Group>
            <Text size="sm" fw={700} mt={4} className="tabular-nums" truncate>
              {c.value}
            </Text>
            <Text size="xs" c={c.tab === "dlq" && kpi.dlqCount > 0 ? "red" : "dimmed"} truncate>
              {c.hint}
            </Text>
          </Paper>
        );
      })}
    </SimpleGrid>
  );
}
