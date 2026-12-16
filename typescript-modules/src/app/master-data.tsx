"use client";

import React from "react";
import { Alert, Box, Group, Paper, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { IconInfoCircle } from "@tabler/icons-react";
import { MASTER_CATEGORIES, useMasterData } from "../shared/master-data";
import { AppButton } from "../shared/ui/action-button";
import { AppTagsInput } from "../shared/ui/inputs";
import { SectionHeader } from "../shared/ui/section-header";

export function MasterDataPage() {
  const { values, set, reset } = useMasterData();
  return (
    <Stack gap={16}>
      <Paper bg="var(--bg-surface)" p={16}>
        <Group justify="space-between" align="center" wrap="wrap" gap={8}>
          <Box miw={0} style={{ flex: "1 1 240px" }}>
            <Text fz={12} fw={500} tt="uppercase" lts="0.06em" c="dimmed">
              Administration / Master data
            </Text>
            <Title order={2} fw={500}>Master data</Title>
            <Text size="sm" c="dimmed">
              These lists become the choices in every form. Type a value and press Enter to add it.
            </Text>
          </Box>
          <AppButton
            compact
            intent="secondary"
            confirmTitle="Reset master data lists"
            confirmMessage="Replace all dropdown suggestion lists with the platform defaults?"
            confirmLabel="Restore defaults"
            onClick={() => reset()}
          >
            Restore defaults
          </AppButton>
        </Group>
      </Paper>
      <Alert p={8} variant="light" icon={<IconInfoCircle size={16} />}>
        <Text size="sm">Saved in this browser only. Sharing it with your team needs a backend table and API.</Text>
      </Alert>
      <SimpleGrid cols={{ base: 1, md: 2, xl: 3 }} spacing={8} verticalSpacing={8}>
        {MASTER_CATEGORIES.map((c) => (
          <Paper key={c.key} p={16} style={{ display: "flex", flexDirection: "column", justifyContent: "space-between" }}>
            <Stack gap={8}>
              <SectionHeader title={c.label} count={values[c.key].length} subtitle={c.help} />
              <AppTagsInput
                aria-label={c.label}
                description="Type a value and press Enter to include it in form dropdown suggestions."
                placeholder="Add and press Enter"
                value={values[c.key]}
                onChange={(list) => set(c.key, list)}
                clearable={false}
              />
            </Stack>
          </Paper>
        ))}
      </SimpleGrid>
    </Stack>
  );
}
