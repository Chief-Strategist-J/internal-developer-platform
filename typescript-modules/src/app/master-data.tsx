"use client";

import React from "react";
import { Alert, Button, Group, Paper, SimpleGrid, Stack, TagsInput, Text, Title } from "@mantine/core";
import { MASTER_CATEGORIES, useMasterData } from "../shared/master-data";

export function MasterDataPage() {
  const { values, set, reset } = useMasterData();
  return (
    <Stack maw={900}>
      <Group justify="space-between" align="flex-end">
        <div>
          <Title order={2}>Master data</Title>
          <Text size="sm" c="dimmed">These lists become the choices in every form. Type a value and press Enter to add it.</Text>
        </div>
        <Button variant="default" onClick={() => { if (window.confirm("Replace all lists with the defaults?")) reset(); }}>Restore defaults</Button>
      </Group>
      <Alert py={6}>Saved in this browser only. Sharing it with your team needs a backend table and API.</Alert>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        {MASTER_CATEGORIES.map((c) => (
          <Paper key={c.key}>
            <TagsInput label={c.label} description={c.help} placeholder="Add and press Enter" size="xs" value={values[c.key]} onChange={(list) => set(c.key, list)} clearable={false} />
          </Paper>
        ))}
      </SimpleGrid>
    </Stack>
  );
}
