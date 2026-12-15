"use client";

import React, { useState } from "react";
import { Badge, Button, Code, Drawer, Group, Paper, ScrollArea, Skeleton, Stack, Table, Text } from "@mantine/core";
import { IconRefresh, IconRotateClockwise } from "@tabler/icons-react";
import { DeadLetterItem, Repository } from "../../models/source-control-integration.model";
import { resolveRepositoryLabel } from "../../controller/source-control-integration.controller";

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
    <Stack gap="sm">
      <Paper withBorder p="sm" bg="var(--bg-surface-elevated)">
        <Group justify="space-between" wrap="wrap" gap="xs">
          <div>
            <Text fw={600} size="sm">Webhook dead-letter queue</Text>
            <Text size="xs" c="dimmed">Inspect exhausted webhook deliveries and replay them idempotently.</Text>
          </div>
          <Button
            size="xs"
            variant="default"
            leftSection={<IconRefresh size={13} aria-hidden="true" />}
            loading={p.loading}
            onClick={p.onRefresh}
          >
            Refresh DLQ
          </Button>
        </Group>
      </Paper>

      {p.loading && p.items.length === 0 ? (
        <Stack gap="xs">
          <Skeleton height={34} />
          <Skeleton height={34} />
          <Skeleton height={34} />
        </Stack>
      ) : (
        <Paper withBorder p="sm">
          <Table.ScrollContainer minWidth={860}>
            <Table striped highlightOnHover>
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
                      <Button variant="subtle" size="compact-xs" px={4} ml={-4} onClick={() => setSelected(item)}>
                        <Code>{item.id.slice(0, 12)}</Code>
                      </Button>
                    </Table.Td>
                    <Table.Td>{resolveRepositoryLabel(repoList, item.repositoryId)}</Table.Td>
                    <Table.Td><Code>{item.deliveryId}</Code></Table.Td>
                    <Table.Td><Badge size="xs" variant="light">{item.eventType}</Badge></Table.Td>
                    <Table.Td ta="right" className="tabular-nums">{item.attempts}</Table.Td>
                    <Table.Td maw={260}>
                      <Text size="xs" truncate>{item.lastError}</Text>
                    </Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{fmtDate(item.deadLetteredAt)}</Table.Td>
                    <Table.Td>
                      <Group gap="xs" justify="end" wrap="nowrap">
                        <Button size="compact-xs" variant="default" onClick={() => setSelected(item)}>Inspect</Button>
                        <Button
                          size="compact-xs"
                          variant="light"
                          leftSection={<IconRotateClockwise size={12} aria-hidden="true" />}
                          loading={p.busy}
                          onClick={() => p.onReplay(item.id)}
                        >
                          Replay
                        </Button>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!p.items.length && <Text size="sm" c="dimmed" mt="xs">No dead-lettered webhooks.</Text>}
          {p.hasMore && p.onLoadMore && (
            <Button size="xs" variant="default" mt="sm" loading={p.loading} onClick={p.onLoadMore}>
              Load more dead letters
            </Button>
          )}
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
          <Stack gap="sm">
            <Text size="xs" c="dimmed">Entry ID: <Code>{selected.id}</Code></Text>
            <Text size="xs">Repository: <strong>{resolveRepositoryLabel(repoList, selected.repositoryId)}</strong></Text>
            <Text size="xs">Connection ID: <Code>{selected.connectionId}</Code></Text>
            <Text size="xs">Event Type: <Badge size="xs" variant="light">{selected.eventType}</Badge></Text>
            <Text size="xs">Outcome: {selected.outcome} | Attempts: {selected.attempts}</Text>
            <Text size="xs" className="tabular-nums">Received: {fmtDate(selected.receivedAt)}</Text>
            <Text size="xs" className="tabular-nums">Dead-lettered: {fmtDate(selected.deadLetteredAt)}</Text>
            <Text size="xs" fw={600}>Last error detail</Text>
            <ScrollArea.Autosize mah={240} type="auto">
              <Code block>{selected.lastError || "No error message recorded."}</Code>
            </ScrollArea.Autosize>
            <Group justify="flex-end" gap="xs">
              <Button size="xs" variant="default" onClick={() => setSelected(null)}>
                Close
              </Button>
              <Button
                size="xs"
                loading={p.busy}
                onClick={() => {
                  p.onReplay(selected.id);
                  setSelected(null);
                }}
              >
                Replay webhook
              </Button>
            </Group>
          </Stack>
        )}
      </Drawer>
    </Stack>
  );
}
