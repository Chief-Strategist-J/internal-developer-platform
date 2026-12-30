"use client";

import React from "react";
import { Badge, Box, Group, Text, Title } from "@mantine/core";
import { UI_SPACE } from "../theme/theme";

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
      pb={UI_SPACE.sm}
      style={{
        borderBottom: "1px solid var(--border-subtle)"
      }}
    >
      <Box miw={0}>
        <Group gap={UI_SPACE.sm} wrap="wrap" align="center">
          {icon ? (
            <Box style={{ display: "inline-flex", alignItems: "center", color: "var(--color-primary)", flexShrink: 0, lineHeight: 1 }}>
              {icon}
            </Box>
          ) : (
            <Box
              aria-hidden="true"
              style={{
                width: 2,
                height: 14,
                borderRadius: 999,
                backgroundColor: "var(--color-primary)",
                flexShrink: 0
              }}
            />
          )}
          <Title order={3} fw={600} c="var(--text-primary)" style={{ letterSpacing: "-0.015em" }}>
            {title}
          </Title>
          {typeof count === "number" && (
            <Badge
              size="xs"
              radius="sm"
              variant="default"
              className="tabular-nums"
              style={{
                backgroundColor: "var(--bg-surface-elevated)",
                color: "var(--text-secondary)",
                borderColor: "var(--border-subtle)",
                fontWeight: 500
              }}
            >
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
