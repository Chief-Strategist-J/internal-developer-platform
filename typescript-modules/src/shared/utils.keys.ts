/** One unique key per attempt (idempotency keys, request ids). `crypto.randomUUID` only exists in secure contexts, so plain-http dev hosts fall back. */
export function newIdempotencyKey(): string {
  const c = typeof globalThis !== "undefined" ? globalThis.crypto : undefined;
  if (c && typeof c.randomUUID === "function") return c.randomUUID();
  const bytes = new Uint8Array(16);
  if (c && typeof c.getRandomValues === "function") c.getRandomValues(bytes);
  // shortcut: Math.random is not secret-grade; only reached on non-secure dev hosts without Web Crypto, where the key only needs to be unique.
  else for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(Math.random() * 256);
  bytes[6] = (bytes[6]! & 0x0f) | 0x40;
  bytes[8] = (bytes[8]! & 0x3f) | 0x80;
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

/** One key per attempt id: the same id reuses its key (a retry), `store.delete(id)` starts a fresh attempt (success or changed inputs). */
export function keyForAttempt(store: Map<string, string>, id: string): string {
  const existing = store.get(id);
  if (existing) return existing;
  const fresh = newIdempotencyKey();
  store.set(id, fresh);
  return fresh;
}
