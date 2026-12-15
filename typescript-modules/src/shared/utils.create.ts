export const CREATE_OPTION_VALUE = "__create_new__";

export interface SelectItem {
  readonly value: string;
  readonly label: string;
}

export function withCreateOption(items: readonly SelectItem[], createLabel: string): readonly SelectItem[] {
  return [...items, { value: CREATE_OPTION_VALUE, label: createLabel }];
}

export function newValueError(value: string, existing: readonly string[]): string {
  const trimmed = value.trim();
  if (!trimmed) return "Enter a value.";
  return existing.some((e) => e.toLowerCase() === trimmed.toLowerCase()) ? "This value already exists." : "";
}

export function uniqueValues(...lists: readonly (readonly string[])[]): string[] {
  return [...new Set(lists.flat().filter(Boolean))];
}
