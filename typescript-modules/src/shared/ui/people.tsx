"use client";

import { useEffect, useState } from "react";
import { Group, Text, type AvatarProps } from "@mantine/core";
import { authHeaders } from "../utils.live";
import { fetchAllPages } from "../utils.pages";
import { AppSelect, type AppSelectProps } from "./inputs";
import { MemberAvatar } from "./member-avatar";

const IDENTITY = "/api/v1/identity";

export interface Person {
  readonly userId: string;
  readonly subject: string;
  readonly displayName: string;
  readonly active: boolean;
  readonly hasPhoto: boolean;
}

const pending = new Map<string, Promise<readonly Person[]>>();

// shortcut: loads the whole tenant directory; resolve by batch of subjects when tenants get large.
function loadPeople(token: string): Promise<readonly Person[]> {
  let load = pending.get(token);
  if (!load) {
    load = fetchAllPages(`${IDENTITY}/directory`, { headers: authHeaders(token), cache: "no-store" })
      .then(({ response, body }) => (response.ok ? ((body?.data ?? []) as Person[]) : []))
      .catch(() => [])
      .finally(() => pending.delete(token));
    pending.set(token, load);
  }
  return load;
}

export function usePeople(token: string): readonly Person[] {
  const [people, setPeople] = useState<readonly Person[]>([]);
  useEffect(() => {
    let live = true;
    if (token) void loadPeople(token).then((next) => live && setPeople(next));
    return () => {
      live = false;
    };
  }, [token]);
  return people;
}

/** Display name of a token subject, or the subject itself when no member matches. */
export function personName(people: readonly Person[], subject: string): string {
  return people.find((p) => p.subject === subject)?.displayName || subject;
}

export function PersonAvatar({ people, subject, token, size = "sm" }: Readonly<{ people: readonly Person[]; subject: string; token: string; size?: AvatarProps["size"] }>) {
  const person = people.find((p) => p.subject === subject);
  const photoUrl = person?.hasPhoto ? `${IDENTITY}/members/${encodeURIComponent(person.userId)}/photo` : undefined;
  return <MemberAvatar name={personName(people, subject)} token={token} photoUrl={photoUrl} size={size} />;
}

/** Avatar and name, inline so it can sit inside a sentence. */
export function PersonName({ people, subject, token }: Readonly<{ people: readonly Person[]; subject: string; token: string }>) {
  return (
    <Group component="span" display="inline-flex" gap={6} wrap="nowrap" title={subject} style={{ verticalAlign: "middle" }}>
      <PersonAvatar people={people} subject={subject} token={token} />
      <span>{personName(people, subject)}</span>
    </Group>
  );
}

/** Searchable picker of active members; the value is the member's token subject. */
export function PeoplePicker({ token, value, onChange, ...rest }: Readonly<Omit<AppSelectProps, "data" | "value" | "onChange"> & { token: string; value: string; onChange: (subject: string) => void }>) {
  const people = usePeople(token);
  const data = people.filter((p) => p.active).map((p) => ({ value: p.subject, label: p.displayName || p.subject }));
  return (
    <AppSelect
      placeholder="Choose a person"
      {...rest}
      searchable
      data={data}
      value={value || null}
      onChange={(next) => onChange(next ?? "")}
      leftSection={value ? <PersonAvatar people={people} subject={value} token={token} size="xs" /> : undefined}
      renderOption={({ option }) => (
        <Group gap={8} wrap="nowrap">
          <PersonAvatar people={people} subject={option.value} token={token} />
          <Text size="sm">{option.label}</Text>
        </Group>
      )}
    />
  );
}
