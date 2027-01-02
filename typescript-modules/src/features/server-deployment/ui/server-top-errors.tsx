"use client";

import { useState } from "react";
import { Stack, Text } from "@mantine/core";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RichTable, TwoLine } from "../../../shared/ui/rich-table";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import { errorSearchText, type LogErrorGroup, type LogSummary } from "../models/server-deployment.monitoring.model";
import type { LogPage } from "../models/server-deployment.model";
import { LogBox } from "./status";
import { useOpsFeedback } from "./use-ops";

const keyOf = (e: LogErrorGroup) => `${e.source} ${e.pattern}`;
const when = (at: string) => new Date(at).toLocaleString();

/** The most frequent error lines in the kept log copy; a row opens the matching lines. */
export function ServerTopErrors({ ops, serverId, summary }: Readonly<{ ops: ServerDeploymentOpsAdapter; serverId: string; summary: LogSummary }>) {
  const fb = useOpsFeedback();
  const [open, setOpen] = useState<string>();
  const [page, setPage] = useState<LogPage | null>(null);

  const show = (row: LogErrorGroup, next: boolean) => {
    setOpen(next ? keyOf(row) : undefined);
    setPage(null);
    if (next) void fb.run("lines", async () => setPage(await ops.searchLogs(serverId, row.source, errorSearchText(row.pattern))));
  };

  return (
    <Stack gap={4}>
      {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
      <RichTable
        title="Top errors"
        description={`Error lines in the kept log copy since ${when(summary.since)}; numbers are shown as #.`}
        rows={summary.topErrors}
        total={summary.errorGroups}
        rowKey={keyOf}
        open={open}
        onToggle={show}
        empty="No error lines in the kept log copy."
        columns={[
          { header: "Issue", cell: (e) => <TwoLine title={e.pattern} sub={`${e.source} · first seen ${when(e.firstSeen)}`} /> },
          { header: "Last seen", cell: (e) => <Text size="xs">{when(e.lastSeen)}</Text>, sort: (e) => Date.parse(e.lastSeen) },
          { header: "Events", align: "right", cell: (e) => <Text size="sm">{e.count}</Text>, sort: (e) => e.count }
        ]}
        detail={() => (page ? <LogBox text={(page.items ?? []).map((l) => `${when(l.at)}  ${l.line}`).join("\n")} /> : <Text size="xs" c="dimmed">Loading lines…</Text>)}
      />
    </Stack>
  );
}
