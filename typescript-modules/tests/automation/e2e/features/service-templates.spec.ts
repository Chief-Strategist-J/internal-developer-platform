import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "service-templates", "Service templates");

test("service templates: the template list and lineage load", async () => {
  await portal.open("service-templates", "Service templates");
  await portal.api("/api/v1/service-templates");
  await portal.api("/api/v1/service-templates/lineage");
});
test.fixme("service templates: create a service from a template", () => {
  // Blocked: GET /api/v1/service-templates answers 503, so the screen has no console and no form.
});
