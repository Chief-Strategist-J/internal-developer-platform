"use client";

import React, { useState } from "react";
import { Badge, Box, Code, Drawer, Group, Paper, ScrollArea, Skeleton, Stack, Table, Text } from "@mantine/core";
import { IconAlertTriangle, IconRefresh, IconRotateClockwise } from "@tabler/icons-react";
import { AppButton } from "../../../../shared/ui/action-button";
import { SectionHeader } from "../../../../shared/ui/section-header";
import { resolveRepositoryLabel } from "../../controller/source-control-integration.controller";
import { DeadLetterItem, Repository } from "../../models/source-control-integration.model";

const fmtDate = (v?: string): string => (v ? new Date(v).toLocaleString() : "—");

export interface WebhookDlqPanelProps {
  items: readonly DeadLetterItem[];
  repos?: readonly Repository[];
  busy: boolean;
  loading?: boolean;
  hasMore?: boolean;
  onLoadMore?: () => void;
  onReplay: (id: string) => void;
  onRefresh: () => void;
}

export function WebhookDlqPanel(p: WebhookDlqPanelProps) {
  const [selected, setSelected] = useState<DeadLetterItem | null>(null);
  const repoList = p.repos ?? [];

  return (
    <Stack gap={16} w="100%">
      {p.loading && p.items.length === 0 ? (
        <Stack gap={8}>
          <Skeleton height={34} />
          <Skeleton height={34} />
          <Skeleton height={34} />
        </Stack>
      ) : (
        <Paper withBorder w="100%" p={16}>
          <Stack gap={16}>
            <SectionHeader
              title="Webhook dead-letter queue"
              count={p.items.length}
              subtitle="Inspect exhausted webhook deliveries and replay them idempotently."
              icon={<IconAlertTriangle size={15} aria-hidden="true" />}
              actions={
                <AppButton
                  compact
                  intent="secondary"
                  leftSection={<IconRefresh size={13} aria-hidden="true" />}
                  loading={p.loading}
                  onClick={p.onRefresh}
                >
                  Refresh DLQ
                </AppButton>
              }
            />
            <Table.ScrollContainer minWidth={860}>
              <Table striped highlightOnHover fz="sm">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>ID</Table.Th>
                    <Table.Th>Repository</Table.Th>
                    <Table.Th>Delivery</Table.Th>
                    <Table.Th>Event</Table.Th>
                    <Table.Th ta="right">Attempts</Table.Th>
                    <Table.Th>Last error</Table.Th>
                    <Table.Th>Dead-lettered</Table.Th>
                    <Table.Th ta="right">Actions</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {p.items.map((item) => (
                    <Table.Tr key={item.id}>
                      <Table.Td>
                        <AppButton intent="ghost" compact px={8} onClick={() => setSelected(item)}>
                          <Code className="tabular-nums">{item.id.slice(0, 12)}</Code>
                        </AppButton>
                      </Table.Td>
                      <Table.Td>{resolveRepositoryLabel(repoList, item.repositoryId)}</Table.Td>
                      <Table.Td><Code className="tabular-nums">{item.deliveryId}</Code></Table.Td>
                      <Table.Td><Badge size="xs" variant="light">{item.eventType}</Badge></Table.Td>
                      <Table.Td ta="right" className="tabular-nums">{item.attempts}</Table.Td>
                      <Table.Td maw={260}>
                        <Text size="sm" truncate>{item.lastError}</Text>
                      </Table.Td>
                      <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{fmtDate(item.deadLetteredAt)}</Table.Td>
                      <Table.Td ta="right">
                        <Group gap={8} justify="flex-end" wrap="nowrap">
                          <AppButton compact intent="secondary" onClick={() => setSelected(item)}>Inspect</AppButton>
                          <AppButton
                            compact
                            intent="subtle"
                            leftSection={<IconRotateClockwise size={12} aria-hidden="true" />}
                            loading={p.busy}
                            confirmTitle="Replay dead-lettered webhook"
                            confirmMessage={`Replay webhook delivery ${item.deliveryId} through the ingestion pipeline?`}
                            confirmLabel="Replay webhook"
                            onClick={() => p.onReplay(item.id)}
                          >
                            Replay
                          </AppButton>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            {!p.items.length && <Text size="sm" c="dimmed">No dead-lettered webhooks.</Text>}
            {p.hasMore && p.onLoadMore && (
              <AppButton compact intent="secondary" loading={p.loading} onClick={p.onLoadMore}>
                Load more dead letters
              </AppButton>
            )}
          </Stack>
        </Paper>
      )}

      <Drawer
        opened={selected !== null}
        onClose={() => setSelected(null)}
        title={selected ? `Webhook delivery ${selected.deliveryId}` : ""}
        position="right"
        size="md"
        trapFocus
        closeOnEscape
      >
        {selected && (
          <Stack gap={16}>
            <Table striped highlightOnHover withTableBorder fz="sm" verticalSpacing={8} horizontalSpacing={16}>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th w="38%">Property</Table.Th>
                  <Table.Th>Value</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                <Table.Tr><Table.Td c="dimmed" fw={500}>Entry ID</Table.Td><Table.Td><Code className="tabular-nums">{selected.id}</Code></Table.Td></Table.Tr>
                <Table.Tr><Table.Td c="dimmed" fw={500}>Repository</Table.Td><Table.Td fw={600}>{resolveRepositoryLabel(repoList, selected.repositoryId)}</Table.Td></Table.Tr>
                <Table.Tr><Table.Td c="dimmed" fw={500}>Connection ID</Table.Td><Table.Td><Code className="tabular-nums">{selected.connectionId}</Code></Table.Td></Table.Tr>
                <Table.Tr><Table.Td c="dimmed" fw={500}>Event Type</Table.Td><Table.Td><Badge size="xs" variant="light">{selected.eventType}</Badge></Table.Td></Table.Tr>
                <Table.Tr><Table.Td c="dimmed" fw={500}>Outcome</Table.Td><Table.Td className="tabular-nums">{selected.outcome} · {selected.attempts} attempts</Table.Td></Table.Tr>
                <Table.Tr><Table.Td c="dimmed" fw={500}>Received</Table.Td><Table.Td className="tabular-nums">{fmtDate(selected.receivedAt)}</Table.Td></Table.Tr>
                <Table.Tr><Table.Td c="dimmed" fw={500}>Dead-lettered</Table.Td><Table.Td className="tabular-nums">{fmtDate(selected.deadLetteredAt)}</Table.Td></Table.Tr>
              </Table.Tbody>
            </Table>
            <Stack gap={8}>
              <Text size="xs" fw={600} tt="uppercase" c="dimmed" style={{ letterSpacing: "0.04em" }}>Last error detail</Text>
              <Box style={{ background: "var(--bg-terminal)", color: "var(--fg-terminal)", borderRadius: "var(--mantine-radius-md)", border: "1px solid var(--border-subtle)", overflow: "hidden" }}>
                <ScrollArea.Autosize mah={240} type="auto">
                  <Code block style={{ background: "transparent", color: "var(--fg-terminal)", padding: 16, whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
                    {selected.lastError || "No error message recorded."}
                  </Code>
                </ScrollArea.Autosize>
              </Box>
            </Stack>
            <Group justify="flex-end" gap={8} pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" onClick={() => setSelected(null)}>
                Close
              </AppButton>
              <AppButton
                loading={p.busy}
                confirmTitle="Replay dead-lettered webhook"
                confirmMessage={`Replay webhook delivery ${selected.deliveryId} through the ingestion pipeline?`}
                confirmLabel="Replay webhook"
                onClick={() => {
                  p.onReplay(selected.id);
                  setSelected(null);
                }}
              >
                Replay webhook
              </AppButton>
            </Group>
          </Stack>
        )}
      </Drawer>
    </Stack>
  );
}
