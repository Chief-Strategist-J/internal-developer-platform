"use client";

import React from "react";
import { PolicyAsCodeViewComponent } from "./policy-as-code/index";
import { ImageSecurityViewComponent } from "./image-security/index";
import { IdentityIntegrationViewComponent } from "./identity-integration/index";
import { CostAllocationViewComponent } from "./cost-allocation/index";
import { PlatformRegimeViewComponent } from "./platform-regime/index";
import { PlatformAuditTrailViewComponent } from "./platform-audit-trail/index";
import { SloManagementViewComponent } from "./slo-management/index";
import { IncidentManagementViewComponent } from "./incident-management/index";

export function buildSecurityOpsConsoles(props: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
}): Record<string, React.ReactNode> {
  return {
    "policy-as-code": <PolicyAsCodeViewComponent {...props} />,
    "image-security": <ImageSecurityViewComponent {...props} />,
    "identity-integration": <IdentityIntegrationViewComponent {...props} />,
    "cost-allocation": <CostAllocationViewComponent {...props} />,
    "platform-regime": <PlatformRegimeViewComponent {...props} />,
    "platform-audit-trail": <PlatformAuditTrailViewComponent {...props} />,
    "slo-management": <SloManagementViewComponent {...props} />,
    "incident-management": <IncidentManagementViewComponent {...props} />
  };
}
