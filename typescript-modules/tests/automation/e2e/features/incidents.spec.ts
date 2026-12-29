import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "incident-management", "Incidents");

test("incidents: list API answers", async () => {
  await portal.open("incident-management", "Incidents");
  await portal.api("/api/v1/incidents");
});
test.fixme("incidents: declare, triage and resolve an incident", () => {
  // Blocked: the screen has no console or create form (marked planned in the portal).
});
