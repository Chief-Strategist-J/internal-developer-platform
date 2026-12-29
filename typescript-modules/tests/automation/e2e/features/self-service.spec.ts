import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "self-service-provisioning", "Self-service");

const open = () => portal.open("self-service-provisioning", "Self-service");

test("self-service: cluster list in UI is backed by the API", async () => {
  await open();
  await portal.api("/api/v1/clusters");
});

for (const button of ["Save GCP connection", "Provision cluster", "Provision cloud resource"]) {
  test(`self-service: "${button}" refuses empty`, async () => { await open(); await portal.rejects(button); });
}
test.fixme("self-service: save GCP connection and provision a GKE cluster", () => {
  // Blocked: no Google Cloud connection or credential is configured (GET /api/v1/clusters/gcp-connection is 404).
});
test.fixme("self-service: provision workload identity, validate posture, reconcile ledger", () => {
  // Blocked for the same reason; "Reconcile ledger" also acts on workloads this test did not create.
});
