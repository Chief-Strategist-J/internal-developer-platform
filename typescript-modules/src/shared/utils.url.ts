/** Only http(s) links become clickable; anything else is shown as plain text. */
export function safeHttpUrl(value: string): string | null {
  if (!value || !URL.canParse(value)) return null;
  const url = new URL(value);
  return url.protocol === "http:" || url.protocol === "https:" ? url.href : null;
}
