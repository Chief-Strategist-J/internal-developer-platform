"use client";

import { useState } from "react";
import { MasterDataOverview } from "../features/master-data/ui/master-data.overview";
import { Alert, Badge, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import { IconInfoCircle } from "@tabler/icons-react";
import { MASTER_CATEGORIES, useMasterData } from "../shared/master-data";
import { AppButton } from "../shared/ui/action-button";
import { FeaturePage } from "../shared/ui/feature-page";
import { AppTagsInput } from "../shared/ui/inputs";
import { SectionHeader } from "../shared/ui/section-header";
import { StatusItem, StatusTimeline } from "../shared/ui/status-timeline";

export function MasterDataPage() {
  const { values, set, reset } = useMasterData();
  const [tab, setTab] = useState("overview");
  const totalItems = MASTER_CATEGORIES.reduce((sum, c) => sum + values[c.key].length, 0);
  const populated = MASTER_CATEGORIES.filter((c) => values[c.key].length > 0).length;

  const statusItems: StatusItem[] = [
    { title: "Browser storage ready", state: "done", detail: "Lists persist locally in this browser." },
    { title: `${populated} of ${MASTER_CATEGORIES.length} lists active`, state: populated === MASTER_CATEGORIES.length ? "done" : "now", detail: `${totalItems} total suggestion entries configured.` },
    { title: "Restore defaults", state: "todo", detail: "Reset all dropdown suggestion lists to platform defaults.", actions: [{ label: "Open lists", onClick: () => setTab("console"), subtle: true }] }
  ];

  const listsConsole = (
    <Stack gap={16}>
      <Alert variant="light" color="olive" role="status" icon={<IconInfoCircle size={16} />}>
        <Group justify="space-between" align="center" wrap="wrap" gap={8}>
          <Text size="sm">Saved in this browser only. Sharing it with your team needs a backend table and API.</Text>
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
      </Alert>
      <SimpleGrid cols={{ base: 1, md: 2, xl: 3 }} spacing={16} verticalSpacing={16}>
        {MASTER_CATEGORIES.map((c) => (
          <Paper key={c.key} p={16}>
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

  const settingsView = (
    <Paper p={16}>
      <Stack gap={16}>
        <SectionHeader title="Master data storage" subtitle="Local browser suggestion lists used across portal forms" />
        <Text size="sm" c="dimmed">
          Configure dropdown suggestions for services, clusters, environments, and regions on the Master lists tab.
        </Text>
      </Stack>
    </Paper>
  );

  return (
    <FeaturePage
      featureId="master-data"
      crumb="Administration / Master data"
      title="Master data"
      subtitle="These lists become the choices in every form. Type a value and press Enter to add it."
      badges={<Badge variant="dot" color="green">Available</Badge>}
      specs={[]}
      overview={<MasterDataOverview onOpen={() => setTab("console")} />}
      console={listsConsole}
      consoleLabel="Master lists"
      settings={settingsView}
      status={<StatusTimeline headline={`Master data: ${totalItems} configured entries`} items={statusItems} />}
      tab={tab}
      onTab={setTab}
      flowVisible={false}
    />
  );
}
