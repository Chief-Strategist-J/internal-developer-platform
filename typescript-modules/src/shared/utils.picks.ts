export interface PickCheck { value: unknown; offered: boolean; listLoaded: boolean; listError: string; recentlyCreated: ReadonlySet<string> }

/** A chosen value is cleared only when its list loaded without error, no longer offers it, and it was not just created in this session. */
export function shouldClearPick(c: PickCheck): boolean {
  if (typeof c.value !== "string" || c.value === "") return false;
  if (!c.listLoaded || c.listError) return false;
  return !c.offered && !c.recentlyCreated.has(c.value);
}

/** A derived (non-read-only) field is filled from its parent only while the user has not typed in it or it is empty. */
export function shouldFillDerived(current: unknown, touched: boolean): boolean {
  return !touched || current === "" || current === undefined || current === null;
}
