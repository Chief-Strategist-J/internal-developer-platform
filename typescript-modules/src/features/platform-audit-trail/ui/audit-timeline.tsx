"use client";

import React, { useState } from "react";
import { Badge, Code, Group, Stack, Text, ThemeIcon } from "@mantine/core";
import { IconArrowRight, IconChevronDown, IconChevronRight, IconCreditCard, IconFileText, IconFolder, IconPlugConnected, IconRocket, IconServer, IconShield, IconUserCog, IconUsers } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { PersonName, type Person } from "../../../shared/ui/people";
import { AppButton } from "../../../shared/ui/action-button";
import { AuditEventView } from "../adapter/platform-audit-trail.adapter";

const CATEGORY_ICON: Record<string, typeof IconFileText> = {
  members: IconUsers,
  roles: IconUserCog,
  security: IconShield,
  deployments: IconRocket,
  infrastructure: IconServer,
  connectors: IconPlugConnected,
  billing: IconCreditCard,
  workspace: IconFolder
};

const OUTCOME_COLOR: Record<string, string> = {
  failure: THEME_STATUS_COLOR.danger,
  denied: THEME_STATUS_COLOR.warn
};

function dayLabel(date: Date): string {
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (date.toDateString() === today.toDateString()) return "Today";
  if (date.toDateString() === yesterday.toDateString()) return "Yesterday";
  return date.toLocaleDateString(undefined, { dateStyle: "medium" });
}

const show = (value: unknown): string => (typeof value === "string" ? value : JSON.stringify(value));

function Changes({ before, after }: Readonly<{ before?: Record<string, unknown>; after?: Record<string, unknown> }>) {
  const keys = [...new Set([...Object.keys(before ?? {}), ...Object.keys(after ?? {})])];
  return (
    <>
      {keys.map((key) => (
        <Group key={key} gap={UI_SPACE.sm} wrap="wrap">
          {keys.length > 1 && <Text size="xs" c="dimmed">{key}</Text>}
          {before && key in before ? <Text size="xs" c="dimmed" td="line-through">{show(before[key])}</Text> : <Text size="xs" c="dimmed">New</Text>}
          <IconArrowRight size={12} aria-label="changed to" />
          {after && key in after ? <Badge size="sm" variant="light" color={THEME_STATUS_COLOR.neutral} tt="none">{show(after[key])}</Badge> : <Text size="xs" c="dimmed">Removed</Text>}
        </Group>
      ))}
    </>
  );
}

function AuditRow({ event, people, token }: Readonly<{ event: AuditEventView; people: readonly Person[]; token: string }>) {
  const [open, setOpen] = useState(false);
  const { actor, action, target, outcome, category, sensitive, before, after } = event.data;
  const Icon = CATEGORY_ICON[category ?? ""] ?? IconFileText;
  const Chevron = open ? IconChevronDown : IconChevronRight;
  const time = new Date(event.time);
  return (
    <Group align="flex-start" wrap="nowrap" gap={UI_SPACE.sm}>
      <ThemeIcon variant="light" radius="xl" color={sensitive ? THEME_STATUS_COLOR.warn : THEME_STATUS_COLOR.neutral} aria-hidden="true"><Icon size={14} /></ThemeIcon>
      <Stack gap={4} flex={1} miw={0}>
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Text size="sm" component="div" style={{ overflowWrap: "anywhere" }}>
            <Text span fw={600}><PersonName people={people} subject={actor.subject_id} token={token} /></Text>{" "}
            <Text span c="dimmed">{action.verb.replaceAll("_", " ")} {target.type.replaceAll("_", " ")} {target.resource_id}</Text>
          </Text>
          <Text size="xs" c="dimmed" className="tabular-nums" title={time.toISOString()} style={{ whiteSpace: "nowrap" }}>{time.toLocaleTimeString(undefined, { timeStyle: "short" })}</Text>
        </Group>
        <Group gap={UI_SPACE.sm} wrap="wrap">
          <Changes before={before} after={after} />
          <Text size="xs" c="dimmed">{action.service || event.source}</Text>
          {sensitive && <Badge size="xs" variant="light" color={THEME_STATUS_COLOR.warn}>Sensitive</Badge>}
          {outcome.status !== "success" && <Badge size="xs" variant="light" color={OUTCOME_COLOR[outcome.status] ?? THEME_STATUS_COLOR.neutral}>{outcome.status}</Badge>}
          <Badge size="xs" variant="outline" color={event.tier === 0 ? THEME_STATUS_COLOR.active : THEME_STATUS_COLOR.neutral}>Tier {event.tier}</Badge>
          {event.redacted && <Badge size="xs" variant="light" color={THEME_STATUS_COLOR.pending}>Redacted</Badge>}
          <AppButton compact intent="subtle" ml="auto" aria-expanded={open} rightSection={<Chevron size={12} aria-hidden="true" />} onClick={() => setOpen(!open)}>Raw event</AppButton>
        </Group>
        {open && <Code block>{JSON.stringify(event, null, 2)}</Code>}
      </Stack>
    </Group>
  );
}

export function AuditTimeline({ events, people, token }: Readonly<{ events: readonly AuditEventView[]; people: readonly Person[]; token: string }>) {
  return (
    <Stack gap={UI_SPACE.sm}>
      {events.map((event, index) => {
        const day = dayLabel(new Date(event.time));
        const first = index === 0 || day !== dayLabel(new Date(events[index - 1]!.time));
        return (
          <React.Fragment key={event.id}>
            {first && <Badge variant="light" color={THEME_STATUS_COLOR.neutral} tt="none" w="fit-content">{day}</Badge>}
            <AuditRow event={event} people={people} token={token} />
          </React.Fragment>
        );
      })}
    </Stack>
  );
}
