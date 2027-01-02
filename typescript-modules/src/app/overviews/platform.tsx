import { EnvironmentOverview } from "../../features/environment-management/ui/environment-management.overview";
import { WorkloadsOverview } from "../../features/kubernetes-workload-provisioning/ui/kubernetes-workload-provisioning.overview";
import { DisasterRecoveryOverview } from "../../features/disaster-recovery/ui/disaster-recovery.overview";
import { PolicyOverview } from "../../features/policy-as-code/ui/policy-as-code.overview";
import { ImageSecurityOverview } from "../../features/image-security/ui/image-security.overview";
import { AccessOverview } from "../../features/role-based-access-control/ui/role-based-access-control.overview";
import { IdentityOverview } from "../../features/identity-integration/ui/identity-integration.overview";
import { SecretsOverview } from "../../features/secrets-management/ui/secrets-management.overview";
import type { Overviews } from "./types";

export const PLATFORM_OVERVIEWS: Overviews = {
  "environment-management": EnvironmentOverview,
  "kubernetes-workload-provisioning": WorkloadsOverview,
  "disaster-recovery": DisasterRecoveryOverview,
  "policy-as-code": PolicyOverview,
  "image-security": ImageSecurityOverview,
  "role-based-access-control": AccessOverview,
  "identity-integration": IdentityOverview,
  "secrets-management": SecretsOverview
};
