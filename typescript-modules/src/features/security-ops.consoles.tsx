"use client";

import React from "react";
import { PolicyAsCodeViewComponent } from "./policy-as-code/index";
import { ImageSecurityViewComponent } from "./image-security/index";
import { IdentityAuditPanel, IdentityIntegrationViewComponent } from "./identity-integration/index";
import { CostAllocationViewComponent } from "./cost-allocation/index";
import { PlatformRegimeViewComponent } from "./platform-regime/index";
import { PlatformAuditTrailViewComponent } from "./platform-audit-trail/index";
import { SloManagementViewComponent } from "./slo-management/index";
import { IncidentManagementViewComponent } from "./incident-management/index";

export function buildSecurityOpsConsoles(props: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  onOpenAuditTrail?: () => void;
}): Record<string, React.ReactNode> {
  const { onOpenAuditTrail, ...common } = props;
  return {
    "policy-as-code": <PolicyAsCodeViewComponent {...common} />,
    "image-security": <ImageSecurityViewComponent {...common} />,
    "identity-integration": <IdentityIntegrationViewComponent {...common} onOpenAuditTrail={onOpenAuditTrail} />,
    "cost-allocation": <CostAllocationViewComponent {...common} />,
    "platform-regime": <PlatformRegimeViewComponent {...common} />,
    "platform-audit-trail": <PlatformAuditTrailViewComponent {...common} extraTabs={[{ value: "identity", label: "Identity audit", content: <IdentityAuditPanel {...common} /> }]} />,
    "slo-management": <SloManagementViewComponent {...common} />,
    "incident-management": <IncidentManagementViewComponent {...common} />
  };
}
