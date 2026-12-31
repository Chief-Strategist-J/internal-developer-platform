"use client";

import { Avatar, Badge, Group, Paper, Progress, ScrollArea, SimpleGrid, Stack, Text, UnstyledButton } from "@mantine/core";
import { IconCheck } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";

const BAR = { done: 100, current: 60, waiting: 0 };
const LIST_MAX_HEIGHT = 260;

export function StepHeader({ labels, active, reached, done, onSelect }: Readonly<{ labels: readonly string[]; active: number; reached: number; done: readonly boolean[]; onSelect: (step: number) => void }>) {
  return (
    <SimpleGrid cols={labels.length} spacing={UI_SPACE.sm}>
      {labels.map((label, i) => {
        const current = i === active;
        const state = done[i] ? "Done" : current ? "Current" : i <= reached ? "Open" : "Locked";
        return (
          <UnstyledButton key={label} disabled={i > reached} aria-current={current ? "step" : undefined} onClick={() => onSelect(i)}>
            <Progress value={done[i] ? BAR.done : current ? BAR.current : BAR.waiting} size="xs" aria-label={`${label}: ${state}`} />
            <Group justify="space-between" mt={UI_SPACE.sm} wrap="nowrap">
              <Group gap={4} wrap="nowrap">
                <Text size="xs" c="dimmed">Step {i + 1}</Text>
                {done[i] && <IconCheck size={12} aria-hidden="true" />}
              </Group>
              <Badge size="xs" variant="light" color={current ? THEME_STATUS_COLOR.active : THEME_STATUS_COLOR.neutral}>{state}</Badge>
            </Group>
            <Text size="sm" fw={current ? 600 : 400} c={current ? undefined : "dimmed"}>{label}</Text>
          </UnstyledButton>
        );
      })}
    </SimpleGrid>
  );
}

export type PickRow = { id: string; name: string; detail: string };

export function PickList({ title, rows, selected, empty, onPick }: Readonly<{ title: string; rows: readonly PickRow[]; selected: string; empty: string; onPick?: (id: string) => void }>) {
  return (
    <Paper withBorder radius="md" p={UI_SPACE.lg}>
      <Text size="sm" fw={600} mb={UI_SPACE.sm}>{title}</Text>
      {rows.length === 0 && <Text size="sm" c="dimmed">{empty}</Text>}
      <ScrollArea.Autosize mah={LIST_MAX_HEIGHT}>
        <Stack gap={UI_SPACE.sm}>
          {rows.map((row) => (
            <UnstyledButton key={row.id} disabled={!onPick} aria-pressed={onPick ? row.id === selected : undefined} onClick={() => onPick?.(row.id)}>
              <Group wrap="nowrap" gap={UI_SPACE.sm}>
                <Avatar size="sm" radius="xl">{row.name.charAt(0).toUpperCase()}</Avatar>
                <Stack gap={0} miw={0} style={{ flex: 1 }}>
                  <Text size="sm" fw={500} style={{ overflowWrap: "anywhere" }}>{row.name}</Text>
                  {row.detail && <Text size="xs" c="dimmed" style={{ overflowWrap: "anywhere" }}>{row.detail}</Text>}
                </Stack>
                {row.id === selected && <Badge size="xs" variant="light" color={THEME_STATUS_COLOR.ok}>Selected</Badge>}
              </Group>
            </UnstyledButton>
          ))}
        </Stack>
      </ScrollArea.Autosize>
    </Paper>
  );
}
