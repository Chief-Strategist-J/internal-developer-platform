/**
 * Role: expiry and renewal rules of the portal session.
 * Invariant: a failed renewal never ends a session that has not expired.
 */
export interface Session {
  readonly token: string;
  readonly until: number;
  /** Signed in through the identity provider. */
  readonly provider?: boolean;
  /** A renewal was already attempted for this session. */
  readonly tried?: boolean;
}

export const RENEW_EARLY_MS = 60_000;
export const SESSION_KEY = "idp-session";
/** The portal server route that renews a provider session with its HttpOnly refresh token. */
export const RENEW_URL = "/auth/renew";
/** A sign-out notice kept across the trip to the provider. */
export const NOTICE_KEY = "idp-notice";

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
    const until = jwtExpiryMs(issued, body?.data?.expiresIn ? Date.now() + body.data.expiresIn * 1000 : Infinity);
    if (Number.isFinite(until) && until > Date.now()) return { token: issued, until };
  }
  return current && current.until > Date.now() ? current : null;
}

/** Renews RENEW_EARLY_MS before expiry, but never sooner than that after the last attempt unless expiry comes first. */
export function renewDelayMs(until: number, now: number): number {
  const left = Math.max(until - now, 0);
  return Math.max(left - RENEW_EARLY_MS, Math.min(RENEW_EARLY_MS, left));
}

/** What a provider session needs now; one renewal attempt per session, so a failed renewal cannot loop. */
export function providerStep(held: Session | null, now: number): "adopt" | "redirect" | "wait" | "end" {
  if (!held || (held.tried && held.until <= now)) return "end";
  if (held.until - RENEW_EARLY_MS > now) return "adopt";
  return held.tried ? "wait" : "redirect";
}
