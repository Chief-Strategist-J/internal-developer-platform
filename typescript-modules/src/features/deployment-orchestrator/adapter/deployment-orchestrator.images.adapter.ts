import { httpError } from "../../../shared/errors/problem";
import { err, ok, Result } from "../../../shared/client-kernel/index";
import type { LiveWorkload, NodeImage } from "../models/deployment-orchestrator.deployed.model";

async function call<T>(url: string, method: string, token: string, fallback: string): Promise<Result<T, Error>> {
  try {
    const response = await fetch(url, { method, headers: { "Authorization": `Bearer ${token}` } });
    const body = (response.status === 204 ? {} : await response.json().catch(() => ({}))) as { data?: T; detail?: string; title?: string };
    if (!response.ok) return err(httpError(response.status, body, body.detail ?? body.title ?? `${fallback}: HTTP ${response.status}`));
    return ok(body.data as T);
  } catch (e) {
    return err(e instanceof Error ? e : new Error(String(e)));
  }
}

export const listWorkloads = (base: string, token: string) =>
  call<{ workloads: LiveWorkload[] }>(`${base}/api/v1/deployments/workloads`, "GET", token, "Could not read what is running");
export const listImages = (base: string, token: string) =>
  call<{ images: NodeImage[] }>(`${base}/api/v1/deployments/images`, "GET", token, "Could not read the images");
export const teardownWorkload = (base: string, namespace: string, name: string, token: string) =>
  call<void>(`${base}/api/v1/deployments/workloads?${new URLSearchParams({ namespace, name }).toString()}`, "DELETE", token, "Tear down failed");
export const deleteRunImage = (base: string, runId: string, token: string) =>
  call<void>(`${base}/api/v1/deployments/${encodeURIComponent(runId)}/image`, "DELETE", token, "Delete failed");
