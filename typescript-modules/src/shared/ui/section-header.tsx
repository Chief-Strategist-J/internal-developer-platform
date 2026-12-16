"use client";

import React from "react";
import { Badge, Box, Group, Text, Title } from "@mantine/core";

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
      gap={8}
      pb={8}
      style={{ borderBottom: "1px solid var(--border-subtle)" }}
    >
      <Box miw={0}>
        <Group gap={8} wrap="wrap" align="center">
          {icon}
          <Title order={3} fw={500} style={{ letterSpacing: "-0.012em" }}>
            {title}
          </Title>
          {typeof count === "number" && (
            <Badge size="sm" radius="md" variant="light" color="olive" className="tabular-nums">
              {count}
            </Badge>
          )}
          {badge}
        </Group>
        {subtitle && (
          <Text size="sm" c="dimmed">
            {subtitle}
          </Text>
        )}
      </Box>
      {actions && (
        <Group gap={8} wrap="wrap">
          {actions}
        </Group>
      )}
    </Group>
  );
}
