/**
 * Role: expiry and renewal rules of the portal session.
 * Invariant: a failed renewal never ends a session that has not expired.
 */
export interface Session {
  readonly token: string;
  readonly until: number;
}

export const RENEW_EARLY_MS = 60_000;

export function jwtExpiryMs(issued: string, fallback: number): number {
  try {
    const part = issued.split(".")[1];
    if (!part) return fallback;
    const payload = JSON.parse(atob(part.replaceAll("-", "+").replaceAll("_", "/"))) as { exp?: number };
    return typeof payload.exp === "number" ? Math.min(fallback, payload.exp * 1000) : fallback;
  } catch {
    return fallback;
  }
}

/** The session to hold after a sign-in response; null means there is none left. */
export async function nextSession(res: Response | null, current: Session | null): Promise<Session | null> {
  const body = res?.ok ? await res.json().catch(() => null) as { data?: { accessToken?: string; token?: string; expiresIn?: number } } | null : null;
  const issued = body?.data?.accessToken ?? body?.data?.token;
  if (issued) {
    const until = jwtExpiryMs(issued, Date.now() + (body?.data?.expiresIn ?? 3600) * 1000);
    if (until > Date.now()) return { token: issued, until };
  }
  return current && current.until > Date.now() ? current : null;
}

/** Renews RENEW_EARLY_MS before expiry, but never sooner than that after the last attempt unless expiry comes first. */
export function renewDelayMs(until: number, now: number): number {
  const left = Math.max(until - now, 0);
  return Math.max(left - RENEW_EARLY_MS, Math.min(RENEW_EARLY_MS, left));
}
