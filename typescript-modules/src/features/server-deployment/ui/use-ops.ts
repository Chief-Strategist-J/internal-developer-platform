"use client";

import { useCallback, useMemo, useState } from "react";
import { ServerDeploymentHttpAdapter } from "../adapter/server-deployment.adapter";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";

export function useOpsAdapter(baseUrl: string, token: string): ServerDeploymentOpsAdapter {
  return useMemo(() => new ServerDeploymentOpsAdapter(new ServerDeploymentHttpAdapter(baseUrl, token)), [baseUrl, token]);
}

export interface OpsFeedback {
  busy: Record<string, boolean>;
  error: string | null;
  notice: string | null;
  clear: () => void;
  run: <T>(scope: string, work: () => Promise<T>, successMessage?: string) => Promise<T | undefined>;
}

/** Lightweight scoped loading/error/notice state for operational panels. */
export function useOpsFeedback(): OpsFeedback {
  const [busy, setBusy] = useState<Record<string, boolean>>({});
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const clear = useCallback(() => {
    setError(null);
    setNotice(null);
  }, []);

  const run = useCallback(async <T,>(scope: string, work: () => Promise<T>, successMessage?: string): Promise<T | undefined> => {
    setBusy((prev) => ({ ...prev, [scope]: true }));
    setError(null);
    setNotice(null);
    try {
      const result = await work();
      if (successMessage) setNotice(successMessage);
      return result;
    } catch (e) {
      setError((e as Error).message);
      return undefined;
    } finally {
      setBusy((prev) => ({ ...prev, [scope]: false }));
    }
  }, []);

  return { busy, error, notice, clear, run };
}
