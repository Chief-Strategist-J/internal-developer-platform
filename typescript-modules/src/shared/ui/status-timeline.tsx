"use client";

import React from "react";
import { Badge, Button, Group, Paper, Progress, Stack, Text, ThemeIcon, Timeline, Title } from "@mantine/core";
import { IconCheck, IconClock, IconPlayerPlay, IconX } from "@tabler/icons-react";

export type StepState = "done" | "now" | "todo" | "failed";
export interface StatusAction { label: string; onClick: () => void; color?: string; subtle?: boolean }
export interface StatusItem { title: string; state: StepState; detail: string; actions?: readonly StatusAction[] }

const LOOK = {
  done: { color: "olive", label: "Done", Icon: IconCheck },
  now: { color: "orange", label: "Do this now", Icon: IconPlayerPlay },
  todo: { color: "gray", label: "To do", Icon: IconClock },
  failed: { color: "red", label: "Failed", Icon: IconX }
} as const;

export function StatusTimeline({ headline, items, header }: { headline: string; items: readonly StatusItem[]; header?: React.ReactNode }) {
  const done = items.filter((i) => i.state === "done").length;
  const next = items.find((i) => i.state === "failed") ?? items.find((i) => i.state === "now") ?? items.find((i) => i.state === "todo");
  return (
    <Stack gap="sm">
      {header}
      <Paper>
        <Stack gap="xs">
          <Group justify="space-between" wrap="wrap">
            <Title order={3}>{headline}</Title>
            <Text size="sm" c="dimmed">{done} of {items.length} done</Text>
          </Group>
          <Progress value={(done / items.length) * 100} color={next?.state === "failed" ? "red" : "olive"} />
          {next && (
            <Group justify="space-between" wrap="wrap">
              <Text size="sm"><b>Next:</b> {next.title}</Text>
              <Group gap="xs">{next.actions?.map((a) => <Button key={a.label} color={a.color} variant={a.subtle ? "default" : "filled"} onClick={a.onClick}>{a.label}</Button>)}</Group>
            </Group>
          )}
        </Stack>
      </Paper>
      <Paper>
        <Timeline bulletSize={24} lineWidth={2}>
          {items.map((item) => {
            const { color, label, Icon } = LOOK[item.state];
            return (
              <Timeline.Item
                key={item.title}
                bullet={<ThemeIcon size={24} radius="xl" color={color} variant={item.state === "todo" ? "light" : "filled"}><Icon size={13} /></ThemeIcon>}
                title={<Group gap="xs" wrap="wrap"><Text size="sm" fw={600}>{item.title}</Text><Badge size="xs" variant="light" color={color}>{label}</Badge></Group>}
              >
                <Text size="xs" c="dimmed" mt={2}>{item.detail}</Text>
                {item.actions && item.actions.length > 0 && (
                  <Group gap="xs" mt={6}>{item.actions.map((a) => <Button key={a.label} size="compact-xs" color={a.color} variant={a.subtle ? "default" : "light"} onClick={a.onClick}>{a.label}</Button>)}</Group>
                )}
              </Timeline.Item>
            );
          })}
        </Timeline>
      </Paper>
    </Stack>
  );
}
