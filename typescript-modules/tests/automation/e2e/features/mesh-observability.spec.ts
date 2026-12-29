import { expect, test } from "@playwright/test";
import { usePortal } from "../support/feature_fixture";

const portal = usePortal();

test.describe("mesh", () => {
  test("mesh: load the local cluster", async () => {
    await portal.open("mesh-observability");
    await portal.submit("Load cluster", /^\/api\/v1\/mesh/).catch(async () => {
      await portal.page.waitForLoadState("networkidle");
    });
    expect(portal.calls.filter((c) => /\/api\/v1\/mesh\/(?!settings)/.test(c)), "loading a cluster calls the mesh API").not.toEqual([]);
  });
  test("mesh: an empty Cluster ID is refused", async () => {
    await portal.open("mesh-observability");
    const input = portal.field(portal.page, "Cluster ID");
    await input.fill("");
    await portal.page.getByRole("button", { name: "Load cluster" }).click();
    await expect.soft(input, 'field "Cluster ID" is not shown as wrong').toHaveAttribute("aria-invalid", "true");
  });
});
