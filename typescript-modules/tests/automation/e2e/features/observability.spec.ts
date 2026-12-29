import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "centralized-observability", "Observability");

test("observability: log query API answers", async () => {
  await portal.open("centralized-observability", "Observability");
  await portal.api("/api/v1/observability/logs");
});

test("observability: every browser trace and log upload is accepted", async () => {
  const failed: string[] = [];
  const seen: number[] = [];
  const listen = (response: import("@playwright/test").Response) => {
    const { pathname } = new URL(response.url());
    if (!pathname.startsWith("/telemetry/")) return;
    seen.push(response.status());
    if (response.status() >= 400) failed.push(`${response.status()} ${pathname}`);
  };
  portal.page.on("response", listen);
  for (const id of ["policy-as-code", "identity-integration", "cost-allocation", "slo-management", "platform-audit-trail", "image-security", "secrets-management"]) {
    await portal.open(id);
    await portal.page.waitForTimeout(3000);
  }
  portal.page.off("response", listen);
  expect(seen.length).toBeGreaterThan(0);
  expect(failed, "relay returns 502 upstream_status_400: the collector rejects the batch").toEqual([]);
});
test.fixme("observability: search logs and traces on screen", () => {
  // Blocked: the screen has no console or search form.
});
