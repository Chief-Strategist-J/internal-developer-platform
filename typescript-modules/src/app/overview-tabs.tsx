"use client";

import React, { useState } from "react";
import { Tabs } from "@mantine/core";
import { OVERVIEWS } from "./overviews";

/** The Overview tab for a screen that is not a feature page. The overview's own action returns to the screen. */
export function OverviewTabs({ id, label, token, open, children }: Readonly<{ id: string; label: string; token: string; open: (featureId: string) => void; children: React.ReactNode }>) {
  const [tab, setTab] = useState("overview");
  const Overview = OVERVIEWS[id];
  if (!Overview) return children;
  return (
    <Tabs value={tab} onChange={(v) => v && setTab(v)} keepMounted={false}>
      <Tabs.List mb={12} className="portal-tabs-list">
        <Tabs.Tab value="overview">Overview</Tabs.Tab>
        <Tabs.Tab value="console">{label}</Tabs.Tab>
      </Tabs.List>
      <Tabs.Panel value="overview"><Overview token={token} baseUrl="" open={(to) => (to === id ? setTab("console") : open(to))} /></Tabs.Panel>
      <Tabs.Panel value="console">{children}</Tabs.Panel>
    </Tabs>
  );
}
