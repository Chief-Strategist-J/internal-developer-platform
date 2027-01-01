import type { OrgPerson } from "../adapter/identity-integration.adapter";

export interface OrgRow {
  readonly person: OrgPerson;
  readonly depth: number;
}

export const nameOf = (p: OrgPerson) => p.displayName || p.email;

/** People of one group ordered under their managers; a manager outside the group makes a root. */
export function orgRows(group: readonly OrgPerson[]): OrgRow[] {
  const ids = new Set(group.map((p) => p.id));
  const walk = (managerId: string, depth: number): OrgRow[] =>
    group
      .filter((p) => (ids.has(p.profile.managerId) ? p.profile.managerId : "") === managerId)
      .flatMap((person) => [{ person, depth }, ...walk(person.id, depth + 1)]);
  return walk("", 0);
}

/** The chain from the top of the organisation down to the person. */
export function reportingLine(people: readonly OrgPerson[], id: string): OrgPerson[] {
  const byId = new Map(people.map((p) => [p.id, p]));
  const line: OrgPerson[] = [];
  for (let next = byId.get(id); next && !line.includes(next); next = byId.get(next.profile.managerId)) line.unshift(next);
  return line;
}
