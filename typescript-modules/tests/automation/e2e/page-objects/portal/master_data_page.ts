/**
 * ================================================================================
 * MASTER DATA PAGE OBJECT
 * ================================================================================
 * Drives browser-stored dropdown suggestion lists inside the unified FeaturePage
 * shell for Administration / Master data.
 * ================================================================================
 */

import { expect, type Page } from "@playwright/test";
import { TEST_PARAMS } from "../../support/journey_context";
import { BasePage } from "../base_page";

export class MasterDataPageObject extends BasePage {
  public constructor(page: Page) {
    super(page);
  }

  public async addApproverRoleSuggestion(value: string): Promise<void> {
    const input = this.page.getByRole("textbox", { name: "Approver roles", exact: true });
    await expect(input).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    await input.fill(value);
    await input.press("Enter");
    await expect(this.page.getByText(value, { exact: true })).toBeVisible({
      timeout: TEST_PARAMS.pollTotalTimeoutMs
    });
  }
}
