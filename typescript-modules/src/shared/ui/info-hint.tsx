"use client";

import React from "react";
import { ActionIcon, Group, Popover, Text } from "@mantine/core";
import { IconInfoCircle } from "@tabler/icons-react";

export function InfoHint({ subject, text }: { subject: string; text: string }) {
  return (
    <Popover width="min(280px, calc(100vw - 24px))" position="bottom-start" withArrow shadow="none" trapFocus returnFocus closeOnEscape>
      <Popover.Target>
        <ActionIcon variant="subtle" size="xs" type="button" aria-label={`About ${subject}`}>
          <IconInfoCircle size={14} aria-hidden="true" />
        </ActionIcon>
      </Popover.Target>
      <Popover.Dropdown>
        <Text size="sm">{text}</Text>
      </Popover.Dropdown>
    </Popover>
  );
}

export function LabelWithHint({ label, hint }: { label: string; hint: string }) {
  return (
    <Group component="span" gap={4} wrap="nowrap" style={{ display: "inline-flex" }}>
      {label}
      <InfoHint subject={label} text={hint} />
    </Group>
  );
}
