"use client";

import React from "react";
import { Badge, Box, Group, Text, Title } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../theme/theme";

export interface SectionHeaderProps {
  readonly title: string;
  readonly count?: number;
  readonly subtitle?: string;
  readonly badge?: React.ReactNode;
  readonly actions?: React.ReactNode;
  readonly icon?: React.ReactNode;
}

export function SectionHeader({ title, count, subtitle, badge, actions, icon }: Readonly<SectionHeaderProps>) {
  return (
    <Group
      justify="space-between"
      align="center"
      wrap="wrap"
      gap={UI_SPACE.sm}
      px={UI_SPACE.lg}
      py={UI_SPACE.sm}
      bg="var(--bg-surface-elevated)"
      style={{
        border: "1px solid var(--border-subtle)",
        borderLeft: "3px solid var(--color-primary)",
        borderRadius: "var(--mantine-radius-sm)"
      }}
    >
      <Box miw={0}>
        <Group gap={UI_SPACE.sm} wrap="wrap" align="center">
          {icon}
          <Title order={3} fw={500} c="var(--text-primary)" style={{ letterSpacing: "-0.012em" }}>
            {title}
          </Title>
          {typeof count === "number" && (
            <Badge size="sm" radius="md" variant="light" color={THEME_STATUS_COLOR.active} className="tabular-nums">
              {count}
            </Badge>
          )}
          {badge}
        </Group>
        {subtitle && (
          <Text size="xs" c="dimmed" mt={2}>
            {subtitle}
          </Text>
        )}
      </Box>
      {actions && (
        <Group gap={UI_SPACE.sm} wrap="wrap">
          {actions}
        </Group>
      )}
    </Group>
  );
}
