"use client";

import React from "react";
import { Alert, Button, Group, Paper, SimpleGrid, Stack, TagsInput, Text, Title } from "@mantine/core";
import { IconInfoCircle } from "@tabler/icons-react";
import { MASTER_CATEGORIES, useMasterData } from "../shared/master-data";

export function MasterDataPage() {
  const { values, set, reset } = useMasterData();
  return (
    <Stack gap="sm">
      <Group justify="space-between" align="flex-end" wrap="wrap" gap="sm">
        <div>
          <Title order={2}>Master data</Title>
          <Text size="sm" c="dimmed">These lists become the choices in every form. Type a value and press Enter to add it.</Text>
        </div>
        <Button size="xs" variant="default" onClick={() => { if (window.confirm("Replace all lists with the defaults?")) reset(); }}>Restore defaults</Button>
      </Group>
      <Alert variant="light" icon={<IconInfoCircle size={15} />}>Saved in this browser only. Sharing it with your team needs a backend table and API.</Alert>
      <SimpleGrid cols={{ base: 1, md: 2 }} spacing="sm">
        {MASTER_CATEGORIES.map((c) => (
          <Paper key={c.key} style={{ display: "flex", flexDirection: "column", justifyContent: "space-between" }}>
            <TagsInput label={c.label} description={c.help} placeholder="Add and press Enter" size="xs" w="100%" value={values[c.key]} onChange={(list) => set(c.key, list)} clearable={false} />
          </Paper>
        ))}
      </SimpleGrid>
    </Stack>
  );
}
