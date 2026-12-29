import { expect, test } from "@playwright/test";
import { screenBasics, stamp, usePortal } from "../support/feature_fixture";

const portal = usePortal();
screenBasics(portal, "health-checks", "Health checks");

test.fixme("health checks: configure a check and see a target turn healthy", () => {
  // Blocked: the screen has no console or create form, only settings and the guide.
});
