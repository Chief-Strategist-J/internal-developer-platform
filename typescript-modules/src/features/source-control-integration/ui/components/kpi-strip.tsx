"use client";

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
    <SimpleGrid w="100%" cols={{ base: 2, sm: 3, lg: 6 }} spacing={8} verticalSpacing={8}>
      {cards.map((c) => {
        const Icon = c.Icon;
        const isActive = activeTab === c.tab;
        return (
          <Paper
            key={c.label}
            component="button"
            type="button"
            withBorder
            radius="md"
            w="100%"
            h="100%"
            p={12}
            bg="var(--bg-surface)"
            onClick={() => onNavigate(c.tab)}
            style={{
              textAlign: "left",
              cursor: "pointer",
              display: "flex",
              flexDirection: "column",
              justifyContent: "space-between",
              gap: 6,
              transition: "border-color 150ms var(--ease-ui), box-shadow 150ms var(--ease-ui), background-color 150ms var(--ease-ui)",
              borderColor: isActive ? "var(--color-primary)" : "var(--border-subtle)",
              boxShadow: isActive ? "0 0 0 1px var(--color-primary)" : "var(--shadow-card)"
            }}
          >
            <Group justify="space-between" wrap="nowrap" gap={8}>
              <Text
                fz={11}
                c="var(--text-muted)"
                fw={500}
                tt="uppercase"
                style={{ letterSpacing: "0.05em", lineHeight: 1.2 }}
                truncate
              >
                {c.label}
              </Text>
              <ThemeIcon size={20} radius="sm" variant="light" color={c.color} style={{ flexShrink: 0 }}>
                <Icon size={12} aria-hidden="true" />
              </ThemeIcon>
            </Group>
            <Text
              fz={20}
              fw={600}
              lh={1.2}
              c="var(--text-primary)"
              className="tabular-nums"
              style={{ letterSpacing: "-0.02em" }}
              truncate
            >
              {c.value}
            </Text>
            <Text fz={11} c={c.tab === "dlq" && kpi.dlqCount > 0 ? "red" : "var(--text-secondary)"} truncate>
              {c.hint}
            </Text>
          </Paper>
        );
      })}
    </SimpleGrid>
  );
}
