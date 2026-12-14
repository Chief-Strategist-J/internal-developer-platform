"use client";

import React from "react";
import { AutoscalingViewComponent } from "./autoscaling/index";
import { DeploymentStrategiesViewComponent } from "./deployment-strategies/index";
import { DisasterRecoveryViewComponent } from "./disaster-recovery/index";
import { EnvironmentManagementViewComponent } from "./environment-management/index";
import { GitOpsReconciliationViewComponent } from "./gitops-reconciliation/index";
import { InfrastructureAsCodeViewComponent } from "./infrastructure-as-code/index";
import { KubernetesWorkloadProvisioningViewComponent } from "./kubernetes-workload-provisioning/index";
import { SelfServiceProvisioningViewComponent } from "./self-service-provisioning/index";

export function buildDeliveryInfraConsoles(props: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
}): Record<string, React.ReactNode> {
  return {
    "deployment-strategies": <DeploymentStrategiesViewComponent {...props} />,
    "gitops-reconciliation": <GitOpsReconciliationViewComponent {...props} />,
    "environment-management": <EnvironmentManagementViewComponent {...props} />,
    "infrastructure-as-code": <InfrastructureAsCodeViewComponent {...props} />,
    "kubernetes-workload-provisioning": <KubernetesWorkloadProvisioningViewComponent {...props} />,
    "autoscaling": <AutoscalingViewComponent {...props} />,
    "disaster-recovery": <DisasterRecoveryViewComponent {...props} />,
    "self-service-provisioning": <SelfServiceProvisioningViewComponent {...props} />
  };
}
