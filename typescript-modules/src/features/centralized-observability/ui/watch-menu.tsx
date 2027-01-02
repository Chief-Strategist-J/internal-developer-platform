/**
 * Blueprint: the left menu of the reliability overview: links to the existing screens, saved views, the signed-in member.
 * Invariants: no screen is duplicated here; each item opens the one that already exists.
 */
"use client";

import type { ReactNode } from "react";
import { Box, Group, NavLink, Text } from "@mantine/core";
import { IconActivity, IconAlertTriangle, IconCalendar, IconDeviceFloppy, IconGauge, IconHome, IconServer, IconSettings, IconTrash, IconUsers, IconWorld } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { PersonAvatar, usePeople } from "../../../shared/ui/people";
import type { SavedView } from "../models/overview.model";

function claimsOf(token: string): { sub?: string; email?: string } {
  try {
    return JSON.parse(atob((token.split(".")[1] ?? "").replaceAll("-", "+").replaceAll("_", "/"))) as { sub?: string; email?: string };
  } catch {
    return {};
  }
}

interface Props {
  readonly token: string;
  readonly views: readonly SavedView[];
  readonly viewId: string;
  readonly onPick: (id: string) => void;
  readonly onSave: () => void;
  readonly onDelete: () => void;
  readonly onOpenTab?: (tab: string) => void;
  readonly onStatusPages: () => void;
  readonly onSettings: () => void;
}

function Item({ icon: Icon, label, active, href, onClick }: Readonly<{ icon: typeof IconHome; label: string; active?: boolean; href?: string; onClick?: () => void }>) {
  const common = { label, active, className: "watch-nav", leftSection: <Icon size={15} aria-hidden="true" />, "aria-current": active ? ("page" as const) : undefined };
  return href ? <NavLink component="a" href={href} {...common} /> : <NavLink component="button" type="button" onClick={onClick} {...common} />;
}

export function WatchMenu({ token, views, viewId, onPick, onSave, onDelete, onOpenTab, onStatusPages, onSettings }: Props): ReactNode {
  const people = usePeople(token);
  const claims = claimsOf(token);
  const subject = claims.sub ?? "";
  // The directory name when the signed-in subject is a member, else what the token itself says.
  const member = people.find((p) => p.subject === subject)?.displayName || claims.email || "";
  const view = views.find((v) => v.id === viewId);
  return (
    <Box component="nav" aria-label="Overview menu" className="watch-menu">
      <Group gap={8} wrap="nowrap" px={8} mb={12}>
        <IconActivity size={18} aria-hidden="true" />
        <Text size="sm" fw={600}>Observability</Text>
      </Group>
      <Item icon={IconHome} label="Overview" active onClick={() => { if (viewId) onPick(""); }} />
      {onOpenTab && <Item icon={IconActivity} label="Monitors" onClick={() => onOpenTab("health-diagnostics")} />}
      <Item icon={IconAlertTriangle} label="Incidents" href="#incident-management" />
      <Item icon={IconWorld} label="Status pages" onClick={onStatusPages} />
      <Item icon={IconUsers} label="On call" href="#incident-management" />
      {onOpenTab && <Item icon={IconServer} label="Hosts" onClick={() => onOpenTab("servers-agents")} />}
      <Item icon={IconGauge} label="SLOs" href="#slo-management" />
      {views.length > 0 && <Text className="watch-sub" px={8} mt={16} mb={4}>Saved views</Text>}
      {views.map((v) => (
        <Group key={v.id} gap={2} wrap="nowrap">
          <Box style={{ flex: 1, minWidth: 0 }}><Item icon={IconCalendar} label={v.name} active={v.id === viewId} onClick={() => onPick(v.id)} /></Box>
          {v === view && <AppButton compact intent="secondary" aria-label={`Delete view ${v.name}`} confirmMessage={`Delete the saved view ${v.name}.`} confirmLabel="Delete" onClick={onDelete}><IconTrash size={14} aria-hidden="true" /></AppButton>}
        </Group>
      ))}
      <Item icon={IconDeviceFloppy} label="Save view" onClick={onSave} />
      <Box mt="auto" pt={16}>
        <Item icon={IconSettings} label="Settings" onClick={onSettings} />
        {member && (
          <Group gap={8} wrap="nowrap" px={8} mt={8}>
            <PersonAvatar people={people} subject={people.some((p) => p.subject === subject) ? subject : member} token={token} />
            <Text className="watch-row" truncate title={member}>{member}</Text>
          </Group>
        )}
      </Box>
    </Box>
  );
}
