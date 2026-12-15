"use client";

import React, { useState } from "react";
import { Badge, Box, Collapse, Group, Paper, Progress, SimpleGrid, Stack, Text, ThemeIcon, Timeline } from "@mantine/core";
import { IconCheck, IconChevronDown, IconChevronUp, IconClock, IconPlayerPlay, IconX } from "@tabler/icons-react";
import { AppButton } from "./action-button";
import { SectionHeader } from "./section-header";

export type StepState = "done" | "now" | "todo" | "failed";
export interface StatusAction { label: string; onClick: () => void; color?: string; subtle?: boolean }
export interface StatusItem { title: string; state: StepState; detail: string; actions?: readonly StatusAction[] }

const LOOK = {
  done: { color: "olive", label: "Done", Icon: IconCheck },
  now: { color: "orange", label: "Action needed", Icon: IconPlayerPlay },
  todo: { color: "gray", label: "Pending", Icon: IconClock },
  failed: { color: "red", label: "Failed", Icon: IconX }
} as const;

export function StatusTimeline({ headline, items, header }: { headline: string; items: readonly StatusItem[]; header?: React.ReactNode }) {
  const [expanded, setExpanded] = useState(false);
  const done = items.filter((i) => i.state === "done").length;
  const next = items.find((i) => i.state === "failed") ?? items.find((i) => i.state === "now") ?? items.find((i) => i.state === "todo");
  const percent = items.length > 0 ? (done / items.length) * 100 : 0;

  return (
    <Stack gap={8}>
      {header}
      <Paper p={16}>
        <Stack gap={8}>
          <SectionHeader
            title={headline}
            badge={
              <Badge
                size="sm"
                variant="light"
                color={next?.state === "failed" ? "red" : done === items.length ? "green" : "olive"}
                className="tabular-nums"
              >
                {done} of {items.length} done
              </Badge>
            }
            actions={
              <>
                {next?.actions?.map((a) => (
                  <AppButton
                    key={a.label}
                    compact
                    color={a.color}
                    intent={a.subtle ? "secondary" : "primary"}
                    onClick={a.onClick}
                  >
                    {a.label}
                  </AppButton>
                ))}
                <AppButton
                  compact
                  intent="ghost"
                  rightSection={expanded ? <IconChevronUp size={13} aria-hidden="true" /> : <IconChevronDown size={13} aria-hidden="true" />}
                  onClick={() => setExpanded((prev) => !prev)}
                >
                  {expanded ? "Hide details" : "Show all status"}
                </AppButton>
              </>
            }
          />

          <Progress value={percent} color={next?.state === "failed" ? "red" : "olive"} size="sm" radius="xl" />

          <SimpleGrid cols={{ base: 1, sm: 2, md: Math.min(Math.max(items.length, 1), 5) }} spacing={8} verticalSpacing={8}>
            {items.map((item) => {
              const { color, label, Icon } = LOOK[item.state];
              return (
                <Box
                  key={item.title}
                  p={8}
                  style={{
                    border: "1px solid var(--border-subtle)",
                    borderRadius: "var(--mantine-radius-md)",
                    background: "var(--bg-surface-elevated)"
                  }}
                >
                  <Group gap={8} wrap="nowrap" align="center" justify="space-between">
                    <Group gap={8} wrap="nowrap" miw={0}>
                      <ThemeIcon size={20} radius="xl" color={color} variant={item.state === "todo" ? "light" : "filled"} style={{ flexShrink: 0 }}>
                        <Icon size={12} aria-hidden="true" />
                      </ThemeIcon>
                      <Text size="sm" fw={500} truncate>{item.title}</Text>
                    </Group>
                    <Badge size="xs" variant="light" color={color} style={{ flexShrink: 0 }}>{label}</Badge>
                  </Group>
                </Box>
              );
            })}
          </SimpleGrid>

          <Collapse in={expanded}>
            <Box pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <Timeline bulletSize={24} lineWidth={2}>
                {items.map((item) => {
                  const { color, label, Icon } = LOOK[item.state];
                  return (
                    <Timeline.Item
                      key={item.title}
                      bullet={<ThemeIcon size={24} radius="xl" color={color} variant={item.state === "todo" ? "light" : "filled"}><Icon size={13} aria-hidden="true" /></ThemeIcon>}
                      title={<Group gap={8} wrap="wrap"><Text size="sm" fw={600}>{item.title}</Text><Badge size="xs" variant="light" color={color}>{label}</Badge></Group>}
                    >
                      <Text size="sm" c="dimmed" mt={8}>{item.detail}</Text>
                      {item.actions && item.actions.length > 0 && (
                        <Group gap={8} mt={8}>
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
      </Paper>
    </Stack>
  );
}
