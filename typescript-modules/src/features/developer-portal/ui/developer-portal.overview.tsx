/**
 * Blueprint: overview of the planned developer portal: says it is not built, shows no data.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { Paper, Text } from "@mantine/core";
import { OverviewGrid } from "../../../shared/ui/watch-card";

export function DeveloperPortalOverview() {
  return (
    <OverviewGrid>
      <Paper component="section" className="watch-card">
        <Text component="h3" className="watch-title">Developer portal</Text>
        <Text className="watch-hero" mt={12}>Not built yet</Text>
        <Text size="sm" c="dimmed" mt={8}>This feature is planned. There is no data to show.</Text>
      </Paper>
    </OverviewGrid>
  );
}
