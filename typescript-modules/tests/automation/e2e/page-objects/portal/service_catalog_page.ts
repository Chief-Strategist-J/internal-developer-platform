/**
 * ================================================================================
 * SERVICE CATALOG PAGE OBJECT
 * ================================================================================
 * Drives service catalog filtering, live registration form submission, and table
 * verification using accessible labels and roles.
 * ================================================================================
 */

import { expect, type Page } from "@playwright/test";
import { TEST_PARAMS } from "../../support/journey_context";
import { BasePage } from "../base_page";

export class ServiceCatalogPage extends BasePage {
  public constructor(page: Page) {
    super(page);
  }

  public async registerService(input: {
    readonly id: string;
    readonly name: string;
    readonly ownerEmail: string;
  }): Promise<void> {
    await this.page.getByRole("textbox", { name: "Service ID" }).fill(input.id);
    await this.page.getByRole("textbox", { name: "Display name" }).fill(input.name);
    await this.page.getByRole("textbox", { name: "Owner email" }).fill(input.ownerEmail);
    const submit = this.page.getByRole("button", { name: "Register", exact: true });
    await expect(submit).toBeEnabled({ timeout: TEST_PARAMS.pollTotalTimeoutMs });
    await submit.click();
  }

  public async assertServiceVisibleInTable(serviceId: string, serviceName: string): Promise<void> {
    const filter = this.page.getByRole("textbox", { name: "Filter services" });
    await filter.fill(serviceId);
    await expect(this.page.getByRole("cell", { name: serviceId })).toBeVisible({
      timeout: TEST_PARAMS.pollTotalTimeoutMs
    });
    await expect(this.page.getByRole("cell", { name: serviceName })).toBeVisible({
      timeout: TEST_PARAMS.pollTotalTimeoutMs
    });
  }
}
