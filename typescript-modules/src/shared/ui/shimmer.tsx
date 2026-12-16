"use client";

import React from "react";
import { Box, Group, Paper, SimpleGrid, Skeleton, Stack } from "@mantine/core";

export function StatusBandSkeleton() {
  return (
    <Stack gap={8} data-testid="status-shimmer" aria-busy="true" aria-label="Loading status">
      <Group justify="space-between" align="center" wrap="nowrap" gap={8} h={32}>
        <Group gap={8} wrap="nowrap" miw={0} style={{ flex: 1 }}>
          <Skeleton height={20} width="42%" radius="sm" />
          <Skeleton height={20} width={88} radius="xl" />
        </Group>
        <Group gap={8} wrap="nowrap" style={{ flexShrink: 0 }}>
          <Skeleton height={32} width={116} radius="xl" />
        </Group>
      </Group>
      <Skeleton height={6} width="100%" radius="xl" />
      <Box className="portal-status-rail">
        <Skeleton height={36} width={132} radius="md" style={{ flexShrink: 0 }} />
        <Skeleton height={36} width={132} radius="md" style={{ flexShrink: 0 }} />
        <Skeleton height={36} width={132} radius="md" style={{ flexShrink: 0 }} />
        <Skeleton height={36} width={132} radius="md" style={{ flexShrink: 0 }} />
      </Box>
    </Stack>
  );
}

export function SummaryCardsSkeleton({ count = 4 }: { readonly count?: number }) {
  return (
    <SimpleGrid
      cols={{ base: 1, sm: 2, md: Math.min(Math.max(count, 1), 4) }}
      spacing={8}
      verticalSpacing={8}
      data-testid="summary-shimmer"
      aria-busy="true"
    >
      {Array.from({ length: count }, (_, idx) => (
        <Paper key={idx} p={16} bg="var(--bg-surface-elevated)">
          <Stack gap={8}>
            <Skeleton height={12} width="55%" radius="sm" />
            <Skeleton height={22} width="70%" radius="sm" />
          </Stack>
        </Paper>
      ))}
    </SimpleGrid>
  );
}

export function TableSkeleton({ rows = 4, columns = 4 }: { readonly rows?: number; readonly columns?: number }) {
  return (
    <Stack gap={8} data-testid="table-shimmer" aria-busy="true" aria-label="Loading records">
      <Group gap={8} grow>
        {Array.from({ length: columns }, (_, idx) => (
          <Skeleton key={idx} height={28} radius="sm" />
        ))}
      </Group>
      {Array.from({ length: rows }, (_, rIdx) => (
        <Group key={rIdx} gap={8} grow>
          {Array.from({ length: columns }, (_, cIdx) => (
            <Skeleton key={cIdx} height={36} radius="sm" />
          ))}
        </Group>
      ))}
    </Stack>
  );
}

export function DetailBlockSkeleton({ lines = 3 }: { readonly lines?: number }) {
  return (
    <Stack gap={8} data-testid="detail-shimmer" aria-busy="true">
      {Array.from({ length: lines }, (_, idx) => (
        <Skeleton key={idx} height={16} width={idx === lines - 1 ? "64%" : "100%"} radius="sm" />
      ))}
    </Stack>
  );
}
