"use client";

import { useEffect, useState } from "react";
import { Alert } from "@mantine/core";
import { tracedFetch } from "../infra/observability/instrument/browser";
import { nextSession, NOTICE_KEY, SESSION_KEY } from "./session";

const NOTICES: Record<string, string> = {
  pending: "Your account is waiting for an administrator to approve it. Sign in again once it is approved.",
  failed: "Sign-in did not complete. Please try again.",
  unconfigured: "Sign-in with an identity provider is not configured on this portal.",
  unrevoked: "Signed out of this portal, but the platform session could not be revoked. Its token stays valid until it expires; ask an administrator to revoke it if this device is shared.",
  signout: "Signed out of this portal, but not of the identity provider. Close the browser to end that session."
};

/** Reports the outcome of the provider round trip and stores the session it produced. */
export function AuthNotice() {
  const [outcome, setOutcome] = useState<string | null>(null);
  useEffect(() => {
    const auth = new URLSearchParams(window.location.search).get("auth");
    const kept = window.sessionStorage.getItem(NOTICE_KEY);
    window.sessionStorage.removeItem(NOTICE_KEY);
    if (auth !== "ok") return setOutcome(kept ?? auth);
    void (async () => {
      const session = await nextSession(await tracedFetch("/auth/session", { method: "POST" }).catch(() => null), null);
      if (!session) return setOutcome("failed");
      window.localStorage.setItem(SESSION_KEY, JSON.stringify({ ...session, provider: true }));
      window.location.replace("/");
    })();
  }, []);
  const message = outcome && Object.hasOwn(NOTICES, outcome) ? NOTICES[outcome] : undefined;
  return message ? <Alert role="status" color="olive" mb={16}>{message}</Alert> : null;
}
