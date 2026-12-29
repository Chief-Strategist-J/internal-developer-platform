"use client";

import React from "react";
import { Badge, Box, Group, Paper, Stack, Text, Title } from "@mantine/core";
import { UI_SPACE } from "../theme/theme";

export const TABLE_HEAD_CELL_STYLE: React.CSSProperties = {
  backgroundColor: "var(--bg-surface-elevated)",
  color: "var(--text-primary)",
  fontWeight: 600,
  fontSize: "11px",
  textTransform: "uppercase",
  letterSpacing: "0.04em",
  borderBottom: "1px solid var(--border-subtle)"
};

export interface SectionCardProps {
  readonly title: string;
  readonly subtitle?: string;
  readonly icon?: React.ReactNode;
  readonly count?: number;
  readonly badge?: React.ReactNode;
  readonly actions?: React.ReactNode;
  readonly accentColor?: string;
  readonly paddedBody?: boolean;
  readonly height?: React.CSSProperties["height"];
  readonly ariaLabel?: string;
  readonly children: React.ReactNode;
}

export function SectionCard({
  title,
  subtitle,
  icon,
  count,
  badge,
  actions,
  accentColor,
  paddedBody = true,
  height,
  ariaLabel,
  children
}: Readonly<SectionCardProps>) {
  return (
    <Paper
      withBorder
      p={0}
      radius="lg"
      bg="var(--bg-surface)"
      w="100%"
      component="section"
      aria-label={ariaLabel ?? title}
      style={{
        overflow: "hidden",
        height,
        display: "flex",
        flexDirection: "column"
      }}
    >
      {accentColor && (
        <Box h={3} bg={`var(--mantine-color-${accentColor}-6)`} style={{ flexShrink: 0 }} />
      )}
      <Group
        justify="space-between"
        align="center"
        wrap="wrap"
        gap={UI_SPACE.sm}
        px={UI_SPACE.lg}
        py={12}
        style={{ borderBottom: "1px solid var(--border-subtle)", flexShrink: 0 }}
      >
        <Box miw={0}>
          <Group gap={UI_SPACE.sm} wrap="wrap" align="center">
            {icon && (
              <Box
                style={{
                  display: "inline-flex",
                  alignItems: "center",
                  justifyContent: "center",
                  color: "var(--color-primary)",
                  flexShrink: 0,
                  lineHeight: 1
                }}
              >
                {icon}
              </Box>
            )}
            <Title order={2} size="h3" fw={600} c="var(--text-primary)" style={{ letterSpacing: "-0.015em" }}>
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
      <Box p={paddedBody ? UI_SPACE.lg : 0} style={{ flex: 1, display: "flex", flexDirection: "column" }}>
        <Stack gap={UI_SPACE.lg} style={{ flex: 1 }}>
          {children}
        </Stack>
      </Box>
    </Paper>
  );
}
