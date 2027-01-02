import { ServiceTemplatesOverview } from "../../features/service-templates/ui/service-templates.overview";
import { SelfServiceOverview } from "../../features/self-service-provisioning/ui/self-service-provisioning.overview";
import { ServiceCatalogOverview } from "../../features/service-catalog/ui/service-catalog.overview";
import { DeveloperPortalOverview } from "../../features/developer-portal/ui/developer-portal.overview";
import { CostOverview } from "../../features/cost-allocation/ui/cost-allocation.overview";
import { RegimeOverview } from "../../features/platform-regime/ui/platform-regime.overview";
import { AuditOverview } from "../../features/platform-audit-trail/ui/platform-audit-trail.overview";
import { SloOverview } from "../../features/slo-management/ui/slo-management.overview";
import { IncidentOverviewPage } from "../../features/incident-management/ui/incident-management.overview";
import type { Overviews } from "./types";

export const BUSINESS_OVERVIEWS: Overviews = {
  "service-templates": ServiceTemplatesOverview,
  "self-service-provisioning": SelfServiceOverview,
  "service-catalog": ServiceCatalogOverview,
  "developer-portal": DeveloperPortalOverview,
  "cost-allocation": CostOverview,
  "platform-regime": RegimeOverview,
  "platform-audit-trail": AuditOverview,
  "slo-management": SloOverview,
  "incident-management": IncidentOverviewPage
};
