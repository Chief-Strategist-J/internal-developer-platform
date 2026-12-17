/**
 * ================================================================================
 * STATUS TIMELINE COMPONENT OBJECT (COLLAPSED PIXEL LOCK & EXPANDABLE DETAILS)
 * ================================================================================
 * Verifies the unified collapsed status band (`data-testid="feature-status-card"`)
 * maintains exact height parity across pages and expands cleanly via ARIA roles.
 * ================================================================================
 */

import { expect, type Locator, type Page } from "@playwright/test";
import { TEST_PARAMS } from "../../support/journey_context";
import { measureLocatorBox, type BoxGeometry } from "../base_page";

export class StatusTimelineComponent {
  private readonly page: Page;

  public constructor(page: Page) {
    this.page = page;
  }

  public statusCard(): Locator {
    return this.page.getByTestId("feature-status-card");
  }

  public shimmer(): Locator {
    return this.page.getByTestId("status-shimmer");
  }

  public detailsToggle(): Locator {
    return this.statusCard().getByRole("button", { name: /^(Details|Hide)$/ });
  }

  public async waitUntilLoaded(): Promise<void> {
    await expect(this.statusCard()).toBeVisible({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    await expect(this.shimmer()).toHaveCount(0, { timeout: TEST_PARAMS.pollTotalTimeoutMs });
  }

  public async measureStatusGeometry(): Promise<BoxGeometry> {
    await this.waitUntilLoaded();
    return measureLocatorBox(this.statusCard());
  }

  public async toggleDetails(): Promise<void> {
    await this.detailsToggle().click();
  }
}
