/**
 * Blueprint: on-call card: primary, secondary, next shift, escalation lead and the pages of the last 7 days.
 * Invariants: unconfigured reads Not configured; covered only while a primary is on now; no phone numbers.
 */
"use client";

import { useCallback } from "react";
import { Box, Group, Stack, Text } from "@mantine/core";
import { IconCalendar, IconPhoneCall } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { PersonAvatar, personName, usePeople } from "../../../shared/ui/people";
import { Pill, useCardLoad, utcStamp, utcTime, WatchCard } from "../../../shared/ui/watch-card";
import { getOncallNow, type OncallNow, type Responder } from "../adapter/oncall.adapter";

const utcDay = (iso: string) => `${iso.slice(0, 10)} ${utcTime(iso)} UTC`;

function Line({ label, value }: Readonly<{ label: string; value: string }>) {
  return (
    <Group justify="space-between" wrap="nowrap" gap={8}>
      <Text className="watch-row" c="dimmed">{label}</Text>
      <Text className="watch-row" fw={600} ta="right">{value}</Text>
    </Group>
  );
}

function Body({ data, token, onOpen }: Readonly<{ data: OncallNow; token: string; onOpen?: () => void }>) {
  const people = usePeople(token);
  const who = (r: Responder | null) => (r ? r.name || personName(people, r.userId ?? "") : "None");
  const person = (r: Responder | null, role: string) => {
    const subject = people.find((p) => p.subject === r?.userId || p.userId === r?.userId)?.subject ?? who(r);
    return (
      <Group component="li" gap={8} wrap="nowrap">
        <PersonAvatar people={people} subject={subject} token={token} size={26} />
        <Box miw={0}>
          <Text className="watch-row" truncate>{who(r)}</Text>
          <Text className="watch-sub">{role}</Text>
        </Box>
      </Group>
    );
  };
  const delay = data.secondaryDelayMinutes === null ? "" : ` · after ${data.secondaryDelayMinutes} min`;
  return (
    <Stack gap={10}>
      {!data.configured && <Text size="sm" c="dimmed">Not configured. Choose an on-call provider in the schedule.</Text>}
      {data.configured && (
        <>
          <Stack component="ul" gap={12} m={0} p={0} style={{ listStyle: "none" }} aria-label="Responders">
            {person(data.primary, "Primary")}
            {person(data.secondary, `Secondary${delay}`)}
            {person(data.escalationLead, "Escalation lead")}
          </Stack>
          <Line label="Next shift" value={data.nextShiftStart ? utcDay(data.nextShiftStart) : "Unknown"} />
          <Line label="Pages, last 7 days" value={data.pagesLast7Days === null ? "Unknown" : String(data.pagesLast7Days)} />
          <Line label={`At night (${data.quietStart}–${data.quietEnd} ${data.timeZone})`} value={data.pagesAtNight === null ? "Unknown" : String(data.pagesAtNight)} />
        </>
      )}
      {onOpen && <AppButton compact intent="secondary" className="watch-button" leftSection={<IconCalendar size={14} aria-hidden="true" />} onClick={onOpen}>View schedule</AppButton>}
    </Stack>
  );
}

export function OncallCard({ token, baseUrl, onOpen }: Readonly<{ token: string; baseUrl: string; onOpen?: () => void }>) {
  const load = useCardLoad(["oncall.card:1", baseUrl, token].join("|"), useCallback(() => getOncallNow(baseUrl, token), [baseUrl, token]));
  return (
    <WatchCard
      size="tall"
      {...(onOpen ? { setUp: { label: "Set up on call", onClick: onOpen } } : {})}
      title="On call"
      icon={<IconPhoneCall size={16} color="var(--mantine-color-teal-4)" aria-hidden="true" />}
      load={load}
      sub={(d) => [d.provider === "PAGERDUTY_SYNC" ? "From PagerDuty" : d.provider === "NATIVE" ? "Platform rota" : "No provider",
        d.primary?.until ? `hands off ${utcStamp(d.primary.until)}` : ""].filter(Boolean).join(" · ")}
      badge={(d) =>
        d.configured ? <Pill tone={d.covered ? "green" : "red"} icon={d.covered ? "check" : "warn"}>{d.covered ? "Covered" : "Gap"}</Pill> : <Pill tone="gray">Not configured</Pill>
      }
      asOf={(d) => d.asOf}
    >
      {(d) => <Body data={d} token={token} onOpen={onOpen} />}
    </WatchCard>
  );
}
