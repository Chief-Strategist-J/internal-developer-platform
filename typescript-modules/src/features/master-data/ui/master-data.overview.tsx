/**
 * Blueprint: overview of the browser-saved suggestion lists and which are empty.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { IconList, IconListDetails } from "@tabler/icons-react";
import { MASTER_CATEGORIES, useMasterData } from "../../../shared/master-data";
import { CardButton, Hero, OverviewGrid, Segments, ShortList, WatchCard } from "../../../shared/ui/watch-card";

export function MasterDataOverview({ onOpen }: Readonly<{ onOpen: () => void }>) {
  const { values, reset } = useMasterData();
  const load = { data: MASTER_CATEGORIES.map((c) => ({ key: c.key, label: c.label, count: values[c.key].length })), loading: false, reload: reset };
  return (
    <OverviewGrid>
      <WatchCard title="Lists" icon={<IconList size={16} aria-hidden="true" />} load={load} sub={() => "Saved in this browser only"}>
        {(lists) => {
          const filled = lists.filter((l) => l.count > 0);
          return (
            <>
              <Hero value={`${filled.length} of ${lists.length}`} caption="lists have choices" />
              <Segments parts={[{ label: "With choices", count: filled.length, tone: "green" }, { label: "Empty", count: lists.length - filled.length, tone: "gray" }]} />
              <ShortList empty="Every list is empty." rows={filled.map((l) => ({ key: l.key, label: l.label, value: l.count }))} />
              <CardButton onClick={onOpen}>Edit lists</CardButton>
            </>
          );
        }}
      </WatchCard>
      <WatchCard title="Empty lists" icon={<IconListDetails size={16} aria-hidden="true" />} load={load}>
        {(lists) => (
          <>
            <ShortList empty="No empty lists." rows={lists.filter((l) => l.count === 0).map((l) => ({ key: l.key, label: l.label }))} />
            <CardButton onClick={onOpen}>Add choices</CardButton>
          </>
        )}
      </WatchCard>
    </OverviewGrid>
  );
}
