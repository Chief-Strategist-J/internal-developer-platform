/**
 * ================================================================================
 * BDD SEQUENTIAL E2E JOURNEY RUNNER (@e2e @sequential-journey @critical)
 * ================================================================================
 * Rule references:
 * - TS-01 / TS-03: Runs against live Next.js portal and Go backend with real auth.
 * - TS-05: Synthetic unique IDs per journey execution.
 * - TS-07: Zero blind sleeps; bounded Playwright polling only.
 * - TS-09: Test names cite verified rule IDs.
 * ================================================================================
 */

import { test } from "@playwright/test";
import { PortalJourneySteps } from "../step-definitions/portal_journey_steps";
import { JourneyContext } from "../support/journey_context";

test.describe("@e2e @sequential-journey @critical Portal All-Modules BDD Journey", () => {
  test.describe.configure({ mode: "serial" });

  test("[TS-01][TS-03][TS-05][TS-07] Full sequential user journey across all 28 modules and real API flows", async ({
    page,
    request
  }) => {
    const context = new JourneyContext();
    const steps = new PortalJourneySteps(page, request, context);

    await test.step("Given the portal is loaded cleanly without console or page errors", async () => {
      await steps.givenPortalLoadedCleanly();
    });

    await test.step("When the user signs in via the portal header", async () => {
      await steps.whenUserSignsIn();
    });

    await test.step("When the user navigates sequentially through all 28 modules with pixel-locked header and status height", async () => {
      await steps.whenUserNavigatesAllModulesSequentially();
    });

    await test.step("When the user registers a synthetic service in Service Catalog and verifies API persistence", async () => {
      await steps.whenUserRegistersSyntheticService();
    });

    await test.step("When the user exercises Cluster Overview tabs without overflow", async () => {
      await steps.whenUserExercisesClusterOverviewTabs();
    });

    await test.step("When the user exercises Automated Rollback tabs cleanly", async () => {
      await steps.whenUserExercisesAutomatedRollback();
    });

    await test.step("When the user adds a synthetic Master Data entry and verifies persistence across reload", async () => {
      await steps.whenUserAddsMasterDataEntry();
    });

    await test.step("When the user checks validation boundary on empty required fields", async () => {
      await steps.whenUserTestsValidationBoundary();
    });

    await test.step("When the user toggles dark mode and signs out cleanly", async () => {
      await steps.whenUserTogglesThemeAndSignsOut();
      steps.assertZeroRuntimeErrors();
    });
  });
});
