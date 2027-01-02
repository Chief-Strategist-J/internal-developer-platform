"use client";

import React, { useState } from "react";
import { Badge, Box, Collapse, Group, Paper, Progress, Stack, Text, ThemeIcon, Timeline, Title } from "@mantine/core";
import { IconAlertCircle, IconAlertTriangle, IconChevronDown, IconChevronUp, IconCircleCheck, IconCircleDashed } from "@tabler/icons-react";
import { AppButton } from "./action-button";
import { UI_SPACE } from "../theme/theme";
import { StatusBandSkeleton } from "./shimmer";

export type StepState = "done" | "now" | "todo" | "failed";
export interface StatusAction { label: string; onClick: () => void; color?: string; subtle?: boolean }
export interface StatusItem { title: string; state: StepState; detail: string; actions?: readonly StatusAction[] }

const LOOK = {
  done: { color: "green", label: "Done", Icon: IconCircleCheck },
  now: { color: "orange", label: "Action needed", Icon: IconAlertCircle },
  todo: { color: "gray", label: "Pending", Icon: IconCircleDashed },
  failed: { color: "red", label: "Failed", Icon: IconAlertTriangle }
} as const;

export function StatusTimeline({ headline, items, header, loading }: {
  headline: string;
  items: readonly StatusItem[];
  header?: React.ReactNode;
  loading?: boolean;
}) {
  const [expanded, setExpanded] = useState(false);
  const done = items.filter((i) => i.state === "done").length;
  const next = items.find((i) => i.state === "failed") ?? items.find((i) => i.state === "now") ?? items.find((i) => i.state === "todo");
  const percent = items.length > 0 ? (done / items.length) * 100 : 0;
  const primaryAction = next?.actions?.[0];
  const summaryColor = next?.state === "failed" ? "red" : done === items.length ? "green" : next?.state === "now" ? "orange" : "gray";

  return (
    <Stack gap={8}>
      {header}
      <Paper px={UI_SPACE.lg} py={10} data-testid="feature-status-card" className="portal-status-card" style={{ borderColor: "var(--border-subtle)" }}>
        {loading ? <StatusBandSkeleton /> : (
          <Stack gap={8}>
            <Group justify="space-between" align="center" wrap="nowrap" gap={8} h={28}>
              <Group gap={8} wrap="nowrap" miw={0} style={{ flex: 1 }}>
                <Title order={3} fw={600} style={{ letterSpacing: "-0.015em", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }} title={headline}>
                  {headline}
                </Title>
                <Badge
                  size="sm"
                  variant="light"
                  color={summaryColor}
                  className="tabular-nums"
                  style={{ flexShrink: 0 }}
                >
                  {done}/{items.length}
                </Badge>
              </Group>
              <Group gap={8} wrap="nowrap" style={{ flexShrink: 0 }}>
                {primaryAction && (
                  <Box visibleFrom="sm">
                    <AppButton
                      compact
                      color={primaryAction.color}
                      intent={primaryAction.subtle ? "secondary" : "primary"}
                      onClick={primaryAction.onClick}
                    >
                      {primaryAction.label}
                    </AppButton>
                  </Box>
                )}
                <AppButton
                  compact
                  intent="ghost"
                  rightSection={expanded ? <IconChevronUp size={13} aria-hidden="true" /> : <IconChevronDown size={13} aria-hidden="true" />}
                  onClick={() => setExpanded((prev) => !prev)}
                >
                  {expanded ? "Hide" : "Details"}
                </AppButton>
              </Group>
            </Group>

            <Progress value={percent} color={summaryColor} size="xs" radius="xl" />

            <Box className="portal-status-rail" role="list" aria-label="Status steps" style={{ height: 34, minHeight: 34, gap: 6 }}>
              {items.map((item) => {
                const { color, label, Icon } = LOOK[item.state];
                return (
                  <Box
                    key={item.title}
                    className="portal-status-pill"
                    role="listitem"
                    title={`${item.title}: ${label}`}
                    style={{
                      height: 30,
                      minHeight: 30,
                      padding: "0 10px",
                      background: "var(--bg-surface)",
                      border: "1px solid var(--border-subtle)",
                      borderRadius: "var(--mantine-radius-sm)"
                    }}
                  >
                    <Group gap={6} wrap="nowrap" miw={0}>
                      <Icon size={14} style={{ color: `var(--mantine-color-${color}-6)`, flexShrink: 0 }} aria-hidden="true" />
                      <Text size="xs" fw={500} style={{ whiteSpace: "nowrap" }}>{item.title}</Text>
                    </Group>
                    <Badge size="xs" variant="light" color={color} style={{ flexShrink: 0 }}>{label}</Badge>
                  </Box>
                );
              })}
            </Box>

            <Collapse expanded={expanded}>
              <Box pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <Timeline bulletSize={24} lineWidth={2}>
                  {items.map((item) => {
                    const { color, label, Icon } = LOOK[item.state];
                    return (
                      <Timeline.Item
                        key={item.title}
                        bullet={<ThemeIcon size={24} radius="xl" color={color} variant="light"><Icon size={15} aria-hidden="true" /></ThemeIcon>}
                        title={<Group gap={8} wrap="wrap"><Text size="sm" fw={600}>{item.title}</Text><Badge size="xs" variant="light" color={color}>{label}</Badge></Group>}
                      >
                        <Text size="sm" c="dimmed" mt={8}>{item.detail}</Text>
                        {item.actions && item.actions.length > 0 && (
                          <Group gap={8} mt={8} wrap="wrap">
                            {item.actions.map((a) => (
                              <AppButton key={a.label} compact color={a.color} intent={a.subtle ? "secondary" : "subtle"} onClick={a.onClick}>
                                {a.label}
                              </AppButton>
                            ))}
                          </Group>
                        )}
                      </Timeline.Item>
                    );
                  })}
                </Timeline>
              </Box>
            </Collapse>
          </Stack>
        )}
      </Paper>
    </Stack>
  );
}
