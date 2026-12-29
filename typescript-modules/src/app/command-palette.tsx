"use client";

import React, { useEffect, useMemo, useRef, useState } from "react";
import { Badge, Box, Group, Kbd, Modal, ScrollArea, Stack, Text, TextInput } from "@mantine/core";
import { IconArrowRight, IconSearch } from "@tabler/icons-react";
import { UI_SPACE } from "../shared/theme/theme";

export interface CommandPaletteItem {
  readonly id: string;
  readonly name: string;
  readonly category: string;
  readonly planned?: boolean;
  readonly icon?: React.ReactNode;
}

export function CommandPalette({
  opened,
  items,
  selectedId,
  onClose,
  onSelect
}: Readonly<{
  opened: boolean;
  items: readonly CommandPaletteItem[];
  selectedId: string;
  onClose: () => void;
  onSelect: (id: string) => void;
}>) {
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return items;
    return items.filter((item) =>
      `${item.name} ${item.category} ${item.id}`.toLowerCase().includes(q)
    );
  }, [items, query]);

  useEffect(() => {
    if (!opened) return undefined;
    setQuery("");
    setActiveIndex(0);
    const timer = setTimeout(() => inputRef.current?.focus(), 0);
    return () => clearTimeout(timer);
  }, [opened]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActiveIndex((i) => (filtered.length > 0 ? (i + 1) % filtered.length : 0));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActiveIndex((i) => (filtered.length > 0 ? (i - 1 + filtered.length) % filtered.length : 0));
    } else if (e.key === "Enter" && filtered[activeIndex]) {
      e.preventDefault();
      onSelect(filtered[activeIndex].id);
      onClose();
    }
  };

  return (
    <Modal
      opened={opened}
      onClose={onClose}
      withCloseButton={false}
      size="md"
      padding={0}
      yOffset="12vh"
      centered={false}
      trapFocus
      closeOnEscape
      aria-label="Command palette"
    >
      <Box p={UI_SPACE.sm} style={{ borderBottom: "1px solid var(--border-subtle)" }}>
        <TextInput
          ref={inputRef}
          variant="unstyled"
          leftSection={<IconSearch size={16} aria-hidden="true" />}
          placeholder="Jump to feature, service, or console…"
          value={query}
          onChange={(e) => setQuery(e.currentTarget.value)}
          onKeyDown={handleKeyDown}
          rightSection={<Kbd size="xs">ESC</Kbd>}
          rightSectionWidth={48}
          px={UI_SPACE.sm}
          aria-label="Search commands"
        />
      </Box>
      <ScrollArea.Autosize mah={360} p={UI_SPACE.sm}>
        {filtered.length === 0 ? (
          <Text size="sm" c="dimmed" ta="center" py={UI_SPACE.lg}>
            No matching features for &ldquo;{query}&rdquo;.
          </Text>
        ) : (
          <Stack gap={2} role="listbox" aria-label="Features">
            {filtered.map((item, index) => {
              const active = index === activeIndex;
              const current = item.id === selectedId;
              return (
                <button
                  key={item.id}
                  type="button"
                  role="option"
                  aria-selected={active}
                  className="portal-cmdk-item"
                  data-active={active || undefined}
                  onMouseEnter={() => setActiveIndex(index)}
                  onClick={() => {
                    onSelect(item.id);
                    onClose();
                  }}
                >
                  <Group gap={UI_SPACE.sm} wrap="nowrap" miw={0}>
                    <Box c={active || current ? "var(--color-primary)" : "dimmed"} style={{ display: "flex", flexShrink: 0 }}>
                      {item.icon}
                    </Box>
                    <Text size="sm" fw={current ? 600 : 500} truncate>{item.name}</Text>
                    <Text size="xs" c="dimmed" truncate>{item.category}</Text>
                  </Group>
                  <Group gap={UI_SPACE.sm} wrap="nowrap" style={{ flexShrink: 0 }}>
                    {item.planned && <Badge size="xs" variant="light" color="gray">Soon</Badge>}
                    {current && <Badge size="xs" variant="light" color="olive">Current</Badge>}
                    <IconArrowRight size={14} aria-hidden="true" style={{ opacity: active ? 1 : 0.35 }} />
                  </Group>
                </button>
              );
            })}
          </Stack>
        )}
      </ScrollArea.Autosize>
      <Group
        justify="space-between"
        px={UI_SPACE.lg}
        py={UI_SPACE.sm}
        bg="var(--bg-surface-elevated)"
        style={{ borderTop: "1px solid var(--border-subtle)" }}
      >
        <Group gap={UI_SPACE.sm}>
          <Group gap={4}><Kbd size="xs">↑</Kbd><Kbd size="xs">↓</Kbd><Text size="xs" c="dimmed">Navigate</Text></Group>
          <Group gap={4}><Kbd size="xs">↵</Kbd><Text size="xs" c="dimmed">Open</Text></Group>
        </Group>
        <Text size="xs" c="dimmed" className="tabular-nums">{filtered.length} features</Text>
      </Group>
    </Modal>
  );
}
